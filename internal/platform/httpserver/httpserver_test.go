package httpserver_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/platform/httpserver"
	"github.com/lisboon/lexy/internal/platform/httpservertest"
)

func TestStoppingFinishesTheOpenRequests(t *testing.T) {
	received, stopping := make(chan struct{}), make(chan struct{})
	server := httpserver.New(httpservertest.FreeAddress(t), time.Minute, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(received)
		<-stopping
		_, _ = io.WriteString(w, "done")
	}))
	server.RegisterOnShutdown(func() { close(stopping) })
	ctx, stop := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- httpserver.Serve(ctx, slog.New(slog.DiscardHandler), server) }()
	httpservertest.WaitUntilHealthy(t, server.Addr)
	go func() {
		<-received
		stop()
	}()

	response, err := http.Get("http://" + server.Addr + "/work")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)

	if err != nil || string(body) != "done" {
		t.Fatalf("body = %q, err = %v, want done", body, err)
	}
	if err := <-stopped; err != nil {
		t.Fatalf("Serve: %v", err)
	}
}

func TestOneConnectionHoldsManyWaitingCalls(t *testing.T) {
	const calls = 1_000
	received, answer := make(chan struct{}, calls), make(chan struct{})
	server := httpserver.New(httpservertest.FreeAddress(t), time.Minute, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		received <- struct{}{}
		<-answer
	}))
	ctx, stop := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- httpserver.Serve(ctx, slog.New(slog.DiscardHandler), server) }()
	httpservertest.WaitUntilHealthy(t, server.Addr)
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	client := &http.Client{Transport: &http.Transport{
		Protocols: protocols, HTTP2: &http.HTTP2Config{StrictMaxConcurrentRequests: true},
	}}

	for range calls {
		go func() {
			if response, err := client.Get("http://" + server.Addr + "/wait"); err == nil {
				_ = response.Body.Close()
			}
		}()
	}
	timeout := time.After(10 * time.Second)
	for i := range calls {
		select {
		case <-received:
		case <-timeout:
			t.Fatalf("the server received %d calls, want %d", i, calls)
		}
	}

	close(answer)
	stop()
	if err := <-stopped; err != nil {
		t.Fatalf("Serve: %v", err)
	}
}

func TestAFailedServerStopsTheOthers(t *testing.T) {
	good, bad := httpservertest.FreeAddress(t), "127.0.0.1:not-a-port"
	servers := []*http.Server{httpserver.New(good, time.Minute, http.NotFoundHandler()), httpserver.New(bad, time.Minute, http.NotFoundHandler())}

	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()

	if err := httpserver.Serve(ctx, slog.New(slog.DiscardHandler), servers...); err == nil || ctx.Err() != nil {
		t.Fatalf("err = %v, stopped by the test = %v, want the failure at once", err, ctx.Err() != nil)
	}
}

func TestServeReportsAnAddressInUse(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer func() { _ = listener.Close() }()
	server := httpserver.New(listener.Addr().String(), time.Minute, http.NotFoundHandler())

	var logs bytes.Buffer
	if err := httpserver.Serve(t.Context(), slog.New(slog.NewTextHandler(&logs, nil)), server); err == nil || logs.Len() > 0 {
		t.Fatalf("err = %v, logs = %q, want an error and no log", err, logs.String())
	}
}
