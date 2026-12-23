package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/lisboon/lexy/internal/inventory"
)

type Repository interface {
	Get(ctx context.Context, playerID inventory.PlayerID) (*inventory.Inventory, error)
	Save(ctx context.Context, inv *inventory.Inventory, grant inventory.Grant) error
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

	inv, err := h.repository.Get(ctx, grant.PlayerID())
	if err != nil {
		return fmt.Errorf("load inventory: %w", err)
	}

	if err := inv.Apply(grant); err != nil {
		return err
	}

	err = h.repository.Save(ctx, inv, grant)
	if err != nil && !errors.Is(err, inventory.ErrGrantAlreadyApplied) {
		return fmt.Errorf("save inventory: %w", err)
	}
	return nil
}
