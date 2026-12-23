package inventory

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	maxItems               = 100
	maxMetadataEntries     = 16
	maxMetadataValueLength = 256
)

type Item struct {
	ID       ItemID
	Quantity int64
}

type Grant struct {
	id       GrantID
	playerID PlayerID
	items    []Item
	reason   string
	metadata map[string]string
}

func NewGrant(id GrantID, playerID PlayerID, items []Item, reason string, metadata map[string]string) (Grant, error) {
	if !isToken(string(id)) || !isToken(string(playerID)) {
		return Grant{}, ErrInvalidID
	}
	if err := validateItems(items); err != nil {
		return Grant{}, err
	}
	if !isToken(reason) {
		return Grant{}, ErrInvalidReason
	}
	if !isValidMetadata(metadata) {
		return Grant{}, ErrInvalidMetadata
	}
	return RestoreGrant(id, playerID, items, reason, metadata), nil
}

func RestoreGrant(id GrantID, playerID PlayerID, items []Item, reason string, metadata map[string]string) Grant {
	sorted := slices.SortedFunc(slices.Values(items), func(a, b Item) int {
		return cmp.Compare(a.ID, b.ID)
	})
	return Grant{id: id, playerID: playerID, items: sorted, reason: reason, metadata: maps.Collect(maps.All(metadata))}
}

func (g Grant) ID() GrantID {
	return g.id
}

func (g Grant) PlayerID() PlayerID {
	return g.playerID
}

func (g Grant) Items() []Item {
	return slices.Clone(g.items)
}

func (g Grant) Reason() string {
	return g.reason
}

func (g Grant) Metadata() map[string]string {
	return maps.Clone(g.metadata)
}

func (g Grant) Equal(other Grant) bool {
	return g.id == other.id &&
		g.playerID == other.playerID &&
		g.reason == other.reason &&
		slices.Equal(g.items, other.items) &&
		maps.Equal(g.metadata, other.metadata)
}

func validateItems(items []Item) error {
	if len(items) == 0 || len(items) > maxItems {
		return ErrInvalidItems
	}
	seen := make(map[ItemID]bool, len(items))
	for _, item := range items {
		if !isToken(string(item.ID)) {
			return ErrInvalidID
		}
		if item.Quantity <= 0 {
			return ErrInvalidQuantity
		}
		if seen[item.ID] {
			return ErrInvalidItems
		}
		seen[item.ID] = true
	}
	return nil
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
