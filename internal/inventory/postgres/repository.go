package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lisboon/lexy/internal/inventory"
	"github.com/lisboon/lexy/internal/inventory/postgres/db"
)

const transactionIDConstraint = "transactions_pkey"

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) UpdateLedger(ctx context.Context, transactions []inventory.Transaction, update func(*inventory.Ledger)) error {
	for {
		err := r.updateLedger(ctx, transactions, update)
		if !isTransactionIDTaken(err) {
			return err
		}
	}
}

func (r *Repository) ListStacks(ctx context.Context, playerID inventory.PlayerID, after inventory.ItemID, limit int32) ([]inventory.Stack, error) {
	rows, err := db.New(r.pool).ListPlayerStacks(ctx, db.ListPlayerStacksParams{
		PlayerID:  string(playerID),
		After:     string(after),
		MaxStacks: limit,
	})
	if err != nil {
		return nil, err
	}

	stacks := make([]inventory.Stack, len(rows))
	for i, row := range rows {
		stacks[i] = inventory.Stack{ItemID: inventory.ItemID(row.ItemID), Quantity: row.Quantity}
	}
	return stacks, nil
}

func (r *Repository) DeleteTransactions(ctx context.Context, before time.Time, limit int32) (int64, error) {
	return db.New(r.pool).DeleteTransactions(ctx, db.DeleteTransactionsParams{Before: before, MaxTransactions: limit})
}

func (r *Repository) updateLedger(ctx context.Context, transactions []inventory.Transaction, update func(*inventory.Ledger)) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)

		created, err := lockInventories(ctx, queries, transactions)
		if err != nil {
			return fmt.Errorf("lock inventories: %w", err)
		}
		ledger, err := loadLedger(ctx, queries, transactions)
		if err != nil {
			return fmt.Errorf("load ledger: %w", err)
		}
		update(ledger)
		if err := saveLedger(ctx, queries, ledger); err != nil {
			return fmt.Errorf("save ledger: %w", err)
		}
		if err := deleteUnusedInventories(ctx, queries, created, ledger.Accepted()); err != nil {
			return fmt.Errorf("delete unused inventories: %w", err)
		}
		return nil
	})
}

func lockInventories(ctx context.Context, queries *db.Queries, transactions []inventory.Transaction) ([]string, error) {
	playerIDs := playerIDsOf(transactions)
	created, err := queries.EnsureInventories(ctx, playerIDs)
	if err != nil {
		return nil, err
	}
	return created, queries.LockInventories(ctx, playerIDs)
}

func loadLedger(ctx context.Context, queries *db.Queries, transactions []inventory.Transaction) (*inventory.Ledger, error) {
	var ids []string
	var owned db.ListStacksParams
	for _, transaction := range transactions {
		ids = append(ids, string(transaction.ID()))
		for itemID := range transaction.Quantities() {
			owned.PlayerIds = append(owned.PlayerIds, string(transaction.PlayerID()))
			owned.ItemIds = append(owned.ItemIds, string(itemID))
		}
	}

	recorded, err := loadTransactions(ctx, queries, ids)
	if err != nil {
		return nil, err
	}
	inventories, err := loadInventories(ctx, queries, playerIDsOf(transactions), owned)
	if err != nil {
		return nil, err
	}
	return inventory.NewLedger(inventories, recorded), nil
}

func loadTransactions(ctx context.Context, queries *db.Queries, ids []string) (map[inventory.TransactionID]inventory.Transaction, error) {
	rows, err := queries.ListTransactions(ctx, ids)
	if err != nil {
		return nil, err
	}

	transactions := make(map[inventory.TransactionID]inventory.Transaction, len(rows))
	for _, row := range rows {
		var quantities map[inventory.ItemID]int64
		if err := json.Unmarshal(row.Quantities, &quantities); err != nil {
			return nil, err
		}
		var metadata map[string]string
		if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
			return nil, err
		}
		id := inventory.TransactionID(row.ID)
		transactions[id] = inventory.RestoreTransaction(id, inventory.PlayerID(row.PlayerID), quantities, row.Reason, metadata)
	}
	return transactions, nil
}

func loadInventories(ctx context.Context, queries *db.Queries, playerIDs []string, owned db.ListStacksParams) (map[inventory.PlayerID]*inventory.Inventory, error) {
	rows, err := queries.ListStacks(ctx, owned)
	if err != nil {
		return nil, err
	}

	stacks := make(map[inventory.PlayerID]map[inventory.ItemID]int64, len(playerIDs))
	for _, playerID := range playerIDs {
		stacks[inventory.PlayerID(playerID)] = make(map[inventory.ItemID]int64)
	}
	for _, row := range rows {
		stacks[inventory.PlayerID(row.PlayerID)][inventory.ItemID(row.ItemID)] = row.Quantity
	}

	inventories := make(map[inventory.PlayerID]*inventory.Inventory, len(stacks))
	for playerID, items := range stacks {
		inventories[playerID] = inventory.RestoreInventory(playerID, items)
	}
	return inventories, nil
}

func saveLedger(ctx context.Context, queries *db.Queries, ledger *inventory.Ledger) error {
	if len(ledger.Accepted()) == 0 {
		return nil
	}
	if err := insertTransactions(ctx, queries, ledger.Accepted()); err != nil {
		return err
	}
	return saveStacks(ctx, queries, ledger)
}

func insertTransactions(ctx context.Context, queries *db.Queries, transactions []inventory.Transaction) error {
	sorted := slices.SortedFunc(slices.Values(transactions), func(a, b inventory.Transaction) int {
		return strings.Compare(string(a.ID()), string(b.ID()))
	})

	var rows db.InsertTransactionsParams
	for _, transaction := range sorted {
		quantities, err := json.Marshal(transaction.Quantities())
		if err != nil {
			return err
		}
		metadata, err := json.Marshal(transaction.Metadata())
		if err != nil {
			return err
		}
		rows.Ids = append(rows.Ids, string(transaction.ID()))
		rows.PlayerIds = append(rows.PlayerIds, string(transaction.PlayerID()))
		rows.Quantities = append(rows.Quantities, quantities)
		rows.Reasons = append(rows.Reasons, transaction.Reason())
		rows.Metadata = append(rows.Metadata, metadata)
	}
	return queries.InsertTransactions(ctx, rows)
}

func saveStacks(ctx context.Context, queries *db.Queries, ledger *inventory.Ledger) error {
	type stackKey struct {
		playerID inventory.PlayerID
		itemID   inventory.ItemID
	}
	changed := make(map[stackKey]bool)
	for _, transaction := range ledger.Accepted() {
		for itemID := range transaction.Quantities() {
			changed[stackKey{playerID: transaction.PlayerID(), itemID: itemID}] = true
		}
	}

	var kept db.SaveStacksParams
	var emptied db.DeleteStacksParams
	for key := range changed {
		quantity := ledger.Quantity(key.playerID, key.itemID)
		if quantity == 0 {
			emptied.PlayerIds = append(emptied.PlayerIds, string(key.playerID))
			emptied.ItemIds = append(emptied.ItemIds, string(key.itemID))
			continue
		}
		kept.PlayerIds = append(kept.PlayerIds, string(key.playerID))
		kept.ItemIds = append(kept.ItemIds, string(key.itemID))
		kept.Quantities = append(kept.Quantities, quantity)
	}

	if len(emptied.PlayerIds) > 0 {
		if err := queries.DeleteStacks(ctx, emptied); err != nil {
			return err
		}
	}
	if len(kept.PlayerIds) == 0 {
		return nil
	}
	return queries.SaveStacks(ctx, kept)
}

func deleteUnusedInventories(ctx context.Context, queries *db.Queries, created []string, accepted []inventory.Transaction) error {
	used := playerIDsOf(accepted)
	unused := slices.DeleteFunc(created, func(playerID string) bool {
		return slices.Contains(used, playerID)
	})
	if len(unused) == 0 {
		return nil
	}
	return queries.DeleteInventories(ctx, unused)
}

func playerIDsOf(transactions []inventory.Transaction) []string {
	playerIDs := make([]string, len(transactions))
	for i, transaction := range transactions {
		playerIDs[i] = string(transaction.PlayerID())
	}
	slices.Sort(playerIDs)
	return slices.Compact(playerIDs)
}

func isTransactionIDTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.ConstraintName == transactionIDConstraint
}
