package rpc

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	inventoryv1 "github.com/lisboon/lexy/gen/lexy/inventory/v1"
	"github.com/lisboon/lexy/gen/lexy/inventory/v1/inventoryv1connect"
	"github.com/lisboon/lexy/internal/inventory"
	"github.com/lisboon/lexy/internal/inventory/application"
)

type server struct {
	applyTransactions *application.ApplyTransactionsHandler
	getInventory      *application.GetInventoryHandler
	logger            *slog.Logger
}

func NewHandler(applyTransactions *application.ApplyTransactionsHandler, getInventory *application.GetInventoryHandler, logger *slog.Logger) http.Handler {
	services := connect.NewServer()
	inventoryv1connect.RegisterInventoryServiceHandler(services, &server{applyTransactions: applyTransactions, getInventory: getInventory, logger: logger})

	mux := http.NewServeMux()
	connecthttp.Mount(mux, services)
	return mux
}

func (s *server) ApplyTransactions(ctx context.Context, request *inventoryv1.ApplyTransactionsRequest) (*inventoryv1.ApplyTransactionsResponse, error) {
	started := time.Now()
	results, err := s.applyTransactions.Handle(ctx, toTransactionRequests(request.GetTransactions()))
	if errors.Is(err, application.ErrInvalidBatchSize) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	if err != nil {
		s.logger.ErrorContext(ctx, "apply transactions failed",
			"transactions", len(request.GetTransactions()),
			"first_transaction_id", request.GetTransactions()[0].GetTransactionId(),
			"duration_ms", time.Since(started).Milliseconds(),
			"error", err)
		return nil, connect.NewError(connect.CodeUnavailable, "the batch was not confirmed, send it again")
	}
	return &inventoryv1.ApplyTransactionsResponse{Results: toTransactionResults(results)}, nil
}

func (s *server) GetInventory(ctx context.Context, request *inventoryv1.GetInventoryRequest) (*inventoryv1.GetInventoryResponse, error) {
	page, err := s.getInventory.Handle(ctx, application.InventoryRequest{
		PlayerID:  request.GetPlayerId(),
		PageSize:  request.GetPageSize(),
		PageToken: request.GetPageToken(),
	})
	if errors.Is(err, inventory.ErrInvalidPlayerID) || errors.Is(err, application.ErrInvalidPageSize) || errors.Is(err, application.ErrInvalidPageToken) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	if err != nil && errors.Is(ctx.Err(), context.Canceled) {
		return nil, connect.NewError(connect.CodeCanceled, "the caller canceled the request")
	}
	if err != nil {
		s.logger.ErrorContext(ctx, "get inventory failed", "player_id", request.GetPlayerId(), "error", err)
		return nil, connect.NewError(connect.CodeUnavailable, "the inventory could not be read, try again")
	}
	return &inventoryv1.GetInventoryResponse{Items: toItems(page.Stacks), NextPageToken: page.NextPageToken}, nil
}

func toItems(stacks []inventory.Stack) []*inventoryv1.Item {
	items := make([]*inventoryv1.Item, len(stacks))
	for i, stack := range stacks {
		items[i] = &inventoryv1.Item{ItemId: string(stack.ItemID), Quantity: stack.Quantity}
	}
	return items
}

func toTransactionRequests(transactions []*inventoryv1.Transaction) []application.TransactionRequest {
	requests := make([]application.TransactionRequest, len(transactions))
	for i, transaction := range transactions {
		requests[i] = application.TransactionRequest{
			TransactionID: transaction.GetTransactionId(),
			Changes:       toChanges(transaction.GetChanges()),
			Reason:        transaction.GetReason(),
			Metadata:      transaction.GetMetadata(),
		}
	}
	return requests
}

func toChanges(messages []*inventoryv1.Change) []inventory.Change {
	changes := make([]inventory.Change, len(messages))
	for i, message := range messages {
		changes[i] = inventory.Change{
			PlayerID: inventory.PlayerID(message.GetPlayerId()),
			ItemID:   inventory.ItemID(message.GetItemId()),
			Quantity: message.GetQuantity(),
		}
	}
	return changes
}

func toTransactionResults(results []application.TransactionResult) []*inventoryv1.TransactionResult {
	messages := make([]*inventoryv1.TransactionResult, len(results))
	for i, result := range results {
		messages[i] = &inventoryv1.TransactionResult{TransactionId: result.TransactionID, Status: toTransactionStatus(result.Err)}
		if result.Err != nil {
			messages[i].Message = result.Err.Error()
		}
	}
	return messages
}

func toTransactionStatus(err error) inventoryv1.TransactionStatus {
	switch {
	case err == nil:
		return inventoryv1.TransactionStatus_TRANSACTION_STATUS_APPLIED
	case errors.Is(err, inventory.ErrTransactionAlreadyApplied):
		return inventoryv1.TransactionStatus_TRANSACTION_STATUS_ALREADY_APPLIED
	case errors.Is(err, inventory.ErrTransactionConflict):
		return inventoryv1.TransactionStatus_TRANSACTION_STATUS_CONFLICT
	case errors.Is(err, inventory.ErrInsufficientQuantity):
		return inventoryv1.TransactionStatus_TRANSACTION_STATUS_INSUFFICIENT_QUANTITY
	case errors.Is(err, inventory.ErrQuantityOverflow):
		return inventoryv1.TransactionStatus_TRANSACTION_STATUS_QUANTITY_OVERFLOW
	default:
		return inventoryv1.TransactionStatus_TRANSACTION_STATUS_INVALID
	}
}
