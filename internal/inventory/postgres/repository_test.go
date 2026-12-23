package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/lisboon/lexy/internal/inventory"
	"github.com/lisboon/lexy/internal/inventory/application"
	"github.com/lisboon/lexy/internal/inventory/postgres"
)

var pool *pgxpool.Pool

func TestMain(m *testing.M) {
	code, err := run(m)
	if err != nil {
		log.Fatal(err)
	}
	os.Exit(code)
}

func run(m *testing.M) (code int, err error) {
	ctx := context.Background()

	migrations, err := filepath.Glob("migrations/*.sql")
	if err != nil {
		return 0, fmt.Errorf("list migrations: %w", err)
	}

	container, err := tcpostgres.Run(ctx, "postgres:18-alpine",
		tcpostgres.WithOrderedInitScripts(migrations...),
		tcpostgres.BasicWaitStrategies(),
	)
	defer func() {
		err = errors.Join(err, testcontainers.TerminateContainer(container))
	}()
	if err != nil {
		return 0, fmt.Errorf("start postgres: %w", err)
	}

	url, err := container.ConnectionString(ctx)
	if err != nil {
		return 0, fmt.Errorf("read connection string: %w", err)
	}
	pool, err = pgxpool.New(ctx, url)
	if err != nil {
		return 0, fmt.Errorf("create pool: %w", err)
	}
	defer pool.Close()

	return m.Run(), nil
}

func newHandler(t *testing.T) *application.GrantItemsHandler {
	t.Helper()
	if _, err := pool.Exec(t.Context(), "TRUNCATE inventories CASCADE"); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	return application.NewGrantItemsHandler(postgres.NewRepository(pool))
}

func gold(grantID, playerID string, quantity int64) application.GrantRequest {
	return application.GrantRequest{
		GrantID:  grantID,
		PlayerID: playerID,
		Items:    []inventory.Item{{ID: "gold", Quantity: quantity}},
		Reason:   "match_reward",
		Metadata: map[string]string{"match_id": "123"},
	}
}

func handle(t *testing.T, handler *application.GrantItemsHandler, requests ...application.GrantRequest) []error {
	t.Helper()
	results, err := handler.Handle(t.Context(), requests)
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	errs := make([]error, len(results))
	for i, result := range results {
		errs[i] = result.Err
	}
	return errs
}

func queryInt(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	var value int64
	if err := pool.QueryRow(t.Context(), query, args...).Scan(&value); err != nil {
		t.Fatalf("query: %v", err)
	}
	return value
}

func assertGold(t *testing.T, playerID string, want int64) {
	t.Helper()
	got := queryInt(t, "SELECT coalesce(sum(quantity), 0)::bigint FROM stacks WHERE player_id = $1 AND item_id = 'gold'", playerID)
	if got != want {
		t.Fatalf("gold of player %s = %d, want %d", playerID, got, want)
	}
}

func TestRejectedGrantDoesNotAffectTheBatch(t *testing.T) {
	handler := newHandler(t)
	handle(t, handler, gold("full", "b", math.MaxInt64))

	errs := handle(t, handler, gold("1", "a", 1), gold("2", "b", 1), gold("3", "c", 1))

	if errs[0] != nil || !errors.Is(errs[1], inventory.ErrQuantityOverflow) || errs[2] != nil {
		t.Fatalf("errs = %v, want only the second to overflow", errs)
	}
	assertGold(t, "a", 1)
	assertGold(t, "b", math.MaxInt64)
	assertGold(t, "c", 1)
	if got := queryInt(t, "SELECT count(*) FROM grants WHERE id = $1", "2"); got != 0 {
		t.Fatalf("recorded rejected grants = %d, want 0", got)
	}
}

func TestReplayedBatchIsAppliedOnce(t *testing.T) {
	handler := newHandler(t)
	batch := []application.GrantRequest{gold("1", "a", 2), gold("2", "a", 3), gold("3", "b", math.MaxInt64)}
	handle(t, handler, batch...)

	for i, err := range handle(t, handler, batch...) {
		if !errors.Is(err, inventory.ErrGrantAlreadyApplied) {
			t.Errorf("errs[%d] = %v, want %v", i, err, inventory.ErrGrantAlreadyApplied)
		}
	}

	assertGold(t, "a", 5)
	assertGold(t, "b", math.MaxInt64)
}

func TestReusedGrantIDIsRejected(t *testing.T) {
	handler := newHandler(t)
	handle(t, handler, gold("1", "a", 1))
	otherReason := gold("1", "a", 1)
	otherReason.Reason = "chest_opened"

	for i, err := range handle(t, handler, gold("1", "b", 1), gold("1", "a", 2), otherReason) {
		if !errors.Is(err, inventory.ErrGrantConflict) {
			t.Errorf("errs[%d] = %v, want %v", i, err, inventory.ErrGrantConflict)
		}
	}

	assertGold(t, "a", 1)
	assertGold(t, "b", 0)
}

func TestRejectedGrantLeavesNoInventory(t *testing.T) {
	handler := newHandler(t)
	handle(t, handler, gold("1", "a", 1))

	handle(t, handler, gold("1", "b", 1), gold("2", "c", 1))

	if got := queryInt(t, "SELECT count(*) FROM inventories WHERE player_id = 'b'"); got != 0 {
		t.Fatalf("inventories of the rejected player = %d, want 0", got)
	}
	assertGold(t, "a", 1)
	assertGold(t, "c", 1)
}

func TestGrantRecordsItsOrigin(t *testing.T) {
	handler := newHandler(t)
	handle(t, handler, gold("1", "a", 1))

	got := queryInt(t, "SELECT count(*) FROM grants WHERE id = $1 AND reason = 'match_reward' AND metadata = '{\"match_id\": \"123\"}'", "1")

	if got != 1 {
		t.Fatalf("grants with origin = %d, want 1", got)
	}
}

func TestConcurrentBatchesOnTheSamePlayers(t *testing.T) {
	const batches, players = 40, 10
	handler := newHandler(t)
	failures := make(chan error, batches)

	for batch := range batches {
		requests := make([]application.GrantRequest, players)
		for player := range requests {
			requests[player] = gold(fmt.Sprint(batch, "-", player), fmt.Sprint(player), 1)
		}
		if batch%2 == 1 {
			slices.Reverse(requests)
		}
		go func() {
			results, err := handler.Handle(t.Context(), requests)
			for _, result := range results {
				err = errors.Join(err, result.Err)
			}
			failures <- err
		}()
	}
	for range batches {
		if err := <-failures; err != nil {
			t.Errorf("Handle: %v", err)
		}
	}

	for player := range players {
		assertGold(t, fmt.Sprint(player), batches)
	}
}

func TestConcurrentBatchesWithTheSameGrantIDs(t *testing.T) {
	for round := range 10 {
		t.Run(fmt.Sprint(round), testConcurrentBatchesWithTheSameGrantIDs)
	}
}

func testConcurrentBatchesWithTheSameGrantIDs(t *testing.T) {
	const batches, grants = 8, 10
	handler := newHandler(t)
	type outcome struct {
		results []application.GrantResult
		err     error
	}
	outcomes := make(chan outcome, batches)

	for batch := range batches {
		requests := make([]application.GrantRequest, grants)
		for i := range requests {
			requests[i] = gold(fmt.Sprint(i), fmt.Sprint(batch, "-", i), 1)
		}
		if batch%2 == 1 {
			slices.Reverse(requests)
		}
		go func() {
			results, err := handler.Handle(t.Context(), requests)
			outcomes <- outcome{results: results, err: err}
		}()
	}

	applied := make(map[string]int)
	for range batches {
		got := <-outcomes
		if got.err != nil {
			t.Fatalf("Handle: %v", got.err)
		}
		for _, result := range got.results {
			switch {
			case result.Err == nil:
				applied[result.GrantID]++
			case !errors.Is(result.Err, inventory.ErrGrantConflict):
				t.Errorf("err = %v, want %v", result.Err, inventory.ErrGrantConflict)
			}
		}
	}
	for i := range grants {
		if got := applied[fmt.Sprint(i)]; got != 1 {
			t.Errorf("grant %d applied %d times, want 1", i, got)
		}
	}
	if got := queryInt(t, "SELECT count(*) FROM inventories"); got != grants {
		t.Errorf("inventories = %d, want %d", got, grants)
	}
}
