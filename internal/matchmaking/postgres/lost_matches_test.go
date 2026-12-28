package postgres_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/application"
	"github.com/lisboon/lexy/internal/session"
)

func (s *service) findLost(ctx context.Context, lister application.ServerLister, region matchmaking.Region) error {
	return application.NewFindLostMatchesHandler(s.repository, lister, s.clock).Handle(ctx, region)
}

func (s *service) mustOpen(t *testing.T, fleet *fakeFleet) matchmaking.MatchID {
	t.Helper()
	id := s.mustMatch(t)
	if err := s.open(t.Context(), fleet); err != nil {
		t.Fatalf("open: %v", err)
	}
	return id
}

func assertLost(t *testing.T, id matchmaking.MatchID, want *time.Time) {
	t.Helper()
	var lostAt *time.Time
	if err := pool.QueryRow(t.Context(), "SELECT lost_at FROM matches WHERE id = $1", id).Scan(&lostAt); err != nil {
		t.Fatalf("read the match: %v", err)
	}
	if (lostAt == nil) != (want == nil) || lostAt != nil && !lostAt.Equal(want.Truncate(time.Microsecond)) {
		t.Fatalf("lost at %v, want %v", lostAt, want)
	}
}

func assertNoOpenSession(t *testing.T, service *service) {
	t.Helper()
	if open, err := service.repository.ListOpenSessions(t.Context(), "us-east"); len(open) != 0 || err != nil {
		t.Fatalf("open = %v, err = %v, want none", open, err)
	}
}

func TestAMatchIsLostWhenItsServerIsGone(t *testing.T) {
	service, fleet := newServiceWithFleet(t), newFleet(1)
	id := service.mustMatch(t)
	find := func(region matchmaking.Region) {
		t.Helper()
		if err := service.findLost(t.Context(), fleet, region); err != nil {
			t.Fatalf("find: %v", err)
		}
	}
	find("us-east")
	assertLost(t, id, nil)
	if err := service.open(t.Context(), fleet); err != nil {
		t.Fatalf("open: %v", err)
	}
	find("us-east")
	assertLost(t, id, nil)
	fleet.crash(id)
	find("sa-east")
	assertLost(t, id, nil)

	lostAt := service.now
	find("us-east")
	service.now = service.now.Add(time.Minute)
	find("us-east")

	assertLost(t, id, &lostAt)
	assertNoOpenSession(t, service)
}

func TestAFinishedMatchIsNotLost(t *testing.T) {
	service, fleet := newServiceWithFleet(t), newFleet(1)
	id := service.mustOpen(t, fleet)
	if err := service.finish(t.Context(), id, map[string]any{}); err != nil {
		t.Fatalf("finish: %v", err)
	}
	fleet.crash(id)

	assertNoOpenSession(t, service)
	queues, err := service.repository.SaveLostMatches(t.Context(), []session.ID{session.ID(id)}, service.now)
	if len(queues) != 0 || err != nil {
		t.Fatalf("lost = %v, err = %v, want none", queues, err)
	}

	assertLost(t, id, nil)
}

func TestALostMatchStillAcceptsItsResult(t *testing.T) {
	service, fleet := newServiceWithFleet(t), newFleet(1)
	id := service.mustOpen(t, fleet)
	fleet.crash(id)
	if err := service.findLost(t.Context(), fleet, "us-east"); err != nil {
		t.Fatalf("find: %v", err)
	}

	if err := service.finish(t.Context(), id, map[string]any{"winner": 1}); err != nil {
		t.Fatalf("finish: %v", err)
	}

	assertResult(t, id, service.now, `{"winner":1}`)
}

func TestAMatchThatReachesItsLimitWithoutAResultIsLost(t *testing.T) {
	for name, finished := range map[string]bool{"without a result": false, "with a result": true} {
		t.Run(name, func(t *testing.T) {
			service, fleet := newServiceWithFleet(t), newFleet(1)
			id := service.mustOpen(t, fleet)
			if finished {
				if err := service.finish(t.Context(), id, map[string]any{}); err != nil {
					t.Fatalf("finish: %v", err)
				}
			}
			service.now = service.now.Add(time.Hour)

			if err := service.close(t.Context(), fleet); err != nil {
				t.Fatalf("close: %v", err)
			}

			if finished {
				assertLost(t, id, nil)
				return
			}
			assertLost(t, id, &service.now)
		})
	}
}

func TestALostMatchIsCountedOnce(t *testing.T) {
	service, fleet := newServiceWithFleet(t), newFleet(1)
	id := service.mustOpen(t, fleet)
	var counted atomic.Int64
	var instances sync.WaitGroup
	for range 20 {
		instances.Go(func() {
			queues, err := service.repository.SaveLostMatches(t.Context(), []session.ID{session.ID(id)}, service.now)
			if err != nil {
				t.Errorf("save: %v", err)
			}
			counted.Add(int64(len(queues)))
		})
	}
	instances.Wait()

	if counted.Load() != 1 {
		t.Fatalf("counted = %d, want 1", counted.Load())
	}
}

func TestAnEmptyClusterLosesNoMatch(t *testing.T) {
	service, fleet := newServiceWithFleet(t), newFleet(1)
	id := service.mustOpen(t, fleet)

	err := service.findLost(t.Context(), emptyCluster{}, "us-east")

	if err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want a complaint about the empty cluster", err)
	}
	assertLost(t, id, nil)
}

type emptyCluster struct{}

func (emptyCluster) ListServers(context.Context) ([]string, error) {
	return nil, nil
}
