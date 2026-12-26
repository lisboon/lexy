package background

import (
	"context"
	"log/slog"
	"time"
)

const (
	failureDelay = time.Second
	slowTask     = 3 * time.Second
)

func Repeat(ctx context.Context, logger *slog.Logger, name string, interval time.Duration, task func(context.Context) error) {
	for {
		delay, started := interval, time.Now()
		if err := task(ctx); err != nil && ctx.Err() == nil {
			logger.Error(name+" failed", "error", err)
			delay = max(delay, failureDelay)
		}
		if took := time.Since(started); took > slowTask {
			logger.Warn(name+" was slow", "duration_ms", took.Milliseconds())
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
