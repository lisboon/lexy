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
	"github.com/lisboon/lexy/internal/session"
)

var errLostAnswer = errors.New("lost answer")

type fakeFleet struct {
	mu       sync.Mutex
	free     int
	loseEach int
	asked    int
	running  map[session.ID]session.Session
	opened   int
	reclosed int
}

func newFleet(free int) *fakeFleet {
	return &fakeFleet{free: free, running: make(map[session.ID]session.Session)}
}

func (f *fakeFleet) Open(_ context.Context, opened session.Session) (session.Server, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, found := f.running[opened.ID]; !found {
		if f.free == 0 {
			return session.Server{}, session.ErrNoServer
		}
		f.free--
		f.opened++
		f.running[opened.ID] = opened
	}
	f.asked++
	if f.loseEach > 0 && f.asked%f.loseEach == 0 {
		return session.Server{}, errLostAnswer
	}
	return session.Server{Name: "server-" + string(opened.ID), Address: "10.0.0.1", Port: 7152}, nil
}

func (f *fakeFleet) Close(_ context.Context, id session.ID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, found := f.running[id]; !found {
		f.reclosed++
		return nil
	}
	delete(f.running, id)
	f.free++
	return nil
}

func (f *fakeFleet) ListServers(context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	names := []string{"free"}
	for id := range f.running {
		names = append(names, "server-"+string(id))
	}
	return names, nil
}

func (f *fakeFleet) crash(id matchmaking.MatchID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.running, session.ID(id))
}

func newServiceWithFleet(t *testing.T) *service {
	t.Helper()
	service := newService(t)
	queue, err := matchmaking.NewQueue(matchmaking.Rules{
		Name:           "ranked",
		Teams:          matchmaking.Range{Min: 2, Max: 2},
		TeamSize:       matchmaking.Range{Min: 2, Max: 2},
		Patience:       10 * time.Second,
		TicketLifetime: 5 * time.Minute,
		Goals:          []matchmaking.Goal{{Signal: "skill", Measure: matchmaking.MeasureBalance, Ideal: 1000, Limit: 1000}},
		Regions:        matchmaking.Regions{Names: []matchmaking.Region{"sa-east", "us-east"}, Ideal: 80, Limit: 160},
		Fleet:          "ranked-servers",
		MaxDuration:    time.Hour,
	})
	if err != nil {
		t.Fatalf("NewQueue: %v", err)
	}
	service.queue = queue
	return service
}

func (s *service) open(ctx context.Context, opener application.SessionOpener) error {
	return application.NewOpenSessionsHandler(s.repository, opener, s.clock).Handle(ctx, "us-east")
}

func (s *service) close(ctx context.Context, closer application.SessionCloser) error {
	return application.NewCloseSessionsHandler(s.repository, closer, s.clock).Handle(ctx, "us-east")
}

func (s *service) mustForm(t *testing.T, want int) {
	t.Helper()
	if saved, err := s.form(t.Context()); saved != want || err != nil {
		t.Fatalf("form = %d, %v, want %d matches", saved, err, want)
	}
}

func TestMatchIsReadyWhenItHasAServer(t *testing.T) {
	service, fleet := newServiceWithFleet(t), newFleet(1)
	service.mustCreate(t, "1", "a", "b")
	service.mustCreate(t, "2", "c")
	service.now = service.now.Add(time.Second)
	service.mustCreate(t, "3", "d")
	service.mustForm(t, 1)

	service.assertStatus(t, "1", matchmaking.StatusWaiting)
	if settled, err := service.repository.ListSettledTickets(t.Context(), []matchmaking.TicketID{"1"}, service.now.Add(time.Hour)); len(settled) != 0 || err != nil {
		t.Fatalf("settled = %v, err = %v, want none while the match has no server", settled, err)
	}
	if err := service.create(t.Context(), "4", "a"); !errors.Is(err, matchmaking.ErrPlayerWaiting) {
		t.Fatalf("err = %v, want %v", err, matchmaking.ErrPlayerWaiting)
	}
	if err := service.cancel(t.Context(), "1"); !errors.Is(err, matchmaking.ErrTicketMatched) {
		t.Fatalf("err = %v, want %v", err, matchmaking.ErrTicketMatched)
	}

	if err := service.open(t.Context(), fleet); err != nil {
		t.Fatalf("open: %v", err)
	}

	match := service.assertStatus(t, "1", matchmaking.StatusMatched)
	if match.Address != "10.0.0.1" || match.Port != 7152 {
		t.Fatalf("match = %+v, want the address of the server", match)
	}
	want := session.Session{ID: session.ID(match.ID), Fleet: "ranked-servers", Teams: [][]string{{"a", "b"}, {"c", "d"}}}
	if got := fleet.running[want.ID]; !reflect.DeepEqual(got, want) {
		t.Fatalf("session = %+v, want %+v", got, want)
	}
	service.mustCreate(t, "4", "a")
}

func TestPlayersOfAnExpiredTicketStayInTheirMatch(t *testing.T) {
	service := newServiceWithFleet(t)
	service.mustCreate(t, "1", "a", "b")
	service.mustCreate(t, "2", "c", "d")
	service.mustForm(t, 1)
	service.now = service.now.Add(time.Hour)

	if err := service.create(t.Context(), "3", "a"); !errors.Is(err, matchmaking.ErrPlayerWaiting) {
		t.Fatalf("err = %v, want %v", err, matchmaking.ErrPlayerWaiting)
	}
}

func TestPlayersGoBackToTheQueueWhenThereIsNoServer(t *testing.T) {
	service, fleet := newServiceWithFleet(t), newFleet(0)
	service.mustCreate(t, "1", "a", "b")
	service.mustCreate(t, "2", "c", "d")
	before, err := service.repository.FindTicket(t.Context(), "1")
	if err != nil {
		t.Fatalf("FindTicket: %v", err)
	}
	service.mustForm(t, 1)

	if err := service.open(t.Context(), fleet); !errors.Is(err, session.ErrNoServer) {
		t.Fatalf("open = %v, want %v", err, session.ErrNoServer)
	}

	after, err := service.repository.FindTicket(t.Context(), "1")
	if err != nil || !reflect.DeepEqual(after.Record(), before.Record()) {
		t.Fatalf("ticket = %+v, err = %v, want its place back: %+v", after.Record(), err, before.Record())
	}
	service.mustForm(t, 0)
	service.now = service.now.Add(5 * time.Second)
	service.mustForm(t, 1)
	fleet.free = 1
	if err := service.open(t.Context(), fleet); err != nil {
		t.Fatalf("open: %v", err)
	}
	service.assertStatus(t, "1", matchmaking.StatusMatched)
}

func TestLostAnswerKeepsTheSameServer(t *testing.T) {
	service, fleet := newServiceWithFleet(t), newFleet(10)
	service.mustCreate(t, "1", "a", "b")
	service.mustCreate(t, "2", "c", "d")
	service.mustForm(t, 1)
	fleet.loseEach = 1
	if err := service.open(t.Context(), fleet); !errors.Is(err, errLostAnswer) {
		t.Fatalf("open = %v, want %v", err, errLostAnswer)
	}
	fleet.loseEach = 0

	if err := service.open(t.Context(), fleet); err != nil || fleet.opened != 1 {
		t.Fatalf("opened = %d, err = %v, want the claim to hold", fleet.opened, err)
	}
	service.assertStatus(t, "1", matchmaking.StatusWaiting)
	service.now = service.now.Add(5 * time.Second)
	if err := service.open(t.Context(), fleet); err != nil {
		t.Fatalf("open: %v", err)
	}

	service.assertStatus(t, "1", matchmaking.StatusMatched)
	if fleet.opened != 1 {
		t.Fatalf("opened = %d servers, want 1", fleet.opened)
	}
}

func TestServerOfAnUndoneMatchIsClosed(t *testing.T) {
	service, fleet := newServiceWithFleet(t), newFleet(1)
	service.mustCreate(t, "1", "a", "b")
	service.mustCreate(t, "2", "c", "d")
	service.mustForm(t, 1)
	fleet.loseEach = 1
	service.now = service.now.Add(15 * time.Second)
	if err := service.open(t.Context(), fleet); !errors.Is(err, errLostAnswer) {
		t.Fatalf("open = %v, want %v", err, errLostAnswer)
	}
	service.assertStatus(t, "1", matchmaking.StatusWaiting)
	if len(fleet.running) != 1 {
		t.Fatalf("running = %d, want the server that nobody knows", len(fleet.running))
	}

	for _, step := range []struct {
		wait time.Duration
		left int
	}{{59 * time.Second, 1}, {time.Second, 0}} {
		service.now = service.now.Add(step.wait)
		if err := service.close(t.Context(), fleet); err != nil {
			t.Fatalf("close: %v", err)
		}
		if matches := count(t, "SELECT count(*) FROM matches"); len(fleet.running) != step.left || matches != step.left {
			t.Fatalf("running = %d, matches = %d, want %d of each", len(fleet.running), matches, step.left)
		}
	}
}

func TestAnInstanceThatLostItsClaimChangesNothing(t *testing.T) {
	service := newServiceWithFleet(t)
	service.mustCreate(t, "1", "a", "b")
	service.mustCreate(t, "2", "c", "d")
	service.mustForm(t, 1)
	claim := func() application.PendingSession {
		t.Helper()
		pending, err := service.repository.ClaimPendingSessions(t.Context(), "us-east", service.now, service.now.Add(5*time.Second))
		if err != nil || len(pending) != 1 {
			t.Fatalf("pending = %v, err = %v, want 1", pending, err)
		}
		service.now = service.now.Add(5 * time.Second)
		return pending[0]
	}
	slow, current := claim(), claim()
	if formed := []time.Time{slow.FormedAt, slow.FormedAt}; slow.Queue != "ranked" || !slices.EqualFunc(slow.Arrivals, formed, time.Time.Equal) {
		t.Fatalf("queue = %q, arrivals = %v, want ranked and %v", slow.Queue, slow.Arrivals, formed)
	}

	if err := service.repository.UndoMatch(t.Context(), slow, service.now, service.now); err == nil {
		t.Fatal("UndoMatch accepted a lost claim")
	}
	if err := service.repository.SaveServer(t.Context(), slow, session.Server{Name: "slow"}); err == nil {
		t.Fatal("SaveServer accepted a lost claim")
	}
	service.assertStatus(t, "1", matchmaking.StatusWaiting)
	if err := service.repository.SaveServer(t.Context(), current, session.Server{Name: "current", Address: "10.0.0.2", Port: 1}); err != nil {
		t.Fatalf("SaveServer: %v", err)
	}

	if match := service.assertStatus(t, "1", matchmaking.StatusMatched); match.Address != "10.0.0.2" {
		t.Fatalf("match = %+v, want the server of the current claim", match)
	}
}

func TestForgottenServersAreClosed(t *testing.T) {
	service, fleet := newServiceWithFleet(t), newFleet(1)
	service.mustCreate(t, "1", "a", "b")
	service.mustCreate(t, "2", "c", "d")
	service.mustForm(t, 1)
	if err := service.open(t.Context(), fleet); err != nil {
		t.Fatalf("open: %v", err)
	}
	for _, step := range []struct {
		wait    time.Duration
		running int
	}{{time.Hour - time.Second, 1}, {time.Second, 0}, {time.Hour, 0}} {
		service.now = service.now.Add(step.wait)
		if err := service.close(t.Context(), fleet); err != nil {
			t.Fatalf("close: %v", err)
		}
		if len(fleet.running) != step.running || fleet.reclosed != 0 {
			t.Fatalf("running = %d, closed again = %d, want %d and 0", len(fleet.running), fleet.reclosed, step.running)
		}
	}
	service.assertStatus(t, "1", matchmaking.StatusMatched)
}

func TestSessionsOfAnotherRegionAreLeftAlone(t *testing.T) {
	service := newServiceWithFleet(t)
	service.mustCreate(t, "1", "a", "b")
	service.mustCreate(t, "2", "c", "d")
	service.mustForm(t, 1)
	later := service.now.Add(24 * time.Hour)

	pending, err := service.repository.ClaimPendingSessions(t.Context(), "sa-east", later, later)
	if err != nil || len(pending) != 0 {
		t.Errorf("pending = %v, err = %v, want none", pending, err)
	}
	overdue, err := service.repository.ClaimOverdueSessions(t.Context(), "us-east", later, later)
	if err != nil || len(overdue) != 0 {
		t.Errorf("overdue = %v, err = %v, want none while the match waits for a server", overdue, err)
	}
	if err := service.open(t.Context(), newFleet(1)); err != nil {
		t.Fatalf("open: %v", err)
	}
	overdue, err = service.repository.ClaimOverdueSessions(t.Context(), "sa-east", later, later)
	if err != nil || len(overdue) != 0 {
		t.Errorf("overdue = %v, err = %v, want none in another region", overdue, err)
	}
}

func TestPlayersOfAForgottenMatchGoBackToTheQueue(t *testing.T) {
	service := newServiceWithFleet(t)
	service.mustCreate(t, "1", "a", "b")
	service.mustCreate(t, "2", "c", "d")
	service.mustForm(t, 1)
	service.now = service.now.Add(59 * time.Second)
	service.mustForm(t, 0)

	service.now = service.now.Add(time.Second)

	service.mustForm(t, 1)
	if got := count(t, "SELECT count(*) FROM matches WHERE next_request_at IS NOT NULL"); got != 1 {
		t.Fatalf("%d matches wait for a server, want only the new one", got)
	}
}

func TestInstancesShareTheSessions(t *testing.T) {
	const matches, instances = 60, 4
	service, fleet := newServiceWithFleet(t), newFleet(matches)
	fleet.loseEach = 3
	for i := range 2 * matches {
		id := fmt.Sprint(i)
		service.mustCreate(t, id, matchmaking.PlayerID(id+"a"), matchmaking.PlayerID(id+"b"))
	}
	service.mustForm(t, matches)
	formed := service.now

	for round := range 3 {
		service.now = formed.Add(time.Duration(round) * 5 * time.Second)
		if round == 2 {
			fleet.loseEach = 0
		}
		var wg sync.WaitGroup
		for range instances {
			wg.Go(func() {
				if err := service.open(t.Context(), fleet); err != nil && !errors.Is(err, errLostAnswer) {
					t.Errorf("open: %v", err)
				}
			})
		}
		wg.Wait()
	}

	if fleet.opened != matches || count(t, "SELECT count(DISTINCT server) FROM matches") != matches {
		t.Fatalf("opened = %d servers, want one for each of the %d matches", fleet.opened, matches)
	}
	if got := count(t, "SELECT count(*) FROM waiting_players"); got != 0 {
		t.Fatalf("%d players still wait, want 0", got)
	}
}

func TestFullRegionsBelongToAFleet(t *testing.T) {
	service := newServiceWithFleet(t)
	service.mustCreate(t, "1", "a", "b")
	service.mustCreate(t, "2", "c", "d")
	service.mustForm(t, 1)
	if err := service.open(t.Context(), newFleet(0)); !errors.Is(err, session.ErrNoServer) {
		t.Fatalf("open = %v, want %v", err, session.ErrNoServer)
	}

	for fleet, want := range map[string][]matchmaking.Region{"ranked-servers": {"us-east"}, "casual-servers": {}} {
		if got, err := service.repository.ListFullRegions(t.Context(), fleet, service.now); !slices.Equal(got, want) || err != nil {
			t.Errorf("full regions of %s = %v, err = %v, want %v", fleet, got, err, want)
		}
	}
}

func TestOldMatchesAreDeletedWithTheirTickets(t *testing.T) {
	service, fleet := newServiceWithFleet(t), newFleet(2)
	service.mustCreate(t, "1", "a", "b")
	service.mustCreate(t, "2", "c", "d")
	service.mustCreate(t, "3", "e", "f")
	service.mustCreate(t, "4", "g", "h")
	service.mustForm(t, 2)
	remove := func(before time.Time) int64 {
		t.Helper()
		ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
		defer stop()
		deleted, err := service.repository.DeleteMatches(ctx, before, 1)
		if err != nil {
			t.Fatalf("DeleteMatches: %v", err)
		}
		return deleted
	}
	formed := service.now
	if deleted := remove(formed); deleted != 0 {
		t.Fatal("a match that waits for a server was deleted")
	}
	if err := service.open(t.Context(), fleet); err != nil {
		t.Fatalf("open: %v", err)
	}
	if deleted := remove(formed); deleted != 0 {
		t.Fatal("a match with an open server was deleted")
	}
	if deleted, err := service.repository.DeleteUnmatchedTickets(t.Context(), formed.Add(time.Hour), 10); deleted != 0 || err != nil {
		t.Fatalf("deleted = %d, err = %v, want the tickets to stay with their match", deleted, err)
	}
	service.now = service.now.Add(time.Hour)
	if err := service.close(t.Context(), fleet); err != nil {
		t.Fatalf("close: %v", err)
	}

	if deleted := remove(formed.Add(-time.Microsecond)); deleted != 0 {
		t.Fatal("a match was deleted before its time")
	}
	unlock := lock(t, "SELECT 1 FROM matches FOR UPDATE")
	if deleted := remove(formed); deleted != 0 {
		t.Fatal("a locked match was deleted")
	}
	unlock()
	if first, second := remove(formed), remove(formed); first != 1 || second != 1 {
		t.Fatalf("deleted = %d and %d, want one match in each batch", first, second)
	}
	if tickets := count(t, "SELECT count(*) FROM tickets"); tickets != 0 {
		t.Fatalf("%d tickets left, want 0", tickets)
	}
}
