package rpc

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"connectrpc.com/connect"

	inventoryv1 "github.com/lisboon/lexy/gen/lexy/inventory/v1"
	"github.com/lisboon/lexy/gen/lexy/inventory/v1/inventoryv1connect"
	"github.com/lisboon/lexy/internal/inventory"
	"github.com/lisboon/lexy/internal/inventory/application"
)

const maxRequestBytes = 4 << 20

var errNotConfirmed = errors.New("the batch was not confirmed, send it again")

type server struct {
	grantItems *application.GrantItemsHandler
	logger     *slog.Logger
}

func NewHandler(grantItems *application.GrantItemsHandler, logger *slog.Logger) (string, http.Handler) {
	return inventoryv1connect.NewInventoryServiceHandler(
		&server{grantItems: grantItems, logger: logger},
		connect.WithReadMaxBytes(maxRequestBytes),
	)
}

func (s *server) GrantItems(ctx context.Context, request *inventoryv1.GrantItemsRequest) (*inventoryv1.GrantItemsResponse, error) {
	results, err := s.grantItems.Handle(ctx, toGrantRequests(request.GetGrants()))
	if errors.Is(err, application.ErrInvalidBatchSize) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	if err != nil {
		s.logger.ErrorContext(ctx, "grant items failed", "grants", len(request.GetGrants()), "error", err)
		return nil, connect.NewError(connect.CodeUnavailable, errNotConfirmed)
	}
	return &inventoryv1.GrantItemsResponse{Results: toGrantResults(results)}, nil
}

func toGrantRequests(grants []*inventoryv1.Grant) []application.GrantRequest {
	requests := make([]application.GrantRequest, len(grants))
	for i, grant := range grants {
		requests[i] = application.GrantRequest{
			GrantID:  grant.GetGrantId(),
			PlayerID: grant.GetPlayerId(),
			Items:    toItems(grant.GetItems()),
			Reason:   grant.GetReason(),
			Metadata: grant.GetMetadata(),
		}
	}
	return requests
}

func toItems(quantities []*inventoryv1.ItemQuantity) []inventory.Item {
	items := make([]inventory.Item, len(quantities))
	for i, quantity := range quantities {
		items[i] = inventory.Item{ID: inventory.ItemID(quantity.GetItemId()), Quantity: quantity.GetQuantity()}
	}
	return items
}

func toGrantResults(results []application.GrantResult) []*inventoryv1.GrantResult {
	messages := make([]*inventoryv1.GrantResult, len(results))
	for i, result := range results {
		messages[i] = &inventoryv1.GrantResult{GrantId: result.GrantID, Status: toGrantStatus(result.Err)}
		if result.Err != nil {
			messages[i].Message = result.Err.Error()
		}
	}
	return messages
}

func toGrantStatus(err error) inventoryv1.GrantStatus {
	switch {
	case err == nil:
		return inventoryv1.GrantStatus_GRANT_STATUS_APPLIED
	case errors.Is(err, inventory.ErrGrantAlreadyApplied):
		return inventoryv1.GrantStatus_GRANT_STATUS_ALREADY_APPLIED
	case errors.Is(err, inventory.ErrGrantConflict):
		return inventoryv1.GrantStatus_GRANT_STATUS_CONFLICT
	case errors.Is(err, inventory.ErrQuantityOverflow):
		return inventoryv1.GrantStatus_GRANT_STATUS_QUANTITY_OVERFLOW
	default:
		return inventoryv1.GrantStatus_GRANT_STATUS_INVALID
	}
}
