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
)

func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer func() { _ = listener.Close() }()
	return listener.Addr().String()
}

func TestStoppingFinishesTheOpenRequests(t *testing.T) {
	received, stopping := make(chan struct{}), make(chan struct{})
	server := httpserver.New(freeAddress(t), time.Minute, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(received)
		<-stopping
		_, _ = io.WriteString(w, "done")
	}))
	server.RegisterOnShutdown(func() { close(stopping) })
	ctx, stop := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- httpserver.Serve(ctx, slog.New(slog.DiscardHandler), server) }()
	waitUntilHealthy(t, server.Addr)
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
	server := httpserver.New(freeAddress(t), time.Minute, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		received <- struct{}{}
		<-answer
	}))
	ctx, stop := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- httpserver.Serve(ctx, slog.New(slog.DiscardHandler), server) }()
	waitUntilHealthy(t, server.Addr)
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

func waitUntilHealthy(t *testing.T, address string) {
	t.Helper()
	for range 100 {
		response, err := http.Get("http://" + address + "/healthz")
		if err == nil {
			_ = response.Body.Close()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the server did not start")
}
