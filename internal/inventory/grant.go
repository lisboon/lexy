package inventory

type Grant struct {
	id       GrantID
	playerID PlayerID
	itemID   ItemID
	quantity int64
}

func NewGrant(id GrantID, playerID PlayerID, itemID ItemID, quantity int64) (Grant, error) {
	if id == "" || playerID == "" || itemID == "" {
		return Grant{}, ErrEmptyID
	}
	if quantity <= 0 {
		return Grant{}, ErrInvalidQuantity
	}
	return Grant{id: id, playerID: playerID, itemID: itemID, quantity: quantity}, nil
}

func (g Grant) ID() GrantID {
	return g.id
}

func (g Grant) PlayerID() PlayerID {
	return g.playerID
}

func (g Grant) ItemID() ItemID {
	return g.itemID
}

func (g Grant) Quantity() int64 {
	return g.quantity
}
