package application_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/application"
)

var (
	errDatabase = errors.New("database failure")
	start       = time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC)
)

func now() time.Time {
	return start
}

type fakeTickets struct {
	ticket   *matchmaking.Ticket
	waiting  []*matchmaking.Ticket
	leased   bool
	full     []matchmaking.Region
	scarce   []matchmaking.Region
	fullErr  error
	err      error
	leaseErr error
	freeErr  error
	saveErr  error
	matchErr error
	created  *matchmaking.Ticket
	saved    []matchmaking.Match
	settled  []matchmaking.TicketID
	checkErr error
	asked    []matchmaking.TicketID
	finished matchmaking.MatchID
	result   matchmaking.Result
	ctxErr   error
}

func (f *fakeTickets) CreateTicket(ctx context.Context, ticket *matchmaking.Ticket) error {
	f.created, f.ctxErr = ticket, ctx.Err()
	return f.err
}

func (f *fakeTickets) UpdateTicket(ctx context.Context, _ matchmaking.TicketID, update func(*matchmaking.Ticket) error) error {
	f.ctxErr = ctx.Err()
	if f.err != nil {
		return f.err
	}
	return update(f.ticket)
}

func (f *fakeTickets) FindTicket(context.Context, matchmaking.TicketID) (*matchmaking.Ticket, error) {
	return f.ticket, f.err
}

func (f *fakeTickets) FindMatch(context.Context, matchmaking.TicketID) (application.Match, error) {
	return application.Match{ID: "match"}, f.matchErr
}

func (f *fakeTickets) ListSettledTickets(_ context.Context, ids []matchmaking.TicketID, _ time.Time) ([]matchmaking.TicketID, error) {
	f.asked = ids
	return f.settled, f.checkErr
}

func (f *fakeTickets) LeaseQueue(context.Context, matchmaking.QueueName) (bool, error) {
	return f.leased, f.leaseErr
}

func (f *fakeTickets) ListWaitingTickets(context.Context, matchmaking.QueueName, time.Time) ([]*matchmaking.Ticket, error) {
	return f.waiting, f.err
}

func (f *fakeTickets) ReleaseForgottenMatches(context.Context, matchmaking.QueueName, time.Time, time.Time) error {
	return f.freeErr
}

func (f *fakeTickets) ListFullRegions(_ context.Context, _ string, since time.Time) ([]matchmaking.Region, error) {
	if since.Equal(start.Add(-10 * time.Second)) {
		return f.scarce, f.fullErr
	}
	return f.full, f.fullErr
}

func (f *fakeTickets) SaveMatches(_ context.Context, _ matchmaking.Queue, matches []matchmaking.Match, _ time.Time) ([]matchmaking.Match, error) {
	f.saved = matches
	return matches, f.saveErr
}

func (f *fakeTickets) FinishMatch(ctx context.Context, id matchmaking.MatchID, result matchmaking.Result, at time.Time) error {
	if at.Equal(start) {
		f.finished, f.result = id, result
	}
	f.ctxErr = ctx.Err()
	return f.err
}

func duel(t *testing.T) matchmaking.Queue {
	t.Helper()
	queue, err := matchmaking.NewQueue(matchmaking.Rules{
		Name: "duel", Teams: matchmaking.Range{Min: 2, Max: 2}, TeamSize: matchmaking.Range{Min: 1, Max: 1}, TicketLifetime: time.Minute,
	})
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	return queue
}

func ticket(t *testing.T, id string) *matchmaking.Ticket {
	t.Helper()
	created, err := duel(t).NewTicket(matchmaking.TicketRequest{ID: matchmaking.TicketID(id), Players: []matchmaking.PlayerID{matchmaking.PlayerID(id)}}, start)
	if err != nil {
		t.Fatalf("NewTicket: %v", err)
	}
	return created
}

func canceled(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

func TestCreateTicket(t *testing.T) {
	valid := matchmaking.TicketRequest{ID: "1", Players: []matchmaking.PlayerID{"a"}}
	tests := map[string]struct {
		queue   matchmaking.QueueName
		request matchmaking.TicketRequest
		err     error
		want    error
	}{
		"valid":            {"duel", valid, nil, nil},
		"unknown queue":    {"ranked", valid, nil, application.ErrQueueNotFound},
		"no players":       {"duel", matchmaking.TicketRequest{ID: "1"}, nil, matchmaking.ErrInvalidGroup},
		"database failure": {"duel", valid, errDatabase, errDatabase},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			tickets := &fakeTickets{err: test.err}
			handler := application.NewCreateTicketHandler(map[matchmaking.QueueName]matchmaking.Queue{"duel": duel(t)}, tickets, now)

			err := handler.Handle(canceled(t), test.queue, test.request)

			if !errors.Is(err, test.want) {
				t.Fatalf("err = %v, want %v", err, test.want)
			}
			if test.want == nil && (tickets.created == nil || !tickets.created.CreatedAt().Equal(start)) {
				t.Fatalf("created = %+v, want a ticket created at %v", tickets.created, start)
			}
			if tickets.ctxErr != nil {
				t.Fatalf("the caller interrupted the write: %v", tickets.ctxErr)
			}
		})
	}
}

func TestCancelTicket(t *testing.T) {
	tests := map[string]struct {
		id   string
		err  error
		want error
	}{
		"waiting":          {"1", nil, nil},
		"invalid id":       {"", nil, matchmaking.ErrInvalidTicketID},
		"database failure": {"1", errDatabase, errDatabase},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			tickets := &fakeTickets{ticket: ticket(t, "1"), err: test.err}

			err := application.NewCancelTicketHandler(tickets, now).Handle(canceled(t), test.id)

			if !errors.Is(err, test.want) {
				t.Fatalf("err = %v, want %v", err, test.want)
			}
			if cancelled := tickets.ticket.Status(start) == matchmaking.StatusCancelled; cancelled != (test.want == nil) {
				t.Fatalf("cancelled = %v", cancelled)
			}
			if tickets.ctxErr != nil {
				t.Fatalf("the caller interrupted the write: %v", tickets.ctxErr)
			}
		})
	}
}

func TestFinishMatch(t *testing.T) {
	tests := map[string]struct {
		id     string
		values map[string]any
		err    error
		saved  matchmaking.Result
		want   error
	}{
		"valid":            {"match", map[string]any{"winner": 1.0}, nil, `{"winner":1}`, nil},
		"invalid id":       {"", nil, nil, "", matchmaking.ErrInvalidMatchID},
		"invalid result":   {"match", map[string]any{"winner": math.Inf(1)}, nil, "", matchmaking.ErrInvalidResult},
		"database failure": {"match", map[string]any{}, errDatabase, "{}", errDatabase},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			tickets := &fakeTickets{err: test.err}

			err := application.NewFinishMatchHandler(tickets, now).Handle(canceled(t), test.id, test.values)

			if !errors.Is(err, test.want) {
				t.Fatalf("err = %v, want %v", err, test.want)
			}
			if tickets.result != test.saved || (test.saved != "" && tickets.finished != "match") {
				t.Fatalf("saved %q for %q, want %q", tickets.result, tickets.finished, test.saved)
			}
			if tickets.ctxErr != nil {
				t.Fatalf("the caller interrupted the write: %v", tickets.ctxErr)
			}
		})
	}
}

func TestGetTicket(t *testing.T) {
	matched := ticket(t, "1").Record()
	matched.Status = matchmaking.StatusMatched
	tests := map[string]struct {
		id      string
		tickets fakeTickets
		status  matchmaking.Status
		match   matchmaking.MatchID
		want    error
	}{
		"waiting":          {"1", fakeTickets{ticket: ticket(t, "1")}, matchmaking.StatusWaiting, "", nil},
		"matched":          {"1", fakeTickets{ticket: matchmaking.RestoreTicket(matched)}, matchmaking.StatusMatched, "match", nil},
		"invalid id":       {"", fakeTickets{}, 0, "", matchmaking.ErrInvalidTicketID},
		"unknown ticket":   {"1", fakeTickets{err: matchmaking.ErrTicketNotFound}, 0, "", matchmaking.ErrTicketNotFound},
		"no server yet":    {"1", fakeTickets{ticket: matchmaking.RestoreTicket(matched), matchErr: application.ErrMatchNotReady}, matchmaking.StatusWaiting, "", nil},
		"match not loaded": {"1", fakeTickets{ticket: matchmaking.RestoreTicket(matched), matchErr: errDatabase}, 0, "", errDatabase},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			progress, err := application.NewGetTicketHandler(&test.tickets, application.NewTicketWatcher(&test.tickets, now), now).Handle(t.Context(), test.id, 0)

			if !errors.Is(err, test.want) || progress.Status != test.status || progress.Match.ID != test.match {
				t.Fatalf("progress = %+v, err = %v, want status %v, match %q and err %v", progress, err, test.status, test.match, test.want)
			}
		})
	}
}

func TestFormMatches(t *testing.T) {
	tests := map[string]struct {
		tickets fakeTickets
		players int
		saved   int
		want    error
	}{
		"two players":               {fakeTickets{leased: true}, 2, 1, nil},
		"one player":                {fakeTickets{leased: true}, 1, 0, nil},
		"queue of another instance": {fakeTickets{}, 2, 0, nil},
		"lease failure":             {fakeTickets{leaseErr: errDatabase}, 2, 0, errDatabase},
		"no server is free":         {fakeTickets{leased: true, full: []matchmaking.Region{""}}, 2, 0, nil},
		"release failure":           {fakeTickets{leased: true, freeErr: errDatabase}, 2, 0, errDatabase},
		"full regions failure":      {fakeTickets{leased: true, fullErr: errDatabase}, 2, 0, errDatabase},
		"list failure":              {fakeTickets{leased: true, err: errDatabase}, 2, 0, errDatabase},
		"save failure":              {fakeTickets{leased: true, saveErr: errDatabase}, 2, 0, errDatabase},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			for _, id := range []string{"a", "b"}[:test.players] {
				test.tickets.waiting = append(test.tickets.waiting, ticket(t, id))
			}

			saved, err := application.NewFormMatchesHandler(&test.tickets, now).Handle(t.Context(), duel(t))

			if saved != test.saved || !errors.Is(err, test.want) {
				t.Fatalf("saved = %d, err = %v, want %d and %v", saved, err, test.saved, test.want)
			}
		})
	}
}

func TestARegionThatWasFullReceivesTheOldestMatches(t *testing.T) {
	size := matchmaking.Range{Min: 1, Max: 1}
	queue, err := matchmaking.NewQueue(matchmaking.Rules{
		Name: "duel", Teams: matchmaking.Range{Min: 2, Max: 2}, TeamSize: size, TicketLifetime: time.Minute,
		Regions: matchmaking.Regions{Names: []matchmaking.Region{"sa-east", "us-east"}, Ideal: 80, Limit: 160},
	})
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	for want, scarce := range map[int][]matchmaking.Region{30: nil, 25: {"sa-east"}, 20: {"sa-east", "us-east"}} {
		tickets := fakeTickets{leased: true, scarce: scarce}
		for i := range 60 {
			id, region := fmt.Sprintf("%02d", i), []matchmaking.Region{"sa-east", "us-east"}[i%2]
			waiting, err := queue.NewTicket(matchmaking.TicketRequest{
				ID: matchmaking.TicketID(id), Players: []matchmaking.PlayerID{matchmaking.PlayerID(id)}, Latencies: map[matchmaking.Region]int{region: 20},
			}, start)
			if err != nil {
				t.Fatalf("NewTicket: %v", err)
			}
			tickets.waiting = append(tickets.waiting, waiting)
		}

		saved, err := application.NewFormMatchesHandler(&tickets, now).Handle(t.Context(), queue)

		if saved != want || err != nil {
			t.Fatalf("saved = %d, err = %v, want %d", saved, err, want)
		}
		if first := tickets.saved[0].Teams[0][0].ID(); first != "00" {
			t.Fatalf("first = %s, want who waits longest", first)
		}
	}
}
