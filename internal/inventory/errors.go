package inventory

import "errors"

var (
	ErrEmptyID             = errors.New("inventory: id must not be empty")
	ErrInvalidQuantity     = errors.New("inventory: quantity must be positive")
	ErrPlayerMismatch      = errors.New("inventory: grant belongs to another player")
	ErrQuantityOverflow    = errors.New("inventory: quantity overflow")
	ErrGrantAlreadyApplied = errors.New("inventory: grant already applied")
	ErrGrantConflict       = errors.New("inventory: grant id already used with different content")
)
