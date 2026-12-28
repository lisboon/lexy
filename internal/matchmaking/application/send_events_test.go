package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking/application"
)

var errBus = errors.New("bus failure")

type fakeOutbox struct {
	waiting int
	batches int
	err     error
}

func (f *fakeOutbox) SendEvents(ctx context.Context, limit int32, publish application.PublishEvents) (int, error) {
	f.batches++
	found := min(f.waiting, int(limit))
	f.waiting -= found
	if _, err := publish(ctx, make([]application.MatchEvent, found)); err != nil {
		return found, err
	}
	return found, f.err
}

type fakePublisher struct {
	prepareErr error
	publishErr error
	published  int
	limit      time.Duration
}

func (f *fakePublisher) Prepare(ctx context.Context) error {
	f.limit = remaining(ctx)
	return f.prepareErr
}

func (f *fakePublisher) Publish(_ context.Context, events []application.MatchEvent) ([]application.MatchEvent, error) {
	f.published += len(events)
	return events, f.publishErr
}

func TestSendEvents(t *testing.T) {
	tests := map[string]struct {
		outbox    fakeOutbox
		publisher fakePublisher
		batches   int
		published int
		want      error
	}{
		"nothing waits":      {fakeOutbox{}, fakePublisher{}, 1, 0, nil},
		"several batches":    {fakeOutbox{waiting: 250}, fakePublisher{}, 3, 250, nil},
		"the bus is away":    {fakeOutbox{waiting: 250}, fakePublisher{prepareErr: errBus}, 0, 0, errBus},
		"an event refused":   {fakeOutbox{waiting: 250}, fakePublisher{publishErr: errBus}, 1, 100, errBus},
		"a database failure": {fakeOutbox{waiting: 250, err: errDatabase}, fakePublisher{}, 1, 100, errDatabase},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			outbox, publisher := test.outbox, test.publisher

			err := application.NewSendEventsHandler(&outbox, &publisher).Handle(t.Context())

			if !errors.Is(err, test.want) || outbox.batches != test.batches || publisher.published != test.published {
				t.Fatalf("batches = %d, published = %d, err = %v, want %d, %d and %v", outbox.batches, publisher.published, err, test.batches, test.published, test.want)
			}
			if publisher.limit <= 0 || publisher.limit > 10*time.Second {
				t.Errorf("a batch can last %v, want up to 10 seconds", publisher.limit)
			}
		})
	}
}
