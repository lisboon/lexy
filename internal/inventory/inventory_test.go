package inventory_test

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/lisboon/lexy/internal/inventory"
)

func change(itemID inventory.ItemID, quantity int64) inventory.Change {
	return inventory.Change{PlayerID: "player-1", ItemID: itemID, Quantity: quantity}
}

func mustTransaction(t *testing.T, id inventory.TransactionID, changes ...inventory.Change) inventory.Transaction {
	t.Helper()
	transaction, err := inventory.NewTransaction(id, changes, "test", nil)
	if err != nil {
		t.Fatalf("NewTransaction: %v", err)
	}
	return transaction
}

func mustApply(t *testing.T, ledger *inventory.Ledger, transactions ...inventory.Transaction) {
	t.Helper()
	for _, transaction := range transactions {
		if err := ledger.Apply(transaction); err != nil {
			t.Fatalf("Apply: %v", err)
		}
	}
}

func newLedger() *inventory.Ledger {
	return inventory.NewLedger(make(map[inventory.PlayerID]*inventory.Inventory), make(map[inventory.TransactionID]inventory.Transaction))
}

func TestNewTransactionRejectsInvalidInput(t *testing.T) {
	type input struct {
		id       inventory.TransactionID
		changes  []inventory.Change
		reason   string
		metadata map[string]string
	}
	manyChanges := make([]inventory.Change, 101)
	for i := range manyChanges {
		manyChanges[i] = change(inventory.ItemID(fmt.Sprint(i)), 1)
	}
	manyEntries := make(map[string]string)
	for i := range 17 {
		manyEntries[fmt.Sprint(i)] = "value"
	}

	tests := []struct {
		name   string
		modify func(*input)
		want   error
	}{
		{"empty transaction id", func(in *input) { in.id = "" }, inventory.ErrInvalidTransactionID},
		{"long transaction id", func(in *input) { in.id = inventory.TransactionID(strings.Repeat("a", 129)) }, inventory.ErrInvalidTransactionID},
		{"empty player id", func(in *input) { in.changes[0].PlayerID = "" }, inventory.ErrInvalidPlayerID},
		{"null byte in player id", func(in *input) { in.changes[0].PlayerID = "a\x00b" }, inventory.ErrInvalidPlayerID},
		{"space in item id", func(in *input) { in.changes[0].ItemID = "a b" }, inventory.ErrInvalidItemID},
		{"no changes", func(in *input) { in.changes = nil }, inventory.ErrInvalidChanges},
		{"too many changes", func(in *input) { in.changes = manyChanges }, inventory.ErrInvalidChanges},
		{"repeated item", func(in *input) { in.changes = append(in.changes, change("sword", -1)) }, inventory.ErrInvalidChanges},
		{"two players", func(in *input) {
			in.changes = append(in.changes, inventory.Change{PlayerID: "player-2", ItemID: "sword", Quantity: -1})
		}, inventory.ErrManyPlayers},
		{"zero quantity", func(in *input) { in.changes[0].Quantity = 0 }, inventory.ErrInvalidQuantity},
		{"empty reason", func(in *input) { in.reason = "" }, inventory.ErrInvalidReason},
		{"too many metadata entries", func(in *input) { in.metadata = manyEntries }, inventory.ErrInvalidMetadata},
		{"invalid metadata key", func(in *input) { in.metadata = map[string]string{"": "value"} }, inventory.ErrInvalidMetadata},
		{"long metadata value", func(in *input) { in.metadata = map[string]string{"key": strings.Repeat("a", 257)} }, inventory.ErrInvalidMetadata},
		{"null byte in metadata", func(in *input) { in.metadata = map[string]string{"key": "a\x00b"} }, inventory.ErrInvalidMetadata},
		{"invalid utf-8 in metadata", func(in *input) { in.metadata = map[string]string{"key": "a\xff"} }, inventory.ErrInvalidMetadata},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := input{id: "1", changes: []inventory.Change{change("sword", 1)}, reason: "test"}
			tt.modify(&in)

			_, err := inventory.NewTransaction(in.id, in.changes, in.reason, in.metadata)

			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestInventoryRejectsTransactionOfAnotherPlayer(t *testing.T) {
	inv := inventory.NewInventory("player-2")

	err := inv.Apply(mustTransaction(t, "1", change("sword", 1)))

	if !errors.Is(err, inventory.ErrPlayerMismatch) {
		t.Fatalf("err = %v, want %v", err, inventory.ErrPlayerMismatch)
	}
}

func TestLedgerExchangesItems(t *testing.T) {
	ledger := newLedger()

	mustApply(
		t, ledger,
		mustTransaction(t, "1", change("wood", 10), change("iron", 5)),
		mustTransaction(t, "2", change("wood", -10), change("iron", -2), change("sword", 1)),
	)

	for itemID, want := range map[inventory.ItemID]int64{"wood": 0, "iron": 3, "sword": 1} {
		if got := ledger.Quantity("player-1", itemID); got != want {
			t.Errorf("%s = %d, want %d", itemID, got, want)
		}
	}
}

func TestLedgerAppliesAllChangesOrNone(t *testing.T) {
	tests := []struct {
		name   string
		change inventory.Change
		want   error
	}{
		{"more than the player has", change("wood", -11), inventory.ErrInsufficientQuantity},
		{"item the player never had", change("iron", -1), inventory.ErrInsufficientQuantity},
		{"smallest possible quantity", change("wood", math.MinInt64), inventory.ErrInsufficientQuantity},
		{"more than an item can hold", change("wood", math.MaxInt64), inventory.ErrQuantityOverflow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ledger := newLedger()
			mustApply(t, ledger, mustTransaction(t, "1", change("wood", 10)))

			err := ledger.Apply(mustTransaction(t, "2", change("arrow", 1), tt.change))

			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if arrow, wood := ledger.Quantity("player-1", "arrow"), ledger.Quantity("player-1", "wood"); arrow != 0 || wood != 10 {
				t.Fatalf("arrow = %d, wood = %d, want 0 and 10", arrow, wood)
			}
			if got := len(ledger.Accepted()); got != 1 {
				t.Fatalf("accepted = %d, want 1", got)
			}
		})
	}
}

func TestLedgerAcceptsRejectedTransactionLater(t *testing.T) {
	ledger := newLedger()
	spend := mustTransaction(t, "1", change("wood", -10))
	if err := ledger.Apply(spend); !errors.Is(err, inventory.ErrInsufficientQuantity) {
		t.Fatalf("err = %v, want %v", err, inventory.ErrInsufficientQuantity)
	}

	mustApply(t, ledger, mustTransaction(t, "2", change("wood", 10)), spend)

	if got := ledger.Quantity("player-1", "wood"); got != 0 {
		t.Fatalf("wood = %d, want 0", got)
	}
}

func TestLedgerRecognizesReplayInAnyChangeOrder(t *testing.T) {
	ledger := newLedger()
	mustApply(t, ledger, mustTransaction(t, "1", change("sword", 1), change("gold", 1)))

	err := ledger.Apply(mustTransaction(t, "1", change("gold", 1), change("sword", 1)))

	if !errors.Is(err, inventory.ErrTransactionAlreadyApplied) {
		t.Fatalf("err = %v, want %v", err, inventory.ErrTransactionAlreadyApplied)
	}
	if got := ledger.Quantity("player-1", "gold"); got != 1 {
		t.Fatalf("gold = %d, want 1", got)
	}
}

func TestLedgerRejectsReusedTransactionID(t *testing.T) {
	tests := []struct {
		name     string
		change   inventory.Change
		reason   string
		metadata map[string]string
	}{
		{"another player", inventory.Change{PlayerID: "player-2", ItemID: "sword", Quantity: 1}, "test", nil},
		{"another quantity", change("sword", -1), "test", nil},
		{"another reason", change("sword", 1), "other", nil},
		{"another metadata", change("sword", 1), "test", map[string]string{"key": "value"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ledger := newLedger()
			mustApply(t, ledger, mustTransaction(t, "1", change("sword", 1)))
			reused, err := inventory.NewTransaction("1", []inventory.Change{tt.change}, tt.reason, tt.metadata)
			if err != nil {
				t.Fatalf("NewTransaction: %v", err)
			}

			if err := ledger.Apply(reused); !errors.Is(err, inventory.ErrTransactionConflict) {
				t.Fatalf("err = %v, want %v", err, inventory.ErrTransactionConflict)
			}
		})
	}
}
