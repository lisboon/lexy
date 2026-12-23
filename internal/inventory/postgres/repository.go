package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lisboon/lexy/internal/inventory"
	"github.com/lisboon/lexy/internal/inventory/postgres/db"
)

const grantIDConstraint = "grants_pkey"

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) UpdateLedger(ctx context.Context, grants []inventory.Grant, update func(*inventory.Ledger)) error {
	for {
		err := r.updateLedger(ctx, grants, update)
		if !isGrantIDTaken(err) {
			return err
		}
	}
}

func (r *Repository) updateLedger(ctx context.Context, grants []inventory.Grant, update func(*inventory.Ledger)) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)

		created, err := lockInventories(ctx, queries, grants)
		if err != nil {
			return err
		}
		ledger, err := loadLedger(ctx, queries, grants)
		if err != nil {
			return err
		}
		update(ledger)
		if err := saveLedger(ctx, queries, ledger); err != nil {
			return err
		}
		return deleteUnusedInventories(ctx, queries, created, ledger.Accepted())
	})
}

func lockInventories(ctx context.Context, queries *db.Queries, grants []inventory.Grant) ([]string, error) {
	playerIDs := playerIDsOf(grants)
	created, err := queries.EnsureInventories(ctx, playerIDs)
	if err != nil {
		return nil, err
	}
	return created, queries.LockInventories(ctx, playerIDs)
}

func loadLedger(ctx context.Context, queries *db.Queries, grants []inventory.Grant) (*inventory.Ledger, error) {
	var grantIDs, itemIDs []string
	for _, grant := range grants {
		grantIDs = append(grantIDs, string(grant.ID()))
		for _, item := range grant.Items() {
			itemIDs = append(itemIDs, string(item.ID))
		}
	}

	recorded, err := loadGrants(ctx, queries, grantIDs)
	if err != nil {
		return nil, err
	}
	inventories, err := loadInventories(ctx, queries, playerIDsOf(grants), sortedUnique(itemIDs))
	if err != nil {
		return nil, err
	}
	return inventory.NewLedger(inventories, recorded), nil
}

func loadGrants(ctx context.Context, queries *db.Queries, ids []string) (map[inventory.GrantID]inventory.Grant, error) {
	rows, err := queries.ListGrants(ctx, ids)
	if err != nil {
		return nil, err
	}

	items := make(map[string][]inventory.Item)
	for _, row := range rows {
		items[row.ID] = append(items[row.ID], inventory.Item{ID: inventory.ItemID(row.ItemID), Quantity: row.Quantity})
	}

	grants := make(map[inventory.GrantID]inventory.Grant, len(items))
	for _, row := range rows {
		id := inventory.GrantID(row.ID)
		if _, ok := grants[id]; ok {
			continue
		}
		var metadata map[string]string
		if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
			return nil, err
		}
		grants[id] = inventory.RestoreGrant(id, inventory.PlayerID(row.PlayerID), items[row.ID], row.Reason, metadata)
	}
	return grants, nil
}

func loadInventories(ctx context.Context, queries *db.Queries, playerIDs, itemIDs []string) (map[inventory.PlayerID]*inventory.Inventory, error) {
	rows, err := queries.ListStacks(ctx, db.ListStacksParams{PlayerIds: playerIDs, ItemIds: itemIDs})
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
	accepted := slices.SortedFunc(slices.Values(ledger.Accepted()), func(a, b inventory.Grant) int {
		return strings.Compare(string(a.ID()), string(b.ID()))
	})
	if len(accepted) == 0 {
		return nil
	}

	type stackKey struct {
		playerID inventory.PlayerID
		itemID   inventory.ItemID
	}
	var grants db.InsertGrantsParams
	var grantItems db.InsertGrantItemsParams
	var stacks db.SaveStacksParams
	saved := make(map[stackKey]bool)

	for _, grant := range accepted {
		metadata, err := json.Marshal(grant.Metadata())
		if err != nil {
			return err
		}
		grants.Ids = append(grants.Ids, string(grant.ID()))
		grants.PlayerIds = append(grants.PlayerIds, string(grant.PlayerID()))
		grants.Reasons = append(grants.Reasons, grant.Reason())
		grants.Metadata = append(grants.Metadata, metadata)

		for _, item := range grant.Items() {
			grantItems.GrantIds = append(grantItems.GrantIds, string(grant.ID()))
			grantItems.ItemIds = append(grantItems.ItemIds, string(item.ID))
			grantItems.Quantities = append(grantItems.Quantities, item.Quantity)

			key := stackKey{playerID: grant.PlayerID(), itemID: item.ID}
			if saved[key] {
				continue
			}
			saved[key] = true
			stacks.PlayerIds = append(stacks.PlayerIds, string(key.playerID))
			stacks.ItemIds = append(stacks.ItemIds, string(key.itemID))
			stacks.Quantities = append(stacks.Quantities, ledger.Quantity(key.playerID, key.itemID))
		}
	}

	if err := queries.InsertGrants(ctx, grants); err != nil {
		return err
	}
	if err := queries.InsertGrantItems(ctx, grantItems); err != nil {
		return err
	}
	return queries.SaveStacks(ctx, stacks)
}

func deleteUnusedInventories(ctx context.Context, queries *db.Queries, created []string, accepted []inventory.Grant) error {
	used := playerIDsOf(accepted)
	unused := slices.DeleteFunc(created, func(playerID string) bool {
		return slices.Contains(used, playerID)
	})
	if len(unused) == 0 {
		return nil
	}
	return queries.DeleteInventories(ctx, unused)
}

func playerIDsOf(grants []inventory.Grant) []string {
	playerIDs := make([]string, len(grants))
	for i, grant := range grants {
		playerIDs[i] = string(grant.PlayerID())
	}
	return sortedUnique(playerIDs)
}

func sortedUnique(values []string) []string {
	slices.Sort(values)
	return slices.Compact(values)
}

func isGrantIDTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.ConstraintName == grantIDConstraint
}
