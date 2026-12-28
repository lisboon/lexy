package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/application"
	"github.com/lisboon/lexy/internal/matchmaking/postgres"
)

var errRefused = errors.New("refused")

type fakeBus struct {
	mu     sync.Mutex
	events []application.MatchEvent
	refuse application.EventType
}

func (f *fakeBus) publish(_ context.Context, events []application.MatchEvent) ([]application.MatchEvent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	accepted := slices.DeleteFunc(slices.Clone(events), func(event application.MatchEvent) bool { return event.Type == f.refuse })
	f.events = append(f.events, accepted...)
	if len(accepted) < len(events) {
		return accepted, errRefused
	}
	return accepted, nil
}

func (f *fakeBus) types() []application.EventType {
	types := make([]application.EventType, len(f.events))
	for i, event := range f.events {
		types[i] = event.Type
	}
	return types
}

func (s *service) send(t *testing.T, bus *fakeBus, want error) {
	t.Helper()
	if _, err := s.repository.SendEvents(t.Context(), 100, bus.publish); !errors.Is(err, want) {
		t.Fatalf("send = %v, want %v", err, want)
	}
}

func TestAMatchTellsItsStory(t *testing.T) {
	service, fleet, bus := newServiceWithFleet(t), newFleet(1), &fakeBus{}
	id := service.mustMatch(t)
	service.send(t, bus, nil)
	if len(bus.events) != 0 {
		t.Fatalf("events = %v, want none while the match waits for a server", bus.events)
	}
	if err := service.open(t.Context(), fleet); err != nil {
		t.Fatalf("open: %v", err)
	}
	service.send(t, bus, nil)
	for range 2 {
		if err := service.finish(t.Context(), id, map[string]any{"winner": 0}); err != nil {
			t.Fatalf("finish: %v", err)
		}
	}
	service.send(t, bus, nil)
	service.send(t, bus, nil)

	want := application.MatchEvent{
		Type:  application.EventFormed,
		Queue: "ranked",
		Match: application.Match{ID: id, Region: "us-east", Address: "10.0.0.1", Port: 7152, Teams: [][]matchmaking.PlayerID{{"a", "b"}, {"c", "d"}}},
	}
	finished := want
	finished.Type, finished.Result = application.EventFinished, `{"winner":0}`
	for i := range bus.events {
		if time.Since(bus.events[i].Time).Abs() > time.Minute {
			t.Errorf("the event happened at %v, want now", bus.events[i].Time)
		}
		bus.events[i].Time = time.Time{}
	}
	if !reflect.DeepEqual(bus.events, []application.MatchEvent{want, finished}) {
		t.Fatalf("events = %+v, want %+v and %+v", bus.events, want, finished)
	}
}

func TestALostMatchIsAnnouncedOnce(t *testing.T) {
	service, fleet, bus := newServiceWithFleet(t), newFleet(1), &fakeBus{}
	id := service.mustOpen(t, fleet)
	fleet.crash(id)
	for range 2 {
		if err := service.findLost(t.Context(), fleet, "us-east"); err != nil {
			t.Fatalf("find: %v", err)
		}
	}
	if err := service.finish(t.Context(), id, map[string]any{}); err != nil {
		t.Fatalf("finish: %v", err)
	}
	service.send(t, bus, nil)

	want := []application.EventType{application.EventFormed, application.EventLost, application.EventFinished}
	if got := bus.types(); !slices.Equal(got, want) {
		t.Fatalf("events = %q, want %q", got, want)
	}
	if bus.events[1].Result != "" {
		t.Fatalf("the lost match has the result %s", bus.events[1].Result)
	}
}

func TestARefusedEventDoesNotHoldTheOthers(t *testing.T) {
	service, bus := newService(t), &fakeBus{refuse: application.EventFormed}
	id := service.mustMatch(t)
	if err := service.finish(t.Context(), id, map[string]any{}); err != nil {
		t.Fatalf("finish: %v", err)
	}
	service.send(t, bus, errRefused)
	service.send(t, bus, errRefused)
	bus.refuse = ""

	service.send(t, bus, nil)

	want := []application.EventType{application.EventFinished, application.EventFormed}
	if got := bus.types(); !slices.Equal(got, want) {
		t.Fatalf("events = %q, want %q", got, want)
	}
}

func TestInstancesShareTheEvents(t *testing.T) {
	const matches, instances = 60, 4
	service, bus := newServiceWithFleet(t), &fakeBus{}
	for i := range 2 * matches {
		id := fmt.Sprint(i)
		service.mustCreate(t, id, matchmaking.PlayerID(id+"a"), matchmaking.PlayerID(id+"b"))
	}
	service.mustForm(t, matches)
	if err := service.open(t.Context(), newFleet(matches)); err != nil {
		t.Fatalf("open: %v", err)
	}
	var senders sync.WaitGroup
	for range instances {
		senders.Go(func() {
			for found := 1; found > 0; {
				var err error
				if found, err = service.repository.SendEvents(t.Context(), 7, bus.publish); err != nil {
					t.Errorf("send: %v", err)
				}
			}
		})
	}
	senders.Wait()
	service.send(t, bus, nil)

	sent := make(map[matchmaking.MatchID]bool)
	for _, event := range bus.events {
		sent[event.Match.ID] = true
	}
	if len(bus.events) != matches || len(sent) != matches {
		t.Fatalf("events = %d of %d matches, want one for each of the %d", len(bus.events), len(sent), matches)
	}
}

func TestEventsNeedABus(t *testing.T) {
	service, bus := newService(t), &fakeBus{}
	service.repository = postgres.NewRepository(pool, false)
	id := service.mustMatch(t)
	if err := service.finish(t.Context(), id, map[string]any{}); err != nil {
		t.Fatalf("finish: %v", err)
	}

	service.send(t, bus, nil)

	if len(bus.events) != 0 || count(t, "SELECT count(*) FROM match_events") != 0 {
		t.Fatalf("events = %v, want none", bus.events)
	}
}

func TestEventsAreDeletedWithTheirMatch(t *testing.T) {
	service := newService(t)
	service.mustMatch(t)

	if deleted, err := service.repository.DeleteMatches(t.Context(), service.now, 1); deleted != 1 || err != nil {
		t.Fatalf("deleted = %d, err = %v, want the match", deleted, err)
	}

	if got := count(t, "SELECT count(*) FROM match_events"); got != 0 {
		t.Fatalf("%d events stayed, want 0", got)
	}
}
