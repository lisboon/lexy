package inventory

import "errors"

var (
	ErrInvalidID           = errors.New("inventory: id must have 1 to 128 visible ASCII characters")
	ErrInvalidItems        = errors.New("inventory: grant must have 1 to 100 distinct items")
	ErrInvalidQuantity     = errors.New("inventory: quantity must be positive")
	ErrInvalidReason       = errors.New("inventory: reason must have 1 to 128 visible ASCII characters")
	ErrInvalidMetadata     = errors.New("inventory: metadata must have at most 16 entries with short text values")
	ErrPlayerMismatch      = errors.New("inventory: grant belongs to another player")
	ErrQuantityOverflow    = errors.New("inventory: quantity overflow")
	ErrGrantAlreadyApplied = errors.New("inventory: grant already applied")
	ErrGrantConflict       = errors.New("inventory: grant id already used with different content")
)
