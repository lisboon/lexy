package retention

import (
	"context"
	"time"
)

const (
	keepFor      = 30 * 24 * time.Hour
	batchSize    = 1000
	batchTimeout = 5 * time.Second
)

type Delete func(ctx context.Context, before time.Time, limit int32) (deleted int64, err error)

func Clean(remove Delete, now func() time.Time) func(context.Context) error {
	return func(ctx context.Context) error {
		before := now().Add(-keepFor)
		for {
			deleted, err := deleteBatch(ctx, remove, before)
			if err != nil || deleted < batchSize {
				return err
			}
		}
	}
}

func deleteBatch(ctx context.Context, remove Delete, before time.Time) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, batchTimeout)
	defer cancel()
	return remove(ctx, before, batchSize)
}
