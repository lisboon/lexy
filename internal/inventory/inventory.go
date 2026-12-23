package inventory

import (
	"maps"
	"math"
	"slices"
)

type Stack struct {
	ItemID   ItemID
	Quantity int64
}

type Inventory struct {
	playerID PlayerID
	stacks   map[ItemID]int64
}

func NewInventory(playerID PlayerID) *Inventory {
	return &Inventory{playerID: playerID, stacks: make(map[ItemID]int64)}
}

func RestoreInventory(playerID PlayerID, stacks map[ItemID]int64) *Inventory {
	return &Inventory{playerID: playerID, stacks: stacks}
}

func (i *Inventory) Quantity(itemID ItemID) int64 {
	return i.stacks[itemID]
}

func (i *Inventory) Apply(transaction Transaction) error {
	if transaction.playerID != i.playerID {
		return ErrPlayerMismatch
	}
	for _, itemID := range slices.Sorted(maps.Keys(transaction.quantities)) {
		owned, quantity := i.stacks[itemID], transaction.quantities[itemID]
		if quantity < -owned {
			return ErrInsufficientQuantity
		}
		if quantity > math.MaxInt64-owned {
			return ErrQuantityOverflow
		}
	}
	for itemID, quantity := range transaction.quantities {
		i.stacks[itemID] += quantity
	}
	return nil
}
