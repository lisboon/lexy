package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/lisboon/lexy/internal/inventory"
)

const maxPageSize = 1000

var (
	ErrInvalidPageSize  = errors.New("inventory: page size must not be negative")
	ErrInvalidPageToken = errors.New("inventory: page token must come from the previous page")
)

type StackReader interface {
	ListStacks(ctx context.Context, playerID inventory.PlayerID, after inventory.ItemID, limit int32) ([]inventory.Stack, error)
}

type InventoryRequest struct {
	PlayerID  string
	PageSize  int32
	PageToken string
}

type InventoryPage struct {
	Stacks        []inventory.Stack
	NextPageToken string
}

type GetInventoryHandler struct {
	reader StackReader
}

func NewGetInventoryHandler(reader StackReader) *GetInventoryHandler {
	return &GetInventoryHandler{reader: reader}
}

func (h *GetInventoryHandler) Handle(ctx context.Context, request InventoryRequest) (InventoryPage, error) {
	playerID, err := inventory.NewPlayerID(request.PlayerID)
	if err != nil {
		return InventoryPage{}, err
	}
	after, err := parsePageToken(request.PageToken)
	if err != nil {
		return InventoryPage{}, err
	}
	size, err := pageSizeOf(request.PageSize)
	if err != nil {
		return InventoryPage{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, databaseTimeout)
	defer cancel()
	stacks, err := h.reader.ListStacks(ctx, playerID, after, size+1)
	if err != nil {
		return InventoryPage{}, fmt.Errorf("list stacks: %w", err)
	}
	if len(stacks) <= int(size) {
		return InventoryPage{Stacks: stacks}, nil
	}
	return InventoryPage{Stacks: stacks[:size], NextPageToken: string(stacks[size-1].ItemID)}, nil
}

func parsePageToken(token string) (inventory.ItemID, error) {
	if token == "" {
		return "", nil
	}
	after, err := inventory.NewItemID(token)
	if err != nil {
		return "", ErrInvalidPageToken
	}
	return after, nil
}

func pageSizeOf(requested int32) (int32, error) {
	if requested < 0 {
		return 0, ErrInvalidPageSize
	}
	if requested == 0 {
		return maxPageSize, nil
	}
	return min(requested, maxPageSize), nil
}
