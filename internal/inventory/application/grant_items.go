package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/lisboon/lexy/internal/inventory"
)

const (
	maxGrants     = 100
	updateTimeout = 5 * time.Second
)

var ErrInvalidBatchSize = errors.New("inventory: batch must have 1 to 100 grants")

type Repository interface {
	UpdateLedger(ctx context.Context, grants []inventory.Grant, update func(*inventory.Ledger)) error
}

type GrantRequest struct {
	GrantID  string
	PlayerID string
	Items    []inventory.Item
	Reason   string
	Metadata map[string]string
}

type GrantResult struct {
	GrantID string
	Err     error
}

type GrantItemsHandler struct {
	repository Repository
}

func NewGrantItemsHandler(repository Repository) *GrantItemsHandler {
	return &GrantItemsHandler{repository: repository}
}

func (h *GrantItemsHandler) Handle(ctx context.Context, requests []GrantRequest) ([]GrantResult, error) {
	if len(requests) == 0 || len(requests) > maxGrants {
		return nil, ErrInvalidBatchSize
	}

	results := make([]GrantResult, len(requests))
	grants := make([]inventory.Grant, 0, len(requests))
	positions := make([]int, 0, len(requests))
	for i, request := range requests {
		grant, err := inventory.NewGrant(
			inventory.GrantID(request.GrantID),
			inventory.PlayerID(request.PlayerID),
			request.Items,
			request.Reason,
			request.Metadata,
		)
		results[i] = GrantResult{GrantID: request.GrantID, Err: err}
		if err == nil {
			grants = append(grants, grant)
			positions = append(positions, i)
		}
	}
	if len(grants) == 0 {
		return results, nil
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), updateTimeout)
	defer cancel()
	err := h.repository.UpdateLedger(ctx, grants, func(ledger *inventory.Ledger) {
		for i, grant := range grants {
			results[positions[i]].Err = ledger.Apply(grant)
		}
	})
	if err != nil {
		return nil, fmt.Errorf("update ledger: %w", err)
	}
	return results, nil
}
