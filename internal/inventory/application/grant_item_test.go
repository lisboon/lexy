package application_test

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/lisboon/lexy/internal/inventory"
	"github.com/lisboon/lexy/internal/inventory/application"
)

type memoryRepository struct {
	grants  map[inventory.PlayerID][]inventory.Grant
	applied map[inventory.GrantID]bool
	getErr  error
	saveErr error
}

func newMemoryRepository() *memoryRepository {
	return &memoryRepository{
		grants:  make(map[inventory.PlayerID][]inventory.Grant),
		applied: make(map[inventory.GrantID]bool),
	}
}

func (r *memoryRepository) Get(_ context.Context, playerID inventory.PlayerID) (*inventory.Inventory, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	inv := inventory.NewInventory(playerID)
	for _, grant := range r.grants[playerID] {
		if err := inv.Apply(grant); err != nil {
			return nil, err
		}
	}
	return inv, nil
}

func (r *memoryRepository) Save(_ context.Context, _ *inventory.Inventory, grant inventory.Grant) error {
	if r.saveErr != nil {
		return r.saveErr
	}
	if r.applied[grant.ID()] {
		return inventory.ErrGrantAlreadyApplied
	}
	r.applied[grant.ID()] = true
	r.grants[grant.PlayerID()] = append(r.grants[grant.PlayerID()], grant)
	return nil
}

func quantity(t *testing.T, repository *memoryRepository, playerID inventory.PlayerID, itemID inventory.ItemID) int64 {
	t.Helper()
	inv, err := repository.Get(t.Context(), playerID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	return inv.Quantity(itemID)
}

func TestGrantItemAddsItemToInventory(t *testing.T) {
	repository := newMemoryRepository()
	handler := application.NewGrantItemHandler(repository)

	err := handler.Handle(t.Context(), application.GrantItem{GrantID: "grant-1", PlayerID: "player-1", ItemID: "sword", Quantity: 2})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if got := quantity(t, repository, "player-1", "sword"); got != 2 {
		t.Fatalf("quantity = %d, want 2", got)
	}
}

func TestGrantItemIsIdempotent(t *testing.T) {
	repository := newMemoryRepository()
	handler := application.NewGrantItemHandler(repository)
	cmd := application.GrantItem{GrantID: "grant-1", PlayerID: "player-1", ItemID: "sword", Quantity: 1}

	for range 2 {
		if err := handler.Handle(t.Context(), cmd); err != nil {
			t.Fatalf("Handle: %v", err)
		}
	}

	if got := quantity(t, repository, "player-1", "sword"); got != 1 {
		t.Fatalf("quantity = %d, want 1", got)
	}
}

func TestGrantItemRejectsInvalidCommand(t *testing.T) {
	repository := newMemoryRepository()
	handler := application.NewGrantItemHandler(repository)

	err := handler.Handle(t.Context(), application.GrantItem{GrantID: "grant-1", PlayerID: "player-1", ItemID: "sword"})

	if !errors.Is(err, inventory.ErrInvalidQuantity) {
		t.Fatalf("err = %v, want %v", err, inventory.ErrInvalidQuantity)
	}
}

func TestGrantItemReturnsRepositoryFailure(t *testing.T) {
	repository := newMemoryRepository()
	repository.saveErr = errors.New("database unavailable")
	handler := application.NewGrantItemHandler(repository)

	err := handler.Handle(t.Context(), application.GrantItem{GrantID: "grant-1", PlayerID: "player-1", ItemID: "sword", Quantity: 1})

	if !errors.Is(err, repository.saveErr) {
		t.Fatalf("err = %v, want %v", err, repository.saveErr)
	}
}

func TestGrantItemReturnsLoadFailure(t *testing.T) {
	repository := newMemoryRepository()
	repository.getErr = errors.New("database unavailable")
	handler := application.NewGrantItemHandler(repository)

	err := handler.Handle(t.Context(), application.GrantItem{GrantID: "grant-1", PlayerID: "player-1", ItemID: "sword", Quantity: 1})

	if !errors.Is(err, repository.getErr) {
		t.Fatalf("err = %v, want %v", err, repository.getErr)
	}
}

func TestGrantItemRejectsOverflow(t *testing.T) {
	repository := newMemoryRepository()
	handler := application.NewGrantItemHandler(repository)
	if err := handler.Handle(t.Context(), application.GrantItem{GrantID: "grant-1", PlayerID: "player-1", ItemID: "gold", Quantity: math.MaxInt64}); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	err := handler.Handle(t.Context(), application.GrantItem{GrantID: "grant-2", PlayerID: "player-1", ItemID: "gold", Quantity: 1})

	if !errors.Is(err, inventory.ErrQuantityOverflow) {
		t.Fatalf("err = %v, want %v", err, inventory.ErrQuantityOverflow)
	}
}
