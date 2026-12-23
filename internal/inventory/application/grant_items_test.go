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
	inventories map[inventory.PlayerID]*inventory.Inventory
	applied     map[inventory.GrantID]inventory.Grant
	err         error
}

func newMemoryRepository() *memoryRepository {
	return &memoryRepository{
		inventories: make(map[inventory.PlayerID]*inventory.Inventory),
		applied:     make(map[inventory.GrantID]inventory.Grant),
	}
}

func (r *memoryRepository) ApplyGrant(_ context.Context, grant inventory.Grant, apply func(*inventory.Inventory) error) error {
	if r.err != nil {
		return r.err
	}
	if recorded, ok := r.applied[grant.ID()]; ok {
		if recorded != grant {
			return inventory.ErrGrantConflict
		}
		return inventory.ErrGrantAlreadyApplied
	}
	inv, ok := r.inventories[grant.PlayerID()]
	if !ok {
		inv = inventory.NewInventory(grant.PlayerID())
		r.inventories[grant.PlayerID()] = inv
	}
	if err := apply(inv); err != nil {
		return err
	}
	r.applied[grant.ID()] = grant
	return nil
}

func TestGrantItemAddsItemToInventory(t *testing.T) {
	repository := newMemoryRepository()
	handler := application.NewGrantItemHandler(repository)

	err := handler.Handle(t.Context(), application.GrantItem{GrantID: "grant-1", PlayerID: "player-1", ItemID: "sword", Quantity: 2})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if got := repository.inventories["player-1"].Quantity("sword"); got != 2 {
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

	if got := repository.inventories["player-1"].Quantity("sword"); got != 1 {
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
	repository.err = errors.New("database unavailable")
	handler := application.NewGrantItemHandler(repository)

	err := handler.Handle(t.Context(), application.GrantItem{GrantID: "grant-1", PlayerID: "player-1", ItemID: "sword", Quantity: 1})

	if !errors.Is(err, repository.err) {
		t.Fatalf("err = %v, want %v", err, repository.err)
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

func TestGrantItemReplayNearTheLimitSucceeds(t *testing.T) {
	handler := application.NewGrantItemHandler(newMemoryRepository())
	cmd := application.GrantItem{GrantID: "grant-1", PlayerID: "player-1", ItemID: "gold", Quantity: math.MaxInt64}

	for range 2 {
		if err := handler.Handle(t.Context(), cmd); err != nil {
			t.Fatalf("Handle: %v", err)
		}
	}
}

func TestGrantItemRejectsReusedGrantID(t *testing.T) {
	handler := application.NewGrantItemHandler(newMemoryRepository())
	if err := handler.Handle(t.Context(), application.GrantItem{GrantID: "grant-1", PlayerID: "player-1", ItemID: "sword", Quantity: 1}); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	err := handler.Handle(t.Context(), application.GrantItem{GrantID: "grant-1", PlayerID: "player-1", ItemID: "sword", Quantity: 2})

	if !errors.Is(err, inventory.ErrGrantConflict) {
		t.Fatalf("err = %v, want %v", err, inventory.ErrGrantConflict)
	}
}
