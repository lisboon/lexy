package inventory

import "math"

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

func (i *Inventory) Apply(grant Grant) error {
	if grant.playerID != i.playerID {
		return ErrPlayerMismatch
	}
	current := i.stacks[grant.itemID]
	if current > math.MaxInt64-grant.quantity {
		return ErrQuantityOverflow
	}
	i.stacks[grant.itemID] = current + grant.quantity
	return nil
}
