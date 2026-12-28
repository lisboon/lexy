package monitoring_test

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/VictoriaMetrics/metrics"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/application"
	"github.com/lisboon/lexy/internal/matchmaking/monitoring"
	"github.com/lisboon/lexy/internal/session"
)

var (
	start       = time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	errDatabase = errors.New("database")
)

type fakeStorage struct {
	monitoring.Storage
	leased  bool
	tickets []*matchmaking.Ticket
	err     error
}

func (f *fakeStorage) LeaseQueue(context.Context, matchmaking.QueueName) (bool, error) {
	return f.leased, f.err
}

func (f *fakeStorage) ListWaitingTickets(context.Context, matchmaking.QueueName, time.Time) ([]*matchmaking.Ticket, error) {
	return f.tickets, f.err
}

func (f *fakeStorage) SaveMatches(_ context.Context, _ matchmaking.Queue, matches []matchmaking.Match, _ time.Time) ([]matchmaking.Match, error) {
	return matches, f.err
}

func (f *fakeStorage) SaveServer(context.Context, application.PendingSession, session.Server) error {
	return f.err
}

func (f *fakeStorage) SaveLostMatches(context.Context, []session.ID, time.Time) ([]matchmaking.QueueName, error) {
	return []matchmaking.QueueName{"duel", "duel", "duos"}, f.err
}

type fakeOpener struct {
	err error
}

func (f fakeOpener) Open(context.Context, session.Session) (session.Server, error) {
	return session.Server{}, f.err
}

func now() time.Time {
	return start.Add(8 * time.Second)
}

func tickets(ages ...time.Duration) []*matchmaking.Ticket {
	waiting := make([]*matchmaking.Ticket, len(ages))
	for i, age := range ages {
		waiting[i] = matchmaking.RestoreTicket(matchmaking.TicketRecord{CreatedAt: now().Add(-age)})
	}
	return waiting
}

func assertMetrics(t *testing.T, set *metrics.Set, want ...string) {
	t.Helper()
	var page bytes.Buffer
	set.WritePrometheus(&page)
	lines := strings.Split(page.String(), "\n")
	for _, line := range want {
		if !slices.Contains(lines, line) {
			t.Errorf("the page has no %s:\n%s", line, page.String())
		}
	}
}

func TestTheInstanceWithTheLeaseShowsTheLine(t *testing.T) {
	set, storage := metrics.NewSet(), &fakeStorage{leased: true, tickets: tickets(8*time.Second, 3*time.Second)}
	watched := monitoring.WatchStorage(storage, set, now)
	if _, err := watched.LeaseQueue(t.Context(), "duel"); err != nil {
		t.Fatalf("LeaseQueue: %v", err)
	}
	if waiting, err := watched.ListWaitingTickets(t.Context(), "duel", now()); len(waiting) != 2 || err != nil {
		t.Fatalf("waiting = %v, err = %v, want 2", waiting, err)
	}
	assertMetrics(t, set, `lexy_waiting_tickets{queue="duel"} 2`, `lexy_longest_wait_seconds{queue="duel"} 8`)

	for _, want := range []error{nil, errDatabase} {
		storage.leased, storage.err = true, nil
		if _, err := watched.ListWaitingTickets(t.Context(), "duel", now()); err != nil {
			t.Fatalf("ListWaitingTickets: %v", err)
		}

		storage.leased, storage.err = false, want
		if leased, err := watched.LeaseQueue(t.Context(), "duel"); leased || !errors.Is(err, want) {
			t.Fatalf("leased = %v, err = %v, want false and %v", leased, err, want)
		}

		assertMetrics(t, set, `lexy_waiting_tickets{queue="duel"} 0`, `lexy_longest_wait_seconds{queue="duel"} 0`)
	}
}

func TestAMatchIsCountedOnceWhenItIsReady(t *testing.T) {
	size := matchmaking.Range{Min: 1, Max: 2}
	for name, test := range map[string]struct {
		fleet        string
		err          error
		formed, open string
	}{
		"without a fleet": {"", nil, "1", "2"},
		"with a fleet":    {"duos", nil, "", "1"},
		"failure":         {"", errDatabase, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			rules := matchmaking.Rules{Name: "duel", Teams: size, TeamSize: size, TicketLifetime: time.Minute, Fleet: test.fleet}
			if test.fleet != "" {
				rules.MaxDuration = time.Hour
			}
			queue, err := matchmaking.NewQueue(rules)
			if err != nil {
				t.Fatalf("NewQueue: %v", err)
			}
			set := metrics.NewSet()
			watched := monitoring.WatchStorage(&fakeStorage{err: test.err}, set, now)
			matches := []matchmaking.Match{{Teams: []matchmaking.Team{tickets(8 * time.Second), tickets(3 * time.Second)}}}

			if _, err := watched.SaveMatches(t.Context(), queue, matches, now()); !errors.Is(err, test.err) {
				t.Fatalf("SaveMatches = %v, want %v", err, test.err)
			}
			assertMatches(t, set, test.formed)
			pending := application.PendingSession{Queue: "duel", Arrivals: []time.Time{start, start.Add(5 * time.Second)}}
			if err := watched.SaveServer(t.Context(), pending, session.Server{}); !errors.Is(err, test.err) {
				t.Fatalf("SaveServer = %v, want %v", err, test.err)
			}
			assertMatches(t, set, test.open)
		})
	}
}

func assertMatches(t *testing.T, set *metrics.Set, matches string) {
	t.Helper()
	switch matches {
	case "":
		if names := set.ListMetricNames(); len(names) != 0 {
			t.Fatalf("metrics = %q, want none", names)
		}
	case "1":
		assertMetrics(t, set, `lexy_matches_total{queue="duel"} 1`, `lexy_ticket_wait_seconds_sum{queue="duel"} 11`, `lexy_ticket_wait_seconds_count{queue="duel"} 2`)
	default:
		assertMetrics(t, set, `lexy_matches_total{queue="duel"} `+matches)
	}
}

func TestLostMatchesAreCounted(t *testing.T) {
	set := metrics.NewSet()

	if _, err := monitoring.WatchStorage(&fakeStorage{}, set, now).SaveLostMatches(t.Context(), nil, start); err != nil {
		t.Fatalf("SaveLostMatches: %v", err)
	}

	assertMetrics(t, set, `lexy_lost_matches_total{queue="duel"} 2`, `lexy_lost_matches_total{queue="duos"} 1`)
}

func TestTheLifetimeOfTheTicketsIsShown(t *testing.T) {
	size := matchmaking.Range{Min: 1, Max: 2}
	queue, err := matchmaking.NewQueue(matchmaking.Rules{Name: "duel", Teams: size, TeamSize: size, TicketLifetime: time.Minute})
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	set := metrics.NewSet()

	monitoring.ShowLifetime(set, queue)

	assertMetrics(t, set, `lexy_ticket_lifetime_seconds{queue="duel"} 60`)
}

func TestServerRequestsAreCountedByResult(t *testing.T) {
	set := metrics.NewSet()
	for _, err := range []error{nil, session.ErrNoServer, errDatabase} {
		opener := monitoring.WatchOpener(fakeOpener{err}, set, "sa-east")

		if _, got := opener.Open(t.Context(), session.Session{Fleet: "duos"}); !errors.Is(got, err) {
			t.Fatalf("err = %v, want %v", got, err)
		}
	}

	assertMetrics(t, set,
		`lexy_server_requests_total{region="sa-east",fleet="duos",result="given"} 1`,
		`lexy_server_requests_total{region="sa-east",fleet="duos",result="full"} 1`,
		`lexy_server_requests_total{region="sa-east",fleet="duos",result="failed"} 1`,
	)
}
