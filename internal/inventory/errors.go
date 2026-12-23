package inventory

import "errors"

var (
	ErrInvalidID                 = errors.New("inventory: id must have 1 to 128 visible ASCII characters")
	ErrInvalidChanges            = errors.New("inventory: transaction must have 1 to 100 changes, one per item")
	ErrInvalidQuantity           = errors.New("inventory: quantity must not be zero")
	ErrInvalidReason             = errors.New("inventory: reason must have 1 to 128 visible ASCII characters")
	ErrInvalidMetadata           = errors.New("inventory: metadata must have at most 16 entries with short text values")
	ErrManyPlayers               = errors.New("inventory: transaction must change a single player")
	ErrPlayerMismatch            = errors.New("inventory: transaction belongs to another player")
	ErrInsufficientQuantity      = errors.New("inventory: player does not have enough of an item")
	ErrQuantityOverflow          = errors.New("inventory: quantity overflow")
	ErrTransactionAlreadyApplied = errors.New("inventory: transaction already applied")
	ErrTransactionConflict       = errors.New("inventory: transaction id already used with different content")
)
