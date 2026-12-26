package retention_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/lisboon/lexy/internal/platform/retention"
)

func TestCleanDeletesInBatchesUntilNothingOldIsLeft(t *testing.T) {
	today, errDatabase := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), errors.New("database")
	for name, test := range map[string]struct {
		old     int64
		err     error
		batches []int64
	}{
		"nothing old":      {0, nil, []int64{0}},
		"several batches":  {2500, nil, []int64{1000, 1000, 500}},
		"database failure": {2500, errDatabase, []int64{0}},
	} {
		t.Run(name, func(t *testing.T) {
			var batches []int64
			remove := func(ctx context.Context, before time.Time, limit int32) (int64, error) {
				if _, limited := ctx.Deadline(); !limited || !before.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
					t.Errorf("limited = %v, before = %v, want what is older than 30 days", limited, before)
				}
				deleted := min(test.old, int64(limit))
				if test.err != nil {
					deleted = 0
				}
				test.old -= deleted
				batches = append(batches, deleted)
				return deleted, test.err
			}

			err := retention.Clean(remove, 1000, func() time.Time { return today })(t.Context())

			if !errors.Is(err, test.err) || !slices.Equal(batches, test.batches) {
				t.Fatalf("batches = %v, err = %v, want %v and %v", batches, err, test.batches, test.err)
			}
		})
	}
}
