package monitoring

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/VictoriaMetrics/metrics"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewHandler(set *metrics.Set) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		set.WritePrometheus(w)
		metrics.WriteProcessMetrics(w)
	})
	return mux
}

func CountConnections(set *metrics.Set, pool *pgxpool.Pool) {
	set.NewGauge("lexy_database_connections_in_use", func() float64 { return float64(pool.Stat().AcquiredConns()) })
	set.NewGauge("lexy_database_connections_max", func() float64 { return float64(pool.Stat().MaxConns()) })
}

func CountRequests(set *metrics.Set) connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			started, method := time.Now(), path.Base(spec.Procedure)
			err := next(ctx, spec, stream)
			set.GetOrCreatePrometheusHistogram(fmt.Sprintf("lexy_request_duration_seconds{method=%q}", method)).UpdateDuration(started)
			set.GetOrCreateCounter(fmt.Sprintf("lexy_requests_total{method=%q,code=%q}", method, codeOf(err))).Inc()
			return err
		}
	}
}

func codeOf(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, context.Canceled):
		return connect.CodeCanceled.String()
	case errors.Is(err, context.DeadlineExceeded):
		return connect.CodeDeadlineExceeded.String()
	default:
		return connect.CodeOf(err).String()
	}
}
