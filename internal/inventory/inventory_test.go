package inventory_test

import (
	"errors"
	"math"
	"testing"

	"github.com/lisboon/lexy/internal/inventory"
)

func mustGrant(t *testing.T, id inventory.GrantID, playerID inventory.PlayerID, itemID inventory.ItemID, quantity int64) inventory.Grant {
	t.Helper()
	grant, err := inventory.NewGrant(id, playerID, itemID, quantity)
	if err != nil {
		t.Fatalf("NewGrant: %v", err)
	}
	return grant
}

func TestNewGrantRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name     string
		id       inventory.GrantID
		playerID inventory.PlayerID
		itemID   inventory.ItemID
		quantity int64
		want     error
	}{
		{"empty grant id", "", "player-1", "sword", 1, inventory.ErrEmptyID},
		{"empty player id", "grant-1", "", "sword", 1, inventory.ErrEmptyID},
		{"empty item id", "grant-1", "player-1", "", 1, inventory.ErrEmptyID},
		{"zero quantity", "grant-1", "player-1", "sword", 0, inventory.ErrInvalidQuantity},
		{"negative quantity", "grant-1", "player-1", "sword", -1, inventory.ErrInvalidQuantity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := inventory.NewGrant(tt.id, tt.playerID, tt.itemID, tt.quantity)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestApplyStacksQuantity(t *testing.T) {
	inv := inventory.NewInventory("player-1")

	for _, grant := range []inventory.Grant{
		mustGrant(t, "grant-1", "player-1", "sword", 1),
		mustGrant(t, "grant-2", "player-1", "sword", 2),
	} {
		if err := inv.Apply(grant); err != nil {
			t.Fatalf("Apply: %v", err)
		}
	}

	if got := inv.Quantity("sword"); got != 3 {
		t.Fatalf("quantity = %d, want 3", got)
	}
}

func TestApplyRejectsGrantForAnotherPlayer(t *testing.T) {
	inv := inventory.NewInventory("player-1")

	err := inv.Apply(mustGrant(t, "grant-1", "player-2", "sword", 1))

	if !errors.Is(err, inventory.ErrPlayerMismatch) {
		t.Fatalf("err = %v, want %v", err, inventory.ErrPlayerMismatch)
	}
	if got := inv.Quantity("sword"); got != 0 {
		t.Fatalf("quantity = %d, want 0", got)
	}
}

func TestApplyRejectsOverflow(t *testing.T) {
	inv := inventory.NewInventory("player-1")
	if err := inv.Apply(mustGrant(t, "grant-1", "player-1", "gold", math.MaxInt64)); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	err := inv.Apply(mustGrant(t, "grant-2", "player-1", "gold", 1))

	if !errors.Is(err, inventory.ErrQuantityOverflow) {
		t.Fatalf("err = %v, want %v", err, inventory.ErrQuantityOverflow)
	}
	if got := inv.Quantity("gold"); got != math.MaxInt64 {
		t.Fatalf("quantity = %d, want %d", got, int64(math.MaxInt64))
	}
}
