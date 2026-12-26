package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lisboon/lexy/internal/inventory"
	"github.com/lisboon/lexy/internal/inventory/application"
	"github.com/lisboon/lexy/internal/inventory/postgres"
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

func newHandler(t *testing.T) *application.ApplyTransactionsHandler {
	t.Helper()
	if _, err := pool.Exec(t.Context(), "TRUNCATE inventories CASCADE"); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	return application.NewApplyTransactionsHandler(postgres.NewRepository(pool))
}

func gold(transactionID, playerID string, quantity int64) application.TransactionRequest {
	return application.TransactionRequest{
		TransactionID: transactionID,
		Changes:       []inventory.Change{{PlayerID: inventory.PlayerID(playerID), ItemID: "gold", Quantity: quantity}},
		Reason:        "match_reward",
		Metadata:      map[string]string{"match_id": "123"},
	}
}

func handle(t *testing.T, handler *application.ApplyTransactionsHandler, requests ...application.TransactionRequest) []error {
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

func TestRejectedTransactionDoesNotAffectTheBatch(t *testing.T) {
	handler := newHandler(t)
	handle(t, handler, gold("full", "b", math.MaxInt64))

	errs := handle(t, handler, gold("1", "a", 1), gold("2", "b", 1), gold("3", "c", 1))

	if errs[0] != nil || !errors.Is(errs[1], inventory.ErrQuantityOverflow) || errs[2] != nil {
		t.Fatalf("errs = %v, want only the second to overflow", errs)
	}
	assertGold(t, "a", 1)
	assertGold(t, "b", math.MaxInt64)
	assertGold(t, "c", 1)
	if got := queryInt(t, "SELECT count(*) FROM transactions WHERE id = $1", "2"); got != 0 {
		t.Fatalf("recorded rejected transactions = %d, want 0", got)
	}
}

func TestReplayedBatchIsAppliedOnce(t *testing.T) {
	handler := newHandler(t)
	batch := []application.TransactionRequest{gold("1", "a", 2), gold("2", "a", 3), gold("3", "b", math.MaxInt64)}
	handle(t, handler, batch...)

	for i, err := range handle(t, handler, batch...) {
		if !errors.Is(err, inventory.ErrTransactionAlreadyApplied) {
			t.Errorf("errs[%d] = %v, want %v", i, err, inventory.ErrTransactionAlreadyApplied)
		}
	}

	assertGold(t, "a", 5)
	assertGold(t, "b", math.MaxInt64)
}

func TestReusedTransactionIDIsRejected(t *testing.T) {
	handler := newHandler(t)
	handle(t, handler, gold("1", "a", 1))
	otherReason := gold("1", "a", 1)
	otherReason.Reason = "chest_opened"

	for i, err := range handle(t, handler, gold("1", "b", 1), gold("1", "a", 2), otherReason) {
		if !errors.Is(err, inventory.ErrTransactionConflict) {
			t.Errorf("errs[%d] = %v, want %v", i, err, inventory.ErrTransactionConflict)
		}
	}

	assertGold(t, "a", 1)
	assertGold(t, "b", 0)
}

func TestRejectedTransactionLeavesNoInventory(t *testing.T) {
	handler := newHandler(t)
	handle(t, handler, gold("1", "a", 1))

	handle(t, handler, gold("1", "b", 1), gold("2", "c", 1))

	if got := queryInt(t, "SELECT count(*) FROM inventories WHERE player_id = 'b'"); got != 0 {
		t.Fatalf("inventories of the rejected player = %d, want 0", got)
	}
	assertGold(t, "a", 1)
	assertGold(t, "c", 1)
}

func TestTransactionIsRecorded(t *testing.T) {
	handler := newHandler(t)
	handle(t, handler, gold("1", "a", 1))

	got := queryInt(t, "SELECT count(*) FROM transactions WHERE id = $1 AND player_id = 'a' AND quantities = '{\"gold\": 1}' AND reason = 'match_reward' AND metadata = '{\"match_id\": \"123\"}'", "1")

	if got != 1 {
		t.Fatalf("matching transactions = %d, want 1", got)
	}
}

func TestSpentStackIsRemoved(t *testing.T) {
	handler := newHandler(t)
	handle(t, handler, gold("1", "a", 5), gold("2", "b", 5))

	errs := handle(t, handler, gold("3", "a", -5), gold("4", "b", -6), gold("5", "c", 1), gold("6", "c", -1))

	if errs[0] != nil || !errors.Is(errs[1], inventory.ErrInsufficientQuantity) || errs[2] != nil || errs[3] != nil {
		t.Fatalf("errs = %v, want only the second to lack items", errs)
	}
	assertGold(t, "b", 5)
	if got := queryInt(t, "SELECT count(*) FROM stacks WHERE player_id <> 'b'"); got != 0 {
		t.Fatalf("empty stacks = %d, want 0", got)
	}
}

func TestConcurrentSpendingNeverExceedsTheStack(t *testing.T) {
	const callers, stock = 40, 15
	handler := newHandler(t)
	handle(t, handler, gold("stock", "a", stock))
	outcomes := make(chan error, callers)

	for caller := range callers {
		go func() {
			results, err := handler.Handle(t.Context(), []application.TransactionRequest{gold(fmt.Sprint(caller), "a", -1)})
			for _, result := range results {
				err = errors.Join(err, result.Err)
			}
			outcomes <- err
		}()
	}
	spent := 0
	for range callers {
		switch err := <-outcomes; {
		case err == nil:
			spent++
		case !errors.Is(err, inventory.ErrInsufficientQuantity):
			t.Errorf("err = %v, want %v", err, inventory.ErrInsufficientQuantity)
		}
	}

	if spent != stock {
		t.Fatalf("spent = %d, want %d", spent, stock)
	}
	assertGold(t, "a", 0)
}

func TestInventoryIsReadInPages(t *testing.T) {
	handler := newHandler(t)
	changes := make([]inventory.Change, 5)
	for i, itemID := range []inventory.ItemID{"b", "A", "item-10", "item-2", "a"} {
		changes[i] = inventory.Change{PlayerID: "a", ItemID: itemID, Quantity: int64(i + 1)}
	}
	handle(t, handler, gold("1", "b", 7), application.TransactionRequest{TransactionID: "2", Changes: changes, Reason: "test"})
	reader := application.NewGetInventoryHandler(postgres.NewRepository(pool))

	got := make(map[inventory.ItemID]int64)
	request := application.InventoryRequest{PlayerID: "a", PageSize: 2}
	for _, want := range []int{2, 2, 1} {
		page, err := reader.Handle(t.Context(), request)
		if err != nil {
			t.Fatalf("Handle: %v", err)
		}
		if len(page.Stacks) != want {
			t.Fatalf("page has %d stacks, want %d", len(page.Stacks), want)
		}
		for _, stack := range page.Stacks {
			got[stack.ItemID] = stack.Quantity
		}
		request.PageToken = page.NextPageToken
	}

	if request.PageToken != "" {
		t.Fatalf("last page token = %q, want none", request.PageToken)
	}
	if want := (map[inventory.ItemID]int64{"b": 1, "A": 2, "item-10": 3, "item-2": 4, "a": 5}); !maps.Equal(got, want) {
		t.Fatalf("inventory = %v, want %v", got, want)
	}
}

func TestUnknownPlayerHasNoItems(t *testing.T) {
	newHandler(t)

	page, err := application.NewGetInventoryHandler(postgres.NewRepository(pool)).Handle(t.Context(), application.InventoryRequest{PlayerID: "nobody"})

	if err != nil || len(page.Stacks) != 0 || page.NextPageToken != "" {
		t.Fatalf("page = %+v, err = %v, want an empty page", page, err)
	}
}

func TestLockedPlayerDoesNotHoldTheConnection(t *testing.T) {
	const lockNotAvailable = "55P03"
	handler := newHandler(t)
	handle(t, handler, gold("1", "a", 1))
	holder, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	defer func() { _ = holder.Rollback(context.Background()) }()
	if _, err := holder.Exec(t.Context(), "SELECT FROM inventories WHERE player_id = 'a' FOR UPDATE"); err != nil {
		t.Fatalf("lock: %v", err)
	}

	_, err = handler.Handle(t.Context(), []application.TransactionRequest{gold("2", "a", 1)})

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != lockNotAvailable {
		t.Fatalf("err = %v, want code %s", err, lockNotAvailable)
	}
}

func TestAbandonedTransactionsExpire(t *testing.T) {
	var got string
	if err := pool.QueryRow(t.Context(), "SHOW idle_in_transaction_session_timeout").Scan(&got); err != nil {
		t.Fatalf("query: %v", err)
	}

	if got != "5s" {
		t.Fatalf("idle_in_transaction_session_timeout = %s, want 5s", got)
	}
}

func TestConcurrentBatchesOnTheSamePlayers(t *testing.T) {
	const batches, players = 40, 10
	handler := newHandler(t)
	failures := make(chan error, batches)

	for batch := range batches {
		requests := make([]application.TransactionRequest, players)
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

func TestConcurrentBatchesWithTheSameTransactionIDs(t *testing.T) {
	for round := range 10 {
		t.Run(fmt.Sprint(round), testConcurrentBatchesWithTheSameTransactionIDs)
	}
}

func testConcurrentBatchesWithTheSameTransactionIDs(t *testing.T) {
	const batches, transactions = 8, 10
	handler := newHandler(t)
	type outcome struct {
		results []application.TransactionResult
		err     error
	}
	outcomes := make(chan outcome, batches)

	for batch := range batches {
		requests := make([]application.TransactionRequest, transactions)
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
				applied[result.TransactionID]++
			case !errors.Is(result.Err, inventory.ErrTransactionConflict):
				t.Errorf("err = %v, want %v", result.Err, inventory.ErrTransactionConflict)
			}
		}
	}
	for i := range transactions {
		if got := applied[fmt.Sprint(i)]; got != 1 {
			t.Errorf("transaction %d applied %d times, want 1", i, got)
		}
	}
	if got := queryInt(t, "SELECT count(*) FROM inventories"); got != transactions {
		t.Errorf("inventories = %d, want %d", got, transactions)
	}
}

func TestOldTransactionsAreDeletedAndTheItemsStay(t *testing.T) {
	handler, repository := newHandler(t), postgres.NewRepository(pool)
	handle(t, handler, gold("old", "a", 10), gold("older", "a", 5), gold("oldest", "a", 5), gold("new", "a", 5))
	before := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := pool.Exec(t.Context(), "UPDATE transactions SET created_at = $1 WHERE id <> 'new'", before); err != nil {
		t.Fatalf("age the transaction: %v", err)
	}

	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	unlock := lock(t, "SELECT 1 FROM transactions WHERE id = 'old' FOR UPDATE")
	if deleted, err := repository.DeleteTransactions(ctx, before, 10); deleted != 2 || err != nil {
		t.Fatalf("deleted = %d, err = %v, want the two that are not locked", deleted, err)
	}
	unlock()

	for _, want := range []int64{1, 0} {
		if deleted, err := repository.DeleteTransactions(t.Context(), before, 10); deleted != want || err != nil {
			t.Fatalf("deleted = %d, err = %v, want %d", deleted, err, want)
		}
	}

	stacks, err := repository.ListStacks(t.Context(), "a", "", 10)
	if want := []inventory.Stack{{ItemID: "gold", Quantity: 25}}; !slices.Equal(stacks, want) || err != nil {
		t.Fatalf("stacks = %v, err = %v, want %v", stacks, err, want)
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
