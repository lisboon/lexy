package inventory

type Ledger struct {
	inventories map[PlayerID]*Inventory
	recorded    map[TransactionID]Transaction
	accepted    []Transaction
}

func NewLedger(inventories map[PlayerID]*Inventory, recorded map[TransactionID]Transaction) *Ledger {
	return &Ledger{inventories: inventories, recorded: recorded}
}

func (l *Ledger) Apply(transaction Transaction) error {
	if recorded, ok := l.recorded[transaction.id]; ok {
		if recorded.Equal(transaction) {
			return ErrTransactionAlreadyApplied
		}
		return ErrTransactionConflict
	}

	inv, ok := l.inventories[transaction.playerID]
	if !ok {
		inv = NewInventory(transaction.playerID)
		l.inventories[transaction.playerID] = inv
	}
	if err := inv.Apply(transaction); err != nil {
		return err
	}

	l.recorded[transaction.id] = transaction
	l.accepted = append(l.accepted, transaction)
	return nil
}

func (l *Ledger) Accepted() []Transaction {
	return l.accepted
}

func (l *Ledger) Quantity(playerID PlayerID, itemID ItemID) int64 {
	inv, ok := l.inventories[playerID]
	if !ok {
		return 0
	}
	return inv.Quantity(itemID)
}
