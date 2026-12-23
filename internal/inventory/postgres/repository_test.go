package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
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

func newHandler() *application.GrantItemHandler {
	return application.NewGrantItemHandler(postgres.NewRepository(pool))
}

func grantItem(t *testing.T, id string, quantity int64) application.GrantItem {
	t.Helper()
	return application.GrantItem{GrantID: t.Name() + id, PlayerID: t.Name(), ItemID: "gold", Quantity: quantity}
}

func assertQuantity(t *testing.T, want int64) {
	t.Helper()
	var got int64
	err := pool.QueryRow(t.Context(), "SELECT coalesce(sum(quantity), 0)::bigint FROM stacks WHERE player_id = $1", t.Name()).Scan(&got)
	if err != nil {
		t.Fatalf("read quantity: %v", err)
	}
	if got != want {
		t.Fatalf("quantity = %d, want %d", got, want)
	}
}

func handleConcurrently(t *testing.T, commands []application.GrantItem) {
	t.Helper()
	handler := newHandler()
	results := make(chan error, len(commands))
	for _, cmd := range commands {
		go func() { results <- handler.Handle(t.Context(), cmd) }()
	}
	for range commands {
		if err := <-results; err != nil {
			t.Errorf("Handle: %v", err)
		}
	}
}

func TestGrantsAccumulate(t *testing.T) {
	handler := newHandler()

	for _, cmd := range []application.GrantItem{grantItem(t, "1", 2), grantItem(t, "2", 3)} {
		if err := handler.Handle(t.Context(), cmd); err != nil {
			t.Fatalf("Handle: %v", err)
		}
	}

	assertQuantity(t, 5)
}

func TestConcurrentGrantsAreAllApplied(t *testing.T) {
	commands := make([]application.GrantItem, 50)
	for i := range commands {
		commands[i] = grantItem(t, fmt.Sprint(i), 1)
	}

	handleConcurrently(t, commands)

	assertQuantity(t, 50)
}

func TestConcurrentReplaysAreAppliedOnce(t *testing.T) {
	commands := make([]application.GrantItem, 20)
	for i := range commands {
		commands[i] = grantItem(t, "1", 1)
	}

	handleConcurrently(t, commands)

	assertQuantity(t, 1)
}

func TestReplayNearTheLimitSucceeds(t *testing.T) {
	handler := newHandler()
	cmd := grantItem(t, "1", math.MaxInt64)

	for range 2 {
		if err := handler.Handle(t.Context(), cmd); err != nil {
			t.Fatalf("Handle: %v", err)
		}
	}

	assertQuantity(t, math.MaxInt64)
}

func TestRejectedGrantIsNotRecorded(t *testing.T) {
	handler := newHandler()
	if err := handler.Handle(t.Context(), grantItem(t, "1", math.MaxInt64)); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	err := handler.Handle(t.Context(), grantItem(t, "2", 1))

	if !errors.Is(err, inventory.ErrQuantityOverflow) {
		t.Fatalf("err = %v, want %v", err, inventory.ErrQuantityOverflow)
	}
	assertQuantity(t, math.MaxInt64)
	var grants int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM grants WHERE player_id = $1", t.Name()).Scan(&grants); err != nil {
		t.Fatalf("count grants: %v", err)
	}
	if grants != 1 {
		t.Fatalf("grants = %d, want 1", grants)
	}
}

func TestReusedGrantIDIsRejected(t *testing.T) {
	handler := newHandler()
	original := grantItem(t, "1", 1)
	if err := handler.Handle(t.Context(), original); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	otherPlayer, otherItem, otherQuantity := original, original, original
	otherPlayer.PlayerID += "-other"
	otherItem.ItemID = "silver"
	otherQuantity.Quantity = 2

	for _, cmd := range []application.GrantItem{otherPlayer, otherItem, otherQuantity} {
		if err := handler.Handle(t.Context(), cmd); !errors.Is(err, inventory.ErrGrantConflict) {
			t.Errorf("Handle(%+v) = %v, want %v", cmd, err, inventory.ErrGrantConflict)
		}
	}

	assertQuantity(t, 1)
}
