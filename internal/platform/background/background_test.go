package background_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/VictoriaMetrics/metrics"

	"github.com/lisboon/lexy/internal/platform/background"
)

func TestTasksAreLoggedAndCounted(t *testing.T) {
	const slow = 3 * time.Second
	for name, test := range map[string]struct {
		took     time.Duration
		err      error
		log      string
		failures string
	}{
		"usual":  {slow, nil, "", "0"},
		"slow":   {slow + time.Millisecond, nil, `msg="form matches was slow"`, "0"},
		"failed": {time.Second, errors.New("database"), `msg="form matches failed" error=database`, "1"},
	} {
		synctest.Test(t, func(t *testing.T) {
			ctx, stop := context.WithCancel(t.Context())
			time.AfterFunc(test.took+time.Millisecond, stop)
			var logs, page bytes.Buffer
			set := metrics.NewSet()

			background.NewTasks(slog.New(slog.NewTextHandler(&logs, nil)), set).Repeat(ctx, "form matches", time.Second, func(context.Context) error {
				time.Sleep(test.took)
				return test.err
			})

			if got := logs.String(); !strings.Contains(got, test.log) || (test.log == "" && got != "") {
				t.Errorf("%s: logs = %q, want %q", name, got, test.log)
			}
			set.WritePrometheus(&page)
			for _, line := range []string{
				`lexy_task_runs_total{task="form matches"} 1`,
				`lexy_task_failures_total{task="form matches"} ` + test.failures,
				fmt.Sprintf(`lexy_task_seconds_total{task="form matches"} %v`, test.took.Seconds()),
			} {
				if !strings.Contains(page.String(), line) {
					t.Errorf("%s: the page has no %s:\n%s", name, line, page.String())
				}
			}
		})
	}
}

func TestAFailedTaskWaitsASecond(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithTimeout(t.Context(), 2500*time.Millisecond)
		defer stop()
		runs := 0

		background.NewTasks(slog.New(slog.DiscardHandler), metrics.NewSet()).Repeat(ctx, "form matches", time.Millisecond, func(context.Context) error {
			runs++
			return errors.New("database")
		})

		if runs != 3 {
			t.Fatalf("%d runs in 2.5 seconds, want 3", runs)
		}
	})
}
