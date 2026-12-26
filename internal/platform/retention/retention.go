package retention

import (
	"context"
	"time"
)

const (
	keepFor      = 30 * 24 * time.Hour
	batchTimeout = 5 * time.Second
)

type Delete func(ctx context.Context, before time.Time, limit int32) (deleted int64, err error)

func Clean(remove Delete, batchSize int32, now func() time.Time) func(context.Context) error {
	return func(ctx context.Context) error {
		before := now().Add(-keepFor)
		for {
			deleted, err := deleteBatch(ctx, remove, before, batchSize)
			if err != nil || deleted < int64(batchSize) {
				return err
			}
		}
	}
}

func deleteBatch(ctx context.Context, remove Delete, before time.Time, batchSize int32) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, batchTimeout)
	defer cancel()
	return remove(ctx, before, batchSize)
}
