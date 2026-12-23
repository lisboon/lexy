package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/lisboon/lexy/internal/inventory"
)

type Repository interface {
	ApplyGrant(ctx context.Context, grant inventory.Grant, apply func(*inventory.Inventory) error) error
}

type GrantItem struct {
	GrantID  string
	PlayerID string
	ItemID   string
	Quantity int64
}

type GrantItemHandler struct {
	repository Repository
}

func NewGrantItemHandler(repository Repository) *GrantItemHandler {
	return &GrantItemHandler{repository: repository}
}

func (h *GrantItemHandler) Handle(ctx context.Context, cmd GrantItem) error {
	grant, err := inventory.NewGrant(
		inventory.GrantID(cmd.GrantID),
		inventory.PlayerID(cmd.PlayerID),
		inventory.ItemID(cmd.ItemID),
		cmd.Quantity,
	)
	if err != nil {
		return err
	}

	err = h.repository.ApplyGrant(ctx, grant, func(inv *inventory.Inventory) error {
		return inv.Apply(grant)
	})
	if err != nil && !errors.Is(err, inventory.ErrGrantAlreadyApplied) {
		return fmt.Errorf("apply grant: %w", err)
	}
	return nil
}
