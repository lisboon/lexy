package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/application"
	"github.com/lisboon/lexy/internal/matchmaking/postgres"
	"github.com/lisboon/lexy/internal/platform/postgrestest"
)

var pool *pgxpool.Pool

func TestMain(m *testing.M) {
	code, err := postgrestest.Run("migrations", func(started *pgxpool.Pool) int {
		pool = started
		return m.Run()
	})
	if err != nil {
		log.Fatal(err)
	}
	os.Exit(code)
}

type service struct {
	repository *postgres.Repository
	queue      matchmaking.Queue
	now        time.Time
}

func newService(t *testing.T) *service {
	t.Helper()
	if _, err := pool.Exec(t.Context(), "TRUNCATE tickets, match_events, matches, waiting_players, queue_leases, full_regions"); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	queue, err := matchmaking.NewQueue(matchmaking.Rules{
		Name:           "ranked",
		Teams:          matchmaking.Range{Min: 2, Max: 2},
		TeamSize:       matchmaking.Range{Min: 2, Max: 2},
		TicketLifetime: time.Minute,
		Goals:          []matchmaking.Goal{{Signal: "skill", Measure: matchmaking.MeasureBalance, Ideal: 1000, Limit: 1000}},
		Regions:        matchmaking.Regions{Names: []matchmaking.Region{"sa-east", "us-east"}, Ideal: 80, Limit: 160},
	})
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	return &service{repository: postgres.NewRepository(pool, true), queue: queue, now: time.Now()}
}

func (s *service) clock() time.Time {
	return s.now
}

func (s *service) create(ctx context.Context, id string, players ...matchmaking.PlayerID) error {
	queues := map[matchmaking.QueueName]matchmaking.Queue{s.queue.Name(): s.queue}
	return application.NewCreateTicketHandler(queues, s.repository, s.clock).Handle(ctx, "ranked", matchmaking.TicketRequest{
		ID: matchmaking.TicketID(id), Players: players, Signals: map[matchmaking.Signal]float64{"skill": 0.1},
		Latencies: map[matchmaking.Region]int{"sa-east": 130, "us-east": 20},
	})
}

func (s *service) mustCreate(t *testing.T, id string, players ...matchmaking.PlayerID) {
	t.Helper()
	if err := s.create(t.Context(), id, players...); err != nil {
		t.Fatalf("create ticket %s: %v", id, err)
	}
}

func (s *service) cancel(ctx context.Context, id string) error {
	return application.NewCancelTicketHandler(s.repository, s.clock).Handle(ctx, id)
}

func (s *service) form(ctx context.Context) (int, error) {
	return application.NewFormMatchesHandler(s.repository, s.clock).Handle(ctx, s.queue)
}

func (s *service) assertStatus(t *testing.T, id string, want matchmaking.Status) application.Match {
	t.Helper()
	progress, err := application.NewGetTicketHandler(s.repository, nil, s.clock).Handle(t.Context(), id, 0)
	if err != nil || progress.Status != want {
		t.Fatalf("ticket %s = %+v, err = %v, want status %v", id, progress, err, want)
	}
	return progress.Match
}

func count(t *testing.T, query string) int {
	t.Helper()
	var value int
	if err := pool.QueryRow(t.Context(), query).Scan(&value); err != nil {
		t.Fatalf("query: %v", err)
	}
	return value
}

func TestTicketsBecomeAMatch(t *testing.T) {
	service := newService(t)
	service.mustCreate(t, "1", "a", "b")
	service.mustCreate(t, "2", "c")
	service.now = service.now.Add(time.Second)
	service.mustCreate(t, "3", "d")
	service.mustCreate(t, "4", "e")

	if saved, err := service.form(t.Context()); saved != 1 || err != nil {
		t.Fatalf("form = %d, %v, want 1 match", saved, err)
	}

	match := service.assertStatus(t, "1", matchmaking.StatusMatched)
	if want := [][]matchmaking.PlayerID{{"a", "b"}, {"c", "d"}}; match.ID == "" || match.Region != "us-east" || !reflect.DeepEqual(match.Teams, want) {
		t.Fatalf("match = %+v, want teams %v in us-east", match, want)
	}
	if other := service.assertStatus(t, "3", matchmaking.StatusMatched); !reflect.DeepEqual(other, match) {
		t.Fatalf("match of another ticket = %+v, want %+v", other, match)
	}
	service.assertStatus(t, "4", matchmaking.StatusWaiting)
	service.mustCreate(t, "5", "a")
}

func TestRepeatedTicketIsCreatedOnce(t *testing.T) {
	service := newService(t)
	service.mustCreate(t, "1", "a", "b")
	service.now = service.now.Add(time.Second)

	service.mustCreate(t, "1", "a", "b")

	if err := service.create(t.Context(), "1", "a", "c"); !errors.Is(err, matchmaking.ErrTicketConflict) {
		t.Fatalf("err = %v, want %v", err, matchmaking.ErrTicketConflict)
	}
	if got := count(t, "SELECT count(*) FROM waiting_players"); got != 2 {
		t.Fatalf("waiting players = %d, want 2", got)
	}
}

func TestTicketThatLeftTheQueueIsNotCreatedAgain(t *testing.T) {
	service := newService(t)
	service.mustCreate(t, "cancelled", "a")
	service.mustCreate(t, "expired", "b")
	if err := service.cancel(t.Context(), "cancelled"); err != nil {
		t.Fatalf("cancel: %v", err)
	}

	if err := service.create(t.Context(), "cancelled", "a"); !errors.Is(err, matchmaking.ErrTicketCancelled) {
		t.Errorf("cancelled = %v, want %v", err, matchmaking.ErrTicketCancelled)
	}
	service.now = service.now.Add(time.Minute)
	if err := service.create(t.Context(), "expired", "b"); !errors.Is(err, matchmaking.ErrTicketExpired) {
		t.Errorf("expired = %v, want %v", err, matchmaking.ErrTicketExpired)
	}
}

func TestPlayerWaitsInOneTicket(t *testing.T) {
	service := newService(t)
	service.mustCreate(t, "1", "a", "b")

	if err := service.create(t.Context(), "2", "b", "c"); !errors.Is(err, matchmaking.ErrPlayerWaiting) {
		t.Fatalf("err = %v, want %v", err, matchmaking.ErrPlayerWaiting)
	}
	service.mustCreate(t, "2", "c")

	if err := service.cancel(t.Context(), "1"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	service.mustCreate(t, "3", "b")
}

func TestExpiredTicketFreesItsPlayers(t *testing.T) {
	service := newService(t)
	service.mustCreate(t, "1", "a", "b")
	service.mustCreate(t, "2", "c", "d")
	service.now = service.now.Add(time.Minute)

	if saved, err := service.form(t.Context()); saved != 0 || err != nil {
		t.Fatalf("form = %d, %v, want no match", saved, err)
	}
	service.assertStatus(t, "1", matchmaking.StatusExpired)
	if err := service.cancel(t.Context(), "1"); !errors.Is(err, matchmaking.ErrTicketExpired) {
		t.Fatalf("err = %v, want %v", err, matchmaking.ErrTicketExpired)
	}
	service.mustCreate(t, "3", "a", "c")
}

func TestCancelledTicketLeavesTheQueue(t *testing.T) {
	service := newService(t)
	service.mustCreate(t, "1", "a", "b")
	service.mustCreate(t, "2", "c", "d")

	for range 2 {
		if err := service.cancel(t.Context(), "1"); err != nil {
			t.Fatalf("cancel: %v", err)
		}
	}

	service.assertStatus(t, "1", matchmaking.StatusCancelled)
	if saved, err := service.form(t.Context()); saved != 0 || err != nil {
		t.Fatalf("form = %d, %v, want no match", saved, err)
	}
	service.mustCreate(t, "3", "a", "b")
	if saved, err := service.form(t.Context()); saved != 1 || err != nil {
		t.Fatalf("form = %d, %v, want 1 match", saved, err)
	}
	if err := service.cancel(t.Context(), "2"); !errors.Is(err, matchmaking.ErrTicketMatched) {
		t.Fatalf("err = %v, want %v", err, matchmaking.ErrTicketMatched)
	}
}

func TestSettledTicketsAreListed(t *testing.T) {
	service := newService(t)
	service.mustCreate(t, "expired", "a", "b")
	service.now = service.now.Add(time.Minute)
	service.mustCreate(t, "matched-1", "c", "d")
	service.mustCreate(t, "matched-2", "e", "f")
	if saved, err := service.form(t.Context()); saved != 1 || err != nil {
		t.Fatalf("form = %d, %v, want 1 match", saved, err)
	}
	service.mustCreate(t, "waiting", "g")
	service.mustCreate(t, "cancelled", "h")
	if err := service.cancel(t.Context(), "cancelled"); err != nil {
		t.Fatalf("cancel: %v", err)
	}

	got, err := service.repository.ListSettledTickets(t.Context(), []matchmaking.TicketID{"expired", "matched-1", "waiting", "cancelled", "unknown"}, service.now)

	slices.Sort(got)
	if want := []matchmaking.TicketID{"cancelled", "expired", "matched-1"}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("settled = %v, err = %v, want %v", got, err, want)
	}
}

func TestUnknownTicket(t *testing.T) {
	service := newService(t)

	if err := service.cancel(t.Context(), "1"); !errors.Is(err, matchmaking.ErrTicketNotFound) {
		t.Fatalf("cancel = %v, want %v", err, matchmaking.ErrTicketNotFound)
	}
	if _, err := service.repository.FindTicket(t.Context(), "1"); !errors.Is(err, matchmaking.ErrTicketNotFound) {
		t.Fatalf("find = %v, want %v", err, matchmaking.ErrTicketNotFound)
	}
}

func TestMatchIsDroppedWhenATicketLeaves(t *testing.T) {
	service := newService(t)
	for _, id := range []string{"1", "2", "3", "4"} {
		service.mustCreate(t, id, matchmaking.PlayerID(id+"a"), matchmaking.PlayerID(id+"b"))
	}
	tickets, err := service.repository.ListWaitingTickets(t.Context(), "ranked", service.now)
	if err != nil {
		t.Fatalf("ListWaitingTickets: %v", err)
	}
	matches := service.queue.FormMatches(tickets, service.now)
	left := matches[0].Teams[1][0].ID()
	if err := service.cancel(t.Context(), string(left)); err != nil {
		t.Fatalf("cancel: %v", err)
	}

	saved, err := service.repository.SaveMatches(t.Context(), service.queue, matches, service.now)

	if len(matches) != 2 || len(saved) != 1 || err != nil {
		t.Fatalf("saved %d of %d matches, err = %v, want 1 of 2", len(saved), len(matches), err)
	}
	service.assertStatus(t, string(matches[0].Teams[0][0].ID()), matchmaking.StatusWaiting)
	service.assertStatus(t, string(matches[1].Teams[0][0].ID()), matchmaking.StatusMatched)
}

func TestTicketThatExpiresDuringTheRoundIsNotMatched(t *testing.T) {
	service := newService(t)
	service.mustCreate(t, "1", "a", "b")
	service.mustCreate(t, "2", "c", "d")
	tickets, err := service.repository.ListWaitingTickets(t.Context(), "ranked", service.now)
	if err != nil {
		t.Fatalf("ListWaitingTickets: %v", err)
	}
	matches := service.queue.FormMatches(tickets, service.now)

	saved, err := service.repository.SaveMatches(t.Context(), service.queue, matches, service.now.Add(time.Minute))

	if len(matches) != 1 || len(saved) != 0 || err != nil {
		t.Fatalf("saved %d of %d matches, err = %v, want 0 of 1", len(saved), len(matches), err)
	}
}

func TestCancelWaitsForAMatchBeingSaved(t *testing.T) {
	service := newService(t)
	service.mustCreate(t, "1", "a")
	saving, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	defer func() { _ = saving.Rollback(context.Background()) }()
	if _, err := saving.Exec(t.Context(), "INSERT INTO matches (id, queue, formed_at) VALUES ('match', 'ranked', now())"); err != nil {
		t.Fatalf("insert match: %v", err)
	}
	if _, err := saving.Exec(t.Context(), "UPDATE tickets SET match_id = 'match', team = 0"); err != nil {
		t.Fatalf("update ticket: %v", err)
	}
	cancelled := make(chan error, 1)

	go func() { cancelled <- service.cancel(t.Context(), "1") }()
	for count(t, "SELECT count(*) FROM pg_locks WHERE NOT granted") == 0 {
		time.Sleep(time.Millisecond)
	}
	if err := saving.Commit(t.Context()); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	if err := <-cancelled; !errors.Is(err, matchmaking.ErrTicketMatched) {
		t.Fatalf("cancel = %v, want %v", err, matchmaking.ErrTicketMatched)
	}
}

func TestTicketThatLostAPlayerIsNotMatched(t *testing.T) {
	behind := newService(t)
	behind.mustCreate(t, "1", "a", "b")
	behind.mustCreate(t, "2", "c", "d")
	ahead := *behind
	ahead.now = behind.now.Add(time.Minute)
	ahead.mustCreate(t, "3", "b", "e")

	if saved, err := behind.form(t.Context()); saved != 0 || err != nil {
		t.Fatalf("form = %d, %v, want no match", saved, err)
	}

	ahead.assertStatus(t, "1", matchmaking.StatusExpired)
	ahead.assertStatus(t, "3", matchmaking.StatusWaiting)
}

func TestInstancesNeverSaveTheSameTicket(t *testing.T) {
	service := newService(t)
	for _, id := range []string{"1", "2", "3", "4"} {
		service.mustCreate(t, id, matchmaking.PlayerID(id+"a"), matchmaking.PlayerID(id+"b"))
	}
	tickets, err := service.repository.ListWaitingTickets(t.Context(), "ranked", service.now)
	if err != nil {
		t.Fatalf("ListWaitingTickets: %v", err)
	}
	matches := service.queue.FormMatches(tickets, service.now)
	other, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	defer func() { _ = other.Rollback(context.Background()) }()
	if _, err := other.Exec(t.Context(), "SELECT FROM tickets WHERE id = $1 FOR UPDATE", matches[0].Teams[0][0].ID()); err != nil {
		t.Fatalf("lock: %v", err)
	}

	for _, want := range []int{1, 0} {
		if saved, err := service.repository.SaveMatches(t.Context(), service.queue, matches, service.now); len(saved) != want || err != nil {
			t.Fatalf("saved = %d, %v, want %d", len(saved), err, want)
		}
	}
}

func TestOneInstanceLeasesTheQueue(t *testing.T) {
	first := newService(t).repository
	second := postgres.NewRepository(pool, true)
	assertLease := func(repository *postgres.Repository, queue matchmaking.QueueName, want bool) {
		t.Helper()
		if got, err := repository.LeaseQueue(t.Context(), queue); got != want || err != nil {
			t.Fatalf("lease = %v, %v, want %v", got, err, want)
		}
	}

	assertLease(first, "ranked", true)
	assertLease(first, "ranked", true)
	host, err := os.Hostname()
	if err != nil {
		t.Fatalf("Hostname: %v", err)
	}
	var owner string
	if err := pool.QueryRow(t.Context(), "SELECT owner FROM queue_leases").Scan(&owner); err != nil || !strings.HasPrefix(owner, host+"-") {
		t.Fatalf("owner = %q, err = %v, want it to start with %q", owner, err, host)
	}
	assertLease(second, "ranked", false)
	assertLease(second, "casual", true)
	if got := count(t, "SELECT count(*) FROM queue_leases WHERE expires_at > now() + interval '3 seconds'"); got != 0 {
		t.Fatalf("%d leases last more than 3 seconds, want 0", got)
	}
	if _, err := pool.Exec(t.Context(), "UPDATE queue_leases SET expires_at = now()"); err != nil {
		t.Fatalf("expire leases: %v", err)
	}
	assertLease(second, "ranked", true)
	assertLease(first, "ranked", false)
}

func TestConcurrentTicketsOfTheSamePlayers(t *testing.T) {
	const callers = 40
	service := newService(t)
	service.mustCreate(t, "old", "a", "b")
	service.now = service.now.Add(time.Minute)
	outcomes := make(chan error, callers)

	for caller := range callers {
		players := []matchmaking.PlayerID{"a", "b"}
		if caller%2 == 1 {
			players = []matchmaking.PlayerID{"b", "a"}
		}
		go func() { outcomes <- service.create(t.Context(), fmt.Sprint(caller), players...) }()
	}
	created := 0
	for range callers {
		switch err := <-outcomes; {
		case err == nil:
			created++
		case !errors.Is(err, matchmaking.ErrPlayerWaiting):
			t.Errorf("err = %v, want %v", err, matchmaking.ErrPlayerWaiting)
		}
	}

	if created != 1 {
		t.Fatalf("created = %d, want 1", created)
	}
}

func TestMatchesStayWholeWhenConnectionsDie(t *testing.T) {
	const tickets, instances = 400, 3
	t.Cleanup(pool.Reset)
	service := newService(t)
	service.now = time.Now()
	ctx, stop := context.WithTimeout(t.Context(), time.Minute)
	defer stop()
	cancelled := make([]bool, tickets)
	var players, matchers sync.WaitGroup

	for i := range tickets {
		players.Go(func() {
			id := fmt.Sprint(i)
			for service.create(ctx, id, matchmaking.PlayerID(id+"a"), matchmaking.PlayerID(id+"b")) != nil && ctx.Err() == nil {
				time.Sleep(time.Millisecond)
			}
			for i%5 == 0 && ctx.Err() == nil {
				err := service.cancel(ctx, id)
				cancelled[i] = err == nil
				if err == nil || errors.Is(err, matchmaking.ErrTicketMatched) {
					return
				}
			}
		})
	}
	done := make(chan struct{})
	for range instances {
		matchers.Go(func() {
			instance := *service
			for {
				instance.repository = postgres.NewRepository(pool, true)
				_, _ = pool.Exec(ctx, "UPDATE queue_leases SET expires_at = now()")
				_, _ = instance.form(ctx)
				select {
				case <-done:
					return
				default:
				}
			}
		})
	}
	matchers.Go(func() {
		for {
			_, _ = pool.Exec(ctx, "SELECT pg_terminate_backend(pid) FROM (SELECT pid FROM pg_stat_activity WHERE backend_type = 'client backend' AND pid <> pg_backend_pid() ORDER BY state = 'idle', random() LIMIT 1)")
			select {
			case <-done:
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
	})
	players.Wait()
	close(done)
	matchers.Wait()
	for {
		_, leaseErr := pool.Exec(ctx, "UPDATE queue_leases SET expires_at = now()")
		saved, err := service.form(ctx)
		if ctx.Err() != nil {
			t.Fatal("the queue did not drain in time")
		}
		if err == nil && leaseErr == nil && saved == 0 {
			break
		}
	}

	wanted := 0
	for i, left := range cancelled {
		if left {
			service.assertStatus(t, fmt.Sprint(i), matchmaking.StatusCancelled)
		} else {
			wanted++
		}
	}
	if got := count(t, "SELECT count(*) FROM tickets WHERE match_id IS NOT NULL"); got != wanted-wanted%2 {
		t.Errorf("matched tickets = %d, want %d", got, wanted-wanted%2)
	}
	if got := count(t, "SELECT count(*) FROM matches WHERE 4 <> (SELECT sum(cardinality(player_ids)) FROM tickets WHERE match_id = matches.id)"); got != 0 {
		t.Errorf("matches without 4 players = %d, want 0", got)
	}
	if got := count(t, "SELECT count(*) FROM waiting_players"); got != 2*(wanted%2) {
		t.Errorf("waiting players = %d, want %d", got, 2*(wanted%2))
	}
}

func TestOldTicketsAreDeleted(t *testing.T) {
	service := newService(t)
	service.mustCreate(t, "expired", "a", "b")
	service.mustCreate(t, "cancelled", "c")
	if err := service.cancel(t.Context(), "cancelled"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	expired := service.now.Add(time.Minute)
	service.now = expired.Add(time.Microsecond)
	service.mustCreate(t, "waiting", "d")

	for _, want := range []int64{1, 1, 0} {
		if deleted, err := service.repository.DeleteUnmatchedTickets(t.Context(), expired, 1); deleted != want || err != nil {
			t.Fatalf("deleted = %d, err = %v, want %d", deleted, err, want)
		}
	}

	service.assertStatus(t, "waiting", matchmaking.StatusWaiting)
	if players := count(t, "SELECT count(*) FROM waiting_players"); players != 1 {
		t.Fatalf("%d players wait, want only the one of the new ticket", players)
	}
}

func lock(t *testing.T, query string) (unlock func()) {
	t.Helper()
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	unlock = func() { _ = tx.Rollback(context.Background()) }
	t.Cleanup(unlock)
	if _, err := tx.Exec(t.Context(), query); err != nil {
		t.Fatalf("lock: %v", err)
	}
	return unlock
}
