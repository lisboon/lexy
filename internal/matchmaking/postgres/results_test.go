package postgres_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/application"
)

func (s *service) finish(ctx context.Context, id matchmaking.MatchID, values map[string]any) error {
	return application.NewFinishMatchHandler(s.repository, s.clock).Handle(ctx, string(id), values)
}

func (s *service) mustMatch(t *testing.T) matchmaking.MatchID {
	t.Helper()
	s.mustCreate(t, "1", "a", "b")
	s.mustCreate(t, "2", "c", "d")
	s.mustForm(t, 1)
	var id matchmaking.MatchID
	if err := pool.QueryRow(t.Context(), "SELECT id FROM matches").Scan(&id); err != nil {
		t.Fatalf("read the match: %v", err)
	}
	return id
}

func assertResult(t *testing.T, id matchmaking.MatchID, at time.Time, want string) {
	t.Helper()
	var finishedAt time.Time
	var result string
	if err := pool.QueryRow(t.Context(), "SELECT finished_at, result::text FROM matches WHERE id = $1", id).Scan(&finishedAt, &result); err != nil {
		t.Fatalf("read the result: %v", err)
	}
	if result != want || !finishedAt.Equal(at.Truncate(time.Microsecond)) {
		t.Fatalf("result = %s at %v, want %s at %v", result, finishedAt, want, at)
	}
}

func TestFirstResultOfAMatchStays(t *testing.T) {
	service := newService(t)
	id, finishedAt := service.mustMatch(t), service.now
	win := map[string]any{"winner": 0, "score": []any{13, 9}}
	if err := service.finish(t.Context(), id, win); err != nil {
		t.Fatalf("finish: %v", err)
	}
	service.now = service.now.Add(time.Minute)

	if err := service.finish(t.Context(), id, win); err != nil {
		t.Fatalf("the same result again: %v", err)
	}
	if err := service.finish(t.Context(), id, map[string]any{"winner": 1}); !errors.Is(err, matchmaking.ErrResultConflict) {
		t.Fatalf("err = %v, want %v", err, matchmaking.ErrResultConflict)
	}

	assertResult(t, id, finishedAt, `{"score":[13,9],"winner":0}`)
}

func TestOnlyADeliveredMatchFinishes(t *testing.T) {
	service, fleet := newServiceWithFleet(t), newFleet(1)
	if err := service.finish(t.Context(), "unknown", map[string]any{}); !errors.Is(err, matchmaking.ErrMatchNotFound) {
		t.Fatalf("unknown match = %v, want %v", err, matchmaking.ErrMatchNotFound)
	}
	id := service.mustMatch(t)
	if err := service.finish(t.Context(), id, map[string]any{}); !errors.Is(err, matchmaking.ErrMatchNotFound) {
		t.Fatalf("match without a server = %v, want %v", err, matchmaking.ErrMatchNotFound)
	}
	if err := service.open(t.Context(), fleet); err != nil {
		t.Fatalf("open: %v", err)
	}
	service.now = service.now.Add(time.Hour)
	if err := service.close(t.Context(), fleet); err != nil || len(fleet.running) != 0 {
		t.Fatalf("running = %d, err = %v, want the server closed", len(fleet.running), err)
	}

	if err := service.finish(t.Context(), id, map[string]any{}); err != nil {
		t.Fatalf("finish after the server closed: %v", err)
	}

	assertResult(t, id, service.now, "{}")
}

func TestServerOfAFinishedMatchIsStillClosed(t *testing.T) {
	service, fleet := newServiceWithFleet(t), newFleet(1)
	id := service.mustMatch(t)
	if err := service.open(t.Context(), fleet); err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := service.finish(t.Context(), id, map[string]any{}); err != nil {
		t.Fatalf("finish: %v", err)
	}
	service.now = service.now.Add(time.Hour)

	if err := service.close(t.Context(), fleet); err != nil || len(fleet.running) != 0 {
		t.Fatalf("running = %d, err = %v, want the server closed", len(fleet.running), err)
	}
}

func TestAnyResultInJSONIsSaved(t *testing.T) {
	nested := map[string]any{}
	for range 3000 {
		nested = map[string]any{"a": nested}
	}
	for name, values := range map[string]map[string]any{
		"zero byte": {"name": "a\x00b"},
		"accents":   {"name": "São Paulo 🎮"},
		"nested":    nested,
		"large":     {"name": strings.Repeat("a", 60<<10)},
	} {
		t.Run(name, func(t *testing.T) {
			service := newService(t)
			id := service.mustMatch(t)

			for range 2 {
				if err := service.finish(t.Context(), id, values); err != nil {
					t.Fatalf("finish: %.300v", err)
				}
			}
		})
	}
}

func TestOneOfManyResultsWins(t *testing.T) {
	service := newService(t)
	id := service.mustMatch(t)
	var finished, refused atomic.Int32
	var calls sync.WaitGroup
	for i := range 40 {
		calls.Go(func() {
			switch err := service.finish(t.Context(), id, map[string]any{"winner": i % 2}); {
			case err == nil:
				finished.Add(1)
			case errors.Is(err, matchmaking.ErrResultConflict):
				refused.Add(1)
			default:
				t.Errorf("finish: %v", err)
			}
		})
	}
	calls.Wait()

	if finished.Load() != 20 || refused.Load() != 20 {
		t.Fatalf("finished = %d, refused = %d, want 20 of each", finished.Load(), refused.Load())
	}
}
