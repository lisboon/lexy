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
	for _, item := range grant.items {
		if i.stacks[item.ID] > math.MaxInt64-item.Quantity {
			return ErrQuantityOverflow
		}
	}
	for _, item := range grant.items {
		i.stacks[item.ID] += item.Quantity
	}
	return nil
}
