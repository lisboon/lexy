package background_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lisboon/lexy/internal/platform/background"
)

func TestSlowTasksAreLogged(t *testing.T) {
	for took, want := range map[time.Duration]bool{3 * time.Second: false, 3*time.Second + time.Millisecond: true} {
		synctest.Test(t, func(t *testing.T) {
			ctx, stop := context.WithCancel(t.Context())
			var logs bytes.Buffer

			background.Repeat(ctx, slog.New(slog.NewTextHandler(&logs, nil)), "form matches", time.Second, func(context.Context) error {
				time.Sleep(took)
				stop()
				return nil
			})

			if got := strings.Contains(logs.String(), "form matches was slow"); got != want {
				t.Errorf("task of %v logged = %v, want %v: %s", took, got, want, logs.String())
			}
		})
	}
}
