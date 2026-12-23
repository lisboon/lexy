package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/lisboon/lexy/internal/inventory"
)

const (
	maxTransactions = 100
	databaseTimeout = 5 * time.Second
)

var ErrInvalidBatchSize = errors.New("inventory: batch must have 1 to 100 transactions")

type Repository interface {
	UpdateLedger(ctx context.Context, transactions []inventory.Transaction, update func(*inventory.Ledger)) error
}

type TransactionRequest struct {
	TransactionID string
	Changes       []inventory.Change
	Reason        string
	Metadata      map[string]string
}

type TransactionResult struct {
	TransactionID string
	Err           error
}

type ApplyTransactionsHandler struct {
	repository Repository
}

func NewApplyTransactionsHandler(repository Repository) *ApplyTransactionsHandler {
	return &ApplyTransactionsHandler{repository: repository}
}

func (h *ApplyTransactionsHandler) Handle(ctx context.Context, requests []TransactionRequest) ([]TransactionResult, error) {
	if len(requests) == 0 || len(requests) > maxTransactions {
		return nil, ErrInvalidBatchSize
	}

	results := make([]TransactionResult, len(requests))
	transactions := make([]inventory.Transaction, 0, len(requests))
	positions := make([]int, 0, len(requests))
	for i, request := range requests {
		transaction, err := inventory.NewTransaction(
			inventory.TransactionID(request.TransactionID),
			request.Changes,
			request.Reason,
			request.Metadata,
		)
		results[i] = TransactionResult{TransactionID: request.TransactionID, Err: err}
		if err == nil {
			transactions = append(transactions, transaction)
			positions = append(positions, i)
		}
	}
	if len(transactions) == 0 {
		return results, nil
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), databaseTimeout)
	defer cancel()
	err := h.repository.UpdateLedger(ctx, transactions, func(ledger *inventory.Ledger) {
		for i, transaction := range transactions {
			results[positions[i]].Err = ledger.Apply(transaction)
		}
	})
	if err != nil {
		return nil, fmt.Errorf("update ledger: %w", err)
	}
	return results, nil
}
