package application_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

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
		make(map[inventory.GrantID]inventory.Grant),
	)}
}

func (r *memoryRepository) UpdateLedger(ctx context.Context, _ []inventory.Grant, update func(*inventory.Ledger)) error {
	if err := errors.Join(r.err, ctx.Err()); err != nil {
		return err
	}
	update(r.ledger)
	return nil
}

func request(id string, quantity int64) application.GrantRequest {
	return application.GrantRequest{
		GrantID:  id,
		PlayerID: "player-" + id,
		Items:    []inventory.Item{{ID: "gold", Quantity: quantity}},
		Reason:   "test",
	}
}

func TestGrantItemsReturnsOneResultPerGrant(t *testing.T) {
	repository := newMemoryRepository()
	handler := application.NewGrantItemsHandler(repository)

	results, err := handler.Handle(t.Context(), []application.GrantRequest{
		request("1", 5), request("2", 0), request("3", 7), request("1", 5), request("1", 6),
	})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	want := []application.GrantResult{
		{GrantID: "1"},
		{GrantID: "2", Err: inventory.ErrInvalidQuantity},
		{GrantID: "3"},
		{GrantID: "1", Err: inventory.ErrGrantAlreadyApplied},
		{GrantID: "1", Err: inventory.ErrGrantConflict},
	}
	for i := range want {
		if results[i].GrantID != want[i].GrantID || !errors.Is(results[i].Err, want[i].Err) {
			t.Errorf("results[%d] = %+v, want %+v", i, results[i], want[i])
		}
	}
	if first, third := repository.ledger.Quantity("player-1", "gold"), repository.ledger.Quantity("player-3", "gold"); first != 5 || third != 7 {
		t.Fatalf("gold = %d and %d, want 5 and 7", first, third)
	}
}

func TestGrantItemsFinishesWhenCallerIsGone(t *testing.T) {
	repository := newMemoryRepository()
	handler := application.NewGrantItemsHandler(repository)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := handler.Handle(ctx, []application.GrantRequest{request("1", 5)}); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if got := repository.ledger.Quantity("player-1", "gold"); got != 5 {
		t.Fatalf("gold = %d, want 5", got)
	}
}

func TestGrantItemsSkipsRepositoryWhenNothingIsValid(t *testing.T) {
	repository := newMemoryRepository()
	repository.err = errors.New("database unavailable")
	handler := application.NewGrantItemsHandler(repository)

	results, err := handler.Handle(t.Context(), []application.GrantRequest{request("1", 0)})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if !errors.Is(results[0].Err, inventory.ErrInvalidQuantity) {
		t.Fatalf("err = %v, want %v", results[0].Err, inventory.ErrInvalidQuantity)
	}
}

func TestGrantItemsReturnsRepositoryFailure(t *testing.T) {
	repository := newMemoryRepository()
	repository.err = errors.New("database unavailable")
	handler := application.NewGrantItemsHandler(repository)

	_, err := handler.Handle(t.Context(), []application.GrantRequest{request("1", 5)})

	if !errors.Is(err, repository.err) {
		t.Fatalf("err = %v, want %v", err, repository.err)
	}
}

func TestGrantItemsLimitsBatchSize(t *testing.T) {
	handler := application.NewGrantItemsHandler(newMemoryRepository())

	for _, size := range []int{0, 101} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			_, err := handler.Handle(t.Context(), make([]application.GrantRequest, size))

			if !errors.Is(err, application.ErrInvalidBatchSize) {
				t.Fatalf("err = %v, want %v", err, application.ErrInvalidBatchSize)
			}
		})
	}
}
