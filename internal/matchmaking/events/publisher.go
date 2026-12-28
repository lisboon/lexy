package events

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/lisboon/lexy/internal/matchmaking/application"
)

const (
	streamName    = "LEXY_MATCHES"
	subjectPrefix = "lexy.match."
	keepFor       = 7 * 24 * time.Hour
	answerTimeout = 5 * time.Second
	noBuffer      = -1
	foreverRetry  = -1
)

var errNotConnected = errors.New("not connected to NATS")

type Publisher struct {
	connection *nats.Conn
	stream     jetstream.JetStream
	prepared   bool
}

func NewPublisher(url string, logger *slog.Logger) (*Publisher, error) {
	connection, err := nats.Connect(url,
		nats.Name("lexy-matchmaking"),
		nats.RetryOnFailedConnect(true),
		nats.MaxReconnects(foreverRetry),
		nats.IgnoreAuthErrorAbort(),
		nats.ReconnectBufSize(noBuffer),
		nats.ErrorHandler(func(_ *nats.Conn, _ *nats.Subscription, err error) {
			logger.Error("NATS failed", "error", err)
		}),
		nats.ReconnectErrHandler(func(_ *nats.Conn, err error) {
			logger.Error("connect to NATS failed", "error", err)
		}),
	)
	if err != nil {
		return nil, err
	}
	stream, err := jetstream.New(connection, jetstream.WithPublishAsyncTimeout(answerTimeout))
	if err != nil {
		connection.Close()
		return nil, err
	}
	return &Publisher{connection: connection, stream: stream}, nil
}

func (p *Publisher) Close() {
	p.connection.Close()
}

func (p *Publisher) Prepare(ctx context.Context) error {
	if !p.connection.IsConnected() {
		p.prepared = false
		return errNotConnected
	}
	if p.prepared {
		return nil
	}
	_, err := p.stream.CreateStream(ctx, jetstream.StreamConfig{Name: streamName, Subjects: []string{subjectPrefix + ">"}, MaxAge: keepFor})
	if err != nil && !errors.Is(err, jetstream.ErrStreamNameAlreadyInUse) {
		return err
	}
	p.prepared = true
	return nil
}

func (p *Publisher) Publish(_ context.Context, events []application.MatchEvent) ([]application.MatchEvent, error) {
	answers, failures := make([]jetstream.PubAckFuture, len(events)), make([]error, len(events))
	for i, event := range events {
		answers[i], failures[i] = p.send(event)
	}
	var accepted []application.MatchEvent
	for i, event := range events {
		if failures[i] == nil {
			failures[i] = wait(answers[i])
		}
		if failures[i] == nil {
			accepted = append(accepted, event)
			continue
		}
		failures[i] = fmt.Errorf("send %s of match %s: %w", event.Type, event.Match.ID, failures[i])
	}
	err := cmp.Or(failures...)
	p.prepared = err == nil
	return accepted, err
}

func (p *Publisher) send(event application.MatchEvent) (jetstream.PubAckFuture, error) {
	body, err := encode(event)
	if err != nil {
		return nil, err
	}
	id := fmt.Sprintf("%s.%s", event.Match.ID, event.Type)
	return p.stream.PublishAsync(subjectPrefix+string(event.Type), body, jetstream.WithMsgID(id))
}

func wait(answer jetstream.PubAckFuture) error {
	select {
	case <-answer.Ok():
		return nil
	case err := <-answer.Err():
		return err
	}
}
