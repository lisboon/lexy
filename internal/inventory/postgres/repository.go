package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lisboon/lexy/internal/inventory"
	"github.com/lisboon/lexy/internal/inventory/postgres/db"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) ApplyGrant(ctx context.Context, grant inventory.Grant, apply func(*inventory.Inventory) error) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		queries := db.New(tx)

		if err := lockInventory(ctx, queries, grant.PlayerID()); err != nil {
			return err
		}
		if err := insertGrant(ctx, queries, grant); err != nil {
			return err
		}

		inv, err := loadInventory(ctx, queries, grant.PlayerID())
		if err != nil {
			return err
		}
		if err := apply(inv); err != nil {
			return err
		}

		return queries.SaveStack(ctx, db.SaveStackParams{
			PlayerID: string(grant.PlayerID()),
			ItemID:   string(grant.ItemID()),
			Quantity: inv.Quantity(grant.ItemID()),
		})
	})
}

func lockInventory(ctx context.Context, queries *db.Queries, playerID inventory.PlayerID) error {
	if err := queries.EnsureInventory(ctx, string(playerID)); err != nil {
		return err
	}
	return queries.LockInventory(ctx, string(playerID))
}

func insertGrant(ctx context.Context, queries *db.Queries, grant inventory.Grant) error {
	params := db.InsertGrantParams{
		ID:       string(grant.ID()),
		PlayerID: string(grant.PlayerID()),
		ItemID:   string(grant.ItemID()),
		Quantity: grant.Quantity(),
	}
	inserted, err := queries.InsertGrant(ctx, params)
	if err != nil {
		return err
	}
	if inserted > 0 {
		return nil
	}

	recorded, err := queries.GetGrant(ctx, params.ID)
	if err != nil {
		return err
	}
	if db.InsertGrantParams(recorded) != params {
		return inventory.ErrGrantConflict
	}
	return inventory.ErrGrantAlreadyApplied
}

func loadInventory(ctx context.Context, queries *db.Queries, playerID inventory.PlayerID) (*inventory.Inventory, error) {
	rows, err := queries.ListStacks(ctx, string(playerID))
	if err != nil {
		return nil, err
	}
	stacks := make(map[inventory.ItemID]int64, len(rows))
	for _, row := range rows {
		stacks[inventory.ItemID(row.ItemID)] = row.Quantity
	}
	return inventory.RestoreInventory(playerID, stacks), nil
}
