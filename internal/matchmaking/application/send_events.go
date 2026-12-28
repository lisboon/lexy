package application

import (
	"context"
	"fmt"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
)

const (
	eventsPerBatch = 100
	sendTimeout    = 10 * time.Second
)

type EventType string

const (
	EventFormed   EventType = "formed"
	EventFinished EventType = "finished"
	EventLost     EventType = "lost"
)

type MatchEvent struct {
	Type   EventType
	Match  Match
	Queue  matchmaking.QueueName
	Time   time.Time
	Result matchmaking.Result
}

type PublishEvents func(ctx context.Context, events []MatchEvent) (accepted []MatchEvent, err error)

type EventOutbox interface {
	SendEvents(ctx context.Context, limit int32, publish PublishEvents) (found int, err error)
}

type EventPublisher interface {
	Prepare(ctx context.Context) error
	Publish(ctx context.Context, events []MatchEvent) (accepted []MatchEvent, err error)
}

type SendEventsHandler struct {
	outbox    EventOutbox
	publisher EventPublisher
}

func NewSendEventsHandler(outbox EventOutbox, publisher EventPublisher) *SendEventsHandler {
	return &SendEventsHandler{outbox: outbox, publisher: publisher}
}

func (h *SendEventsHandler) Handle(ctx context.Context) error {
	for {
		found, err := h.sendBatch(ctx)
		if err != nil || found < eventsPerBatch {
			return err
		}
	}
}

func (h *SendEventsHandler) sendBatch(ctx context.Context) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	if err := h.publisher.Prepare(ctx); err != nil {
		return 0, fmt.Errorf("prepare the stream: %w", err)
	}
	return h.outbox.SendEvents(ctx, eventsPerBatch, h.publisher.Publish)
}
