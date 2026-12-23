package inventory

type Ledger struct {
	inventories map[PlayerID]*Inventory
	recorded    map[GrantID]Grant
	accepted    []Grant
}

func NewLedger(inventories map[PlayerID]*Inventory, recorded map[GrantID]Grant) *Ledger {
	return &Ledger{inventories: inventories, recorded: recorded}
}

func (l *Ledger) Apply(grant Grant) error {
	if recorded, ok := l.recorded[grant.id]; ok {
		if recorded.Equal(grant) {
			return ErrGrantAlreadyApplied
		}
		return ErrGrantConflict
	}

	inv, ok := l.inventories[grant.playerID]
	if !ok {
		inv = NewInventory(grant.playerID)
		l.inventories[grant.playerID] = inv
	}
	if err := inv.Apply(grant); err != nil {
		return err
	}

	l.recorded[grant.id] = grant
	l.accepted = append(l.accepted, grant)
	return nil
}

func (l *Ledger) Accepted() []Grant {
	return l.accepted
}

func (l *Ledger) Quantity(playerID PlayerID, itemID ItemID) int64 {
	inv, ok := l.inventories[playerID]
	if !ok {
		return 0
	}
	return inv.Quantity(itemID)
}
