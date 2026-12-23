package inventory_test

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/lisboon/lexy/internal/inventory"
)

func mustGrant(t *testing.T, id inventory.GrantID, playerID inventory.PlayerID, items ...inventory.Item) inventory.Grant {
	t.Helper()
	grant, err := inventory.NewGrant(id, playerID, items, "test", nil)
	if err != nil {
		t.Fatalf("NewGrant: %v", err)
	}
	return grant
}

func newLedger() *inventory.Ledger {
	return inventory.NewLedger(make(map[inventory.PlayerID]*inventory.Inventory), make(map[inventory.GrantID]inventory.Grant))
}

func TestNewGrantRejectsInvalidInput(t *testing.T) {
	type input struct {
		id       inventory.GrantID
		playerID inventory.PlayerID
		items    []inventory.Item
		reason   string
		metadata map[string]string
	}
	manyItems := make([]inventory.Item, 101)
	for i := range manyItems {
		manyItems[i] = inventory.Item{ID: inventory.ItemID(fmt.Sprint(i)), Quantity: 1}
	}
	manyEntries := make(map[string]string)
	for i := range 17 {
		manyEntries[fmt.Sprint(i)] = "value"
	}

	tests := []struct {
		name   string
		change func(*input)
		want   error
	}{
		{"empty grant id", func(in *input) { in.id = "" }, inventory.ErrInvalidID},
		{"long grant id", func(in *input) { in.id = inventory.GrantID(strings.Repeat("a", 129)) }, inventory.ErrInvalidID},
		{"null byte in player id", func(in *input) { in.playerID = "a\x00b" }, inventory.ErrInvalidID},
		{"space in player id", func(in *input) { in.playerID = "a b" }, inventory.ErrInvalidID},
		{"invalid item id", func(in *input) { in.items = []inventory.Item{{ID: "", Quantity: 1}} }, inventory.ErrInvalidID},
		{"no items", func(in *input) { in.items = nil }, inventory.ErrInvalidItems},
		{"too many items", func(in *input) { in.items = manyItems }, inventory.ErrInvalidItems},
		{"repeated item", func(in *input) { in.items = append(in.items, in.items[0]) }, inventory.ErrInvalidItems},
		{"zero quantity", func(in *input) { in.items = []inventory.Item{{ID: "sword", Quantity: 0}} }, inventory.ErrInvalidQuantity},
		{"negative quantity", func(in *input) { in.items = []inventory.Item{{ID: "sword", Quantity: -1}} }, inventory.ErrInvalidQuantity},
		{"empty reason", func(in *input) { in.reason = "" }, inventory.ErrInvalidReason},
		{"too many metadata entries", func(in *input) { in.metadata = manyEntries }, inventory.ErrInvalidMetadata},
		{"invalid metadata key", func(in *input) { in.metadata = map[string]string{"": "value"} }, inventory.ErrInvalidMetadata},
		{"long metadata value", func(in *input) { in.metadata = map[string]string{"key": strings.Repeat("a", 257)} }, inventory.ErrInvalidMetadata},
		{"null byte in metadata", func(in *input) { in.metadata = map[string]string{"key": "a\x00b"} }, inventory.ErrInvalidMetadata},
		{"invalid utf-8 in metadata", func(in *input) { in.metadata = map[string]string{"key": "a\xff"} }, inventory.ErrInvalidMetadata},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := input{id: "grant-1", playerID: "player-1", items: []inventory.Item{{ID: "sword", Quantity: 1}}, reason: "test"}
			tt.change(&in)

			_, err := inventory.NewGrant(in.id, in.playerID, in.items, in.reason, in.metadata)

			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestInventoryRejectsGrantForAnotherPlayer(t *testing.T) {
	inv := inventory.NewInventory("player-1")

	err := inv.Apply(mustGrant(t, "grant-1", "player-2", inventory.Item{ID: "sword", Quantity: 1}))

	if !errors.Is(err, inventory.ErrPlayerMismatch) {
		t.Fatalf("err = %v, want %v", err, inventory.ErrPlayerMismatch)
	}
}

func TestLedgerAccumulatesGrants(t *testing.T) {
	ledger := newLedger()

	for _, grant := range []inventory.Grant{
		mustGrant(t, "grant-1", "player-1", inventory.Item{ID: "sword", Quantity: 1}, inventory.Item{ID: "gold", Quantity: 10}),
		mustGrant(t, "grant-2", "player-1", inventory.Item{ID: "gold", Quantity: 5}),
	} {
		if err := ledger.Apply(grant); err != nil {
			t.Fatalf("Apply: %v", err)
		}
	}

	if sword, gold := ledger.Quantity("player-1", "sword"), ledger.Quantity("player-1", "gold"); sword != 1 || gold != 15 {
		t.Fatalf("sword = %d, gold = %d, want 1 and 15", sword, gold)
	}
}

func TestLedgerAppliesAllItemsOrNone(t *testing.T) {
	ledger := newLedger()
	if err := ledger.Apply(mustGrant(t, "grant-1", "player-1", inventory.Item{ID: "sword", Quantity: math.MaxInt64})); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	err := ledger.Apply(mustGrant(t, "grant-2", "player-1", inventory.Item{ID: "gold", Quantity: 1}, inventory.Item{ID: "sword", Quantity: 1}))

	if !errors.Is(err, inventory.ErrQuantityOverflow) {
		t.Fatalf("err = %v, want %v", err, inventory.ErrQuantityOverflow)
	}
	if got := ledger.Quantity("player-1", "gold"); got != 0 {
		t.Fatalf("gold = %d, want 0", got)
	}
	if got := len(ledger.Accepted()); got != 1 {
		t.Fatalf("accepted = %d, want 1", got)
	}
}

func TestLedgerRecognizesReplayInAnyItemOrder(t *testing.T) {
	ledger := newLedger()
	sword, gold := inventory.Item{ID: "sword", Quantity: 1}, inventory.Item{ID: "gold", Quantity: 1}
	if err := ledger.Apply(mustGrant(t, "grant-1", "player-1", sword, gold)); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	err := ledger.Apply(mustGrant(t, "grant-1", "player-1", gold, sword))

	if !errors.Is(err, inventory.ErrGrantAlreadyApplied) {
		t.Fatalf("err = %v, want %v", err, inventory.ErrGrantAlreadyApplied)
	}
	if got := ledger.Quantity("player-1", "gold"); got != 1 {
		t.Fatalf("gold = %d, want 1", got)
	}
}

func TestLedgerRejectsReusedGrantID(t *testing.T) {
	item := inventory.Item{ID: "sword", Quantity: 1}
	tests := []struct {
		name     string
		playerID inventory.PlayerID
		item     inventory.Item
		reason   string
		metadata map[string]string
	}{
		{"another player", "player-2", item, "test", nil},
		{"another quantity", "player-1", inventory.Item{ID: "sword", Quantity: 2}, "test", nil},
		{"another reason", "player-1", item, "other", nil},
		{"another metadata", "player-1", item, "test", map[string]string{"key": "value"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ledger := newLedger()
			if err := ledger.Apply(mustGrant(t, "grant-1", "player-1", item)); err != nil {
				t.Fatalf("Apply: %v", err)
			}
			reused, err := inventory.NewGrant("grant-1", tt.playerID, []inventory.Item{tt.item}, tt.reason, tt.metadata)
			if err != nil {
				t.Fatalf("NewGrant: %v", err)
			}

			if err := ledger.Apply(reused); !errors.Is(err, inventory.ErrGrantConflict) {
				t.Fatalf("err = %v, want %v", err, inventory.ErrGrantConflict)
			}
		})
	}
}
