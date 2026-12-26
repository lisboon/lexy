package background

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/VictoriaMetrics/metrics"
)

const (
	failureDelay = time.Second
	slowTask     = 3 * time.Second
)

type Tasks struct {
	logger *slog.Logger
	set    *metrics.Set
}

func NewTasks(logger *slog.Logger, set *metrics.Set) *Tasks {
	return &Tasks{logger: logger, set: set}
}

func (t *Tasks) Repeat(ctx context.Context, name string, interval time.Duration, task func(context.Context) error) {
	runs := t.set.NewCounter(fmt.Sprintf("lexy_task_runs_total{task=%q}", name))
	failures := t.set.NewCounter(fmt.Sprintf("lexy_task_failures_total{task=%q}", name))
	seconds := t.set.NewFloatCounter(fmt.Sprintf("lexy_task_seconds_total{task=%q}", name))
	for {
		delay, started := interval, time.Now()
		if err := task(ctx); err != nil && ctx.Err() == nil {
			t.logger.Error(name+" failed", "error", err)
			failures.Inc()
			delay = max(delay, failureDelay)
		}
		took := time.Since(started)
		runs.Inc()
		seconds.Add(took.Seconds())
		if took > slowTask {
			t.logger.Warn(name+" was slow", "duration_ms", took.Milliseconds())
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
