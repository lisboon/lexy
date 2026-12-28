package events_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/application"
	"github.com/lisboon/lexy/internal/matchmaking/events"
	"github.com/lisboon/lexy/internal/platform/httpservertest"
	"github.com/lisboon/lexy/internal/platform/natstest"
)

var finished = application.MatchEvent{
	Type:   application.EventFinished,
	Queue:  "duel",
	Time:   time.Date(2026, 12, 28, 1, 2, 3, 0, time.UTC),
	Result: `{"name":"a\u0000b","score":[13,9]}`,
	Match:  application.Match{ID: "match", Region: "sa-east", Address: "10.0.0.1", Port: 7152, Teams: [][]matchmaking.PlayerID{{"a", "b"}, {"c"}}},
}

func newPublisher(t *testing.T, address string) *events.Publisher {
	t.Helper()
	publisher, err := events.NewPublisher("nats://"+address, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewPublisher: %v", err)
	}
	t.Cleanup(publisher.Close)
	return publisher
}

func mustPrepare(t *testing.T, publisher *events.Publisher) {
	t.Helper()
	err := publisher.Prepare(t.Context())
	for deadline := time.Now().Add(10 * time.Second); err != nil && time.Now().Before(deadline); err = publisher.Prepare(t.Context()) {
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
}

func connect(t *testing.T, address string) jetstream.JetStream {
	t.Helper()
	connection, err := nats.Connect("nats://" + address)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(connection.Close)
	stream, err := jetstream.New(connection)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return stream
}

func count(t *testing.T, bus jetstream.JetStream) uint64 {
	t.Helper()
	stream, err := bus.Stream(t.Context(), "LEXY_MATCHES")
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	return stream.CachedInfo().State.Msgs
}

func TestPublisher(t *testing.T) {
	address := natstest.Start(t)
	bus := connect(t, address)

	t.Run("an event has everything about the match", func(t *testing.T) {
		publisher := newPublisher(t, address)
		mustPrepare(t, publisher)
		for range 2 {
			if accepted, err := publisher.Publish(t.Context(), []application.MatchEvent{finished}); len(accepted) != 1 || err != nil {
				t.Fatalf("accepted = %v, err = %v, want the event", accepted, err)
			}
		}

		stream, err := bus.Stream(t.Context(), "LEXY_MATCHES")
		if err != nil {
			t.Fatalf("Stream: %v", err)
		}
		message, err := stream.GetLastMsgForSubject(t.Context(), "lexy.match.finished")
		if err != nil {
			t.Fatalf("GetLastMsgForSubject: %v", err)
		}
		var got, want any
		if err := json.Unmarshal(message.Data, &got); err != nil {
			t.Fatalf("read %s: %v", message.Data, err)
		}
		if err := json.Unmarshal([]byte(`{
			"match": {"matchId": "match", "region": "sa-east", "address": "10.0.0.1", "port": 7152, "teams": [{"playerIds": ["a", "b"]}, {"playerIds": ["c"]}]},
			"queue": "duel", "time": "2026-12-28T01:02:03Z", "result": {"name": "a\u0000b", "score": [13, 9]}
		}`), &want); err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("event = %s, want %v", message.Data, want)
		}
		if id := message.Header.Get("Nats-Msg-Id"); id != "match.finished" || count(t, bus) != 1 {
			t.Fatalf("id = %q in %d messages, want match.finished once", id, count(t, bus))
		}
		if config := stream.CachedInfo().Config; config.MaxAge != 7*24*time.Hour || config.Storage != jetstream.FileStorage {
			t.Fatalf("the stream keeps events for %v in %v, want 7 days in files", config.MaxAge, config.Storage)
		}
	})

	t.Run("a refused event does not hold the others", func(t *testing.T) {
		publisher, large, invalid := newPublisher(t, address), finished, finished
		mustPrepare(t, publisher)
		large.Match.ID, large.Match.Address = "large", strings.Repeat("a", 2<<20)
		invalid.Match.ID, invalid.Result = "invalid", "not json"
		other := finished
		other.Match.ID, other.Type, other.Result = "other", application.EventFormed, ""

		accepted, err := publisher.Publish(t.Context(), []application.MatchEvent{large, invalid, other})

		if len(accepted) != 1 || accepted[0].Match.ID != "other" || err == nil || !strings.Contains(err.Error(), "send finished of match large") {
			t.Fatalf("accepted = %v, err = %v, want only the other", accepted, err)
		}
	})

	t.Run("a deleted stream is created again", func(t *testing.T) {
		publisher := newPublisher(t, address)
		mustPrepare(t, publisher)
		if err := bus.DeleteStream(t.Context(), "LEXY_MATCHES"); err != nil {
			t.Fatalf("DeleteStream: %v", err)
		}
		if accepted, err := publisher.Publish(t.Context(), []application.MatchEvent{finished}); len(accepted) != 0 || err == nil {
			t.Fatalf("accepted = %v, err = %v, want a failure", accepted, err)
		}
		mustPrepare(t, publisher)

		if _, err := publisher.Publish(t.Context(), []application.MatchEvent{finished}); err != nil || count(t, bus) != 1 {
			t.Fatalf("messages = %d, err = %v, want 1", count(t, bus), err)
		}
	})

	t.Run("the stream of the studio stays as it is", func(t *testing.T) {
		config := jetstream.StreamConfig{Name: "LEXY_MATCHES", Subjects: []string{"lexy.match.>"}, MaxAge: time.Hour}
		if _, err := bus.UpdateStream(t.Context(), config); err != nil {
			t.Fatalf("UpdateStream: %v", err)
		}

		mustPrepare(t, newPublisher(t, address))

		stream, err := bus.Stream(t.Context(), "LEXY_MATCHES")
		if err != nil || stream.CachedInfo().Config.MaxAge != time.Hour {
			t.Fatalf("stream = %+v, err = %v, want the same configuration", stream, err)
		}
	})

	t.Run("a bus that comes later is used", func(t *testing.T) {
		later := httpservertest.FreeAddress(t)
		publisher := newPublisher(t, later)
		if err := publisher.Prepare(t.Context()); err == nil || !strings.Contains(err.Error(), "not connected to NATS") {
			t.Fatalf("Prepare = %v, want no connection", err)
		}
		if accepted, err := publisher.Publish(t.Context(), []application.MatchEvent{finished}); len(accepted) != 0 || err == nil {
			t.Fatalf("accepted = %v, err = %v, want a failure", accepted, err)
		}

		forward(t, later, address)

		mustPrepare(t, publisher)
	})

	t.Run("the stream is checked after a reconnection", func(t *testing.T) {
		proxy := httpservertest.FreeAddress(t)
		cut := forward(t, proxy, address)
		publisher := newPublisher(t, proxy)
		mustPrepare(t, publisher)
		cut()
		for deadline := time.Now().Add(5 * time.Second); publisher.Prepare(t.Context()) == nil && time.Now().Before(deadline); {
			time.Sleep(10 * time.Millisecond)
		}
		started := time.Now()
		if accepted, err := publisher.Publish(t.Context(), []application.MatchEvent{finished}); len(accepted) != 0 || err == nil || time.Since(started) > 3*time.Second {
			t.Fatalf("accepted = %v, err = %v after %v, want a failure without waiting", accepted, err, time.Since(started))
		}
		if err := bus.DeleteStream(t.Context(), "LEXY_MATCHES"); err != nil {
			t.Fatalf("DeleteStream: %v", err)
		}
		forward(t, proxy, address)

		mustPrepare(t, publisher)

		if got := count(t, bus); got != 0 {
			t.Fatalf("messages = %d, want an empty stream", got)
		}
	})
}

func TestAWrongPasswordIsInTheLog(t *testing.T) {
	address := natstest.Start(t, "--user", "lexy", "--pass", "right")
	logs, output := io.Pipe()
	publisher, err := events.NewPublisher("nats://lexy:wrong@"+address, slog.New(slog.NewTextHandler(output, nil)))
	if err != nil {
		t.Fatalf("NewPublisher: %v", err)
	}
	t.Cleanup(publisher.Close)
	time.AfterFunc(20*time.Second, func() { _ = output.Close() })

	lines := bufio.NewScanner(logs)
	for range 4 {
		if !lines.Scan() || !strings.Contains(lines.Text(), "Authorization Violation") || strings.Contains(lines.Text(), "wrong") {
			t.Fatalf("log = %q, want the reason without the password", lines.Text())
		}
	}
	go func() { _, _ = io.Copy(io.Discard, logs) }()
}

func forward(t *testing.T, from, to string) (cut func()) {
	t.Helper()
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", from)
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	ctx, stop := context.WithCancel(context.WithoutCancel(t.Context()))
	cut = func() {
		_ = listener.Close()
		stop()
	}
	t.Cleanup(cut)
	go func() {
		for {
			incoming, err := listener.Accept()
			if err != nil {
				return
			}
			outgoing, err := new(net.Dialer).DialContext(ctx, "tcp", to)
			if err != nil {
				_ = incoming.Close()
				continue
			}
			context.AfterFunc(ctx, func() {
				_ = incoming.Close()
				_ = outgoing.Close()
			})
			for _, pair := range [][2]net.Conn{{incoming, outgoing}, {outgoing, incoming}} {
				go func() {
					_, _ = io.Copy(pair[0], pair[1])
					_ = pair[0].Close()
				}()
			}
		}
	}()
	return cut
}

func TestAnInvalidAddressIsRefused(t *testing.T) {
	if _, err := events.NewPublisher("nats://:%", slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("an invalid address was accepted")
	}
}
