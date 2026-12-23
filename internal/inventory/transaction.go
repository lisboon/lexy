package inventory

import (
	"maps"
	"strings"
	"unicode/utf8"
)

const (
	maxChanges             = 100
	maxMetadataEntries     = 16
	maxMetadataValueLength = 256
)

type Change struct {
	PlayerID PlayerID
	ItemID   ItemID
	Quantity int64
}

type Transaction struct {
	id         TransactionID
	playerID   PlayerID
	quantities map[ItemID]int64
	reason     string
	metadata   map[string]string
}

func NewTransaction(id TransactionID, changes []Change, reason string, metadata map[string]string) (Transaction, error) {
	if !isToken(string(id)) {
		return Transaction{}, ErrInvalidTransactionID
	}
	if len(changes) == 0 || len(changes) > maxChanges {
		return Transaction{}, ErrInvalidChanges
	}
	playerID := changes[0].PlayerID
	quantities, err := quantitiesOf(playerID, changes)
	if err != nil {
		return Transaction{}, err
	}
	if !isToken(reason) {
		return Transaction{}, ErrInvalidReason
	}
	if !isValidMetadata(metadata) {
		return Transaction{}, ErrInvalidMetadata
	}
	return RestoreTransaction(id, playerID, quantities, reason, metadata), nil
}

func RestoreTransaction(id TransactionID, playerID PlayerID, quantities map[ItemID]int64, reason string, metadata map[string]string) Transaction {
	return Transaction{
		id:         id,
		playerID:   playerID,
		quantities: quantities,
		reason:     reason,
		metadata:   maps.Collect(maps.All(metadata)),
	}
}

func (t Transaction) ID() TransactionID {
	return t.id
}

func (t Transaction) PlayerID() PlayerID {
	return t.playerID
}

func (t Transaction) Quantities() map[ItemID]int64 {
	return maps.Clone(t.quantities)
}

func (t Transaction) Reason() string {
	return t.reason
}

func (t Transaction) Metadata() map[string]string {
	return maps.Clone(t.metadata)
}

func (t Transaction) Equal(other Transaction) bool {
	return t.id == other.id &&
		t.playerID == other.playerID &&
		t.reason == other.reason &&
		maps.Equal(t.quantities, other.quantities) &&
		maps.Equal(t.metadata, other.metadata)
}

func quantitiesOf(playerID PlayerID, changes []Change) (map[ItemID]int64, error) {
	quantities := make(map[ItemID]int64, len(changes))
	for _, change := range changes {
		if !isToken(string(change.PlayerID)) {
			return nil, ErrInvalidPlayerID
		}
		if !isToken(string(change.ItemID)) {
			return nil, ErrInvalidItemID
		}
		if change.PlayerID != playerID {
			return nil, ErrManyPlayers
		}
		if change.Quantity == 0 {
			return nil, ErrInvalidQuantity
		}
		if _, repeated := quantities[change.ItemID]; repeated {
			return nil, ErrInvalidChanges
		}
		quantities[change.ItemID] = change.Quantity
	}
	return quantities, nil
}

func isValidMetadata(metadata map[string]string) bool {
	if len(metadata) > maxMetadataEntries {
		return false
	}
	for key, value := range metadata {
		if !isToken(key) || len(value) > maxMetadataValueLength || !utf8.ValidString(value) || strings.Contains(value, "\x00") {
			return false
		}
	}
	return true
}
