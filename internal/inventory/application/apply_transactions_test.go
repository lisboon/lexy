package application_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/inventory"
	"github.com/lisboon/lexy/internal/inventory/application"
)

type memoryRepository struct {
	ledger *inventory.Ledger
	err    error
}

func newMemoryRepository() *memoryRepository {
	return &memoryRepository{ledger: inventory.NewLedger(
		make(map[inventory.PlayerID]*inventory.Inventory),
		make(map[inventory.TransactionID]inventory.Transaction),
	)}
}

func (r *memoryRepository) UpdateLedger(ctx context.Context, _ []inventory.Transaction, update func(*inventory.Ledger)) error {
	if err := errors.Join(r.err, ctx.Err()); err != nil {
		return err
	}
	update(r.ledger)
	return nil
}

func request(id string, quantity int64) application.TransactionRequest {
	return application.TransactionRequest{
		TransactionID: id,
		Changes:       []inventory.Change{{PlayerID: inventory.PlayerID("player-" + id), ItemID: "gold", Quantity: quantity}},
		Reason:        "test",
	}
}

func TestApplyTransactionsReturnsOneResultPerTransaction(t *testing.T) {
	repository := newMemoryRepository()
	handler := application.NewApplyTransactionsHandler(repository)

	results, err := handler.Handle(t.Context(), []application.TransactionRequest{
		request("1", 5), request("2", 0), request("3", 7), request("1", 5), request("1", 6),
	})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	want := []application.TransactionResult{
		{TransactionID: "1"},
		{TransactionID: "2", Err: inventory.ErrInvalidQuantity},
		{TransactionID: "3"},
		{TransactionID: "1", Err: inventory.ErrTransactionAlreadyApplied},
		{TransactionID: "1", Err: inventory.ErrTransactionConflict},
	}
	for i := range want {
		if results[i].TransactionID != want[i].TransactionID || !errors.Is(results[i].Err, want[i].Err) {
			t.Errorf("results[%d] = %+v, want %+v", i, results[i], want[i])
		}
	}
	if first, third := repository.ledger.Quantity("player-1", "gold"), repository.ledger.Quantity("player-3", "gold"); first != 5 || third != 7 {
		t.Fatalf("gold = %d and %d, want 5 and 7", first, third)
	}
}

func TestApplyTransactionsFinishesWhenCallerIsGone(t *testing.T) {
	repository := newMemoryRepository()
	handler := application.NewApplyTransactionsHandler(repository)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := handler.Handle(ctx, []application.TransactionRequest{request("1", 5)}); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if got := repository.ledger.Quantity("player-1", "gold"); got != 5 {
		t.Fatalf("gold = %d, want 5", got)
	}
}

type repositoryFunc func(ctx context.Context) error

func (f repositoryFunc) UpdateLedger(ctx context.Context, _ []inventory.Transaction, _ func(*inventory.Ledger)) error {
	return f(ctx)
}

func TestApplyTransactionsHasFiveSeconds(t *testing.T) {
	handler := application.NewApplyTransactionsHandler(repositoryFunc(func(ctx context.Context) error {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 5*time.Second {
			t.Errorf("deadline = %v, want at most 5 seconds from now", deadline)
		}
		return nil
	}))

	if _, err := handler.Handle(t.Context(), []application.TransactionRequest{request("1", 5)}); err != nil {
		t.Fatalf("Handle: %v", err)
	}
}

func TestApplyTransactionsSkipsRepositoryWhenNothingIsValid(t *testing.T) {
	repository := newMemoryRepository()
	repository.err = errors.New("database unavailable")
	handler := application.NewApplyTransactionsHandler(repository)

	results, err := handler.Handle(t.Context(), []application.TransactionRequest{request("1", 0)})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if !errors.Is(results[0].Err, inventory.ErrInvalidQuantity) {
		t.Fatalf("err = %v, want %v", results[0].Err, inventory.ErrInvalidQuantity)
	}
}

func TestApplyTransactionsReturnsRepositoryFailure(t *testing.T) {
	repository := newMemoryRepository()
	repository.err = errors.New("database unavailable")
	handler := application.NewApplyTransactionsHandler(repository)

	_, err := handler.Handle(t.Context(), []application.TransactionRequest{request("1", 5)})

	if !errors.Is(err, repository.err) {
		t.Fatalf("err = %v, want %v", err, repository.err)
	}
}

func TestApplyTransactionsLimitsBatchSize(t *testing.T) {
	handler := application.NewApplyTransactionsHandler(newMemoryRepository())

	for _, size := range []int{0, 101} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			_, err := handler.Handle(t.Context(), make([]application.TransactionRequest, size))

			if !errors.Is(err, application.ErrInvalidBatchSize) {
				t.Fatalf("err = %v, want %v", err, application.ErrInvalidBatchSize)
			}
		})
	}
}
