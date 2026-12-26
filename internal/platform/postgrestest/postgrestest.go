package postgrestest

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/lisboon/lexy/internal/platform/postgres"
)

func Run(migrations string, tests func(*pgxpool.Pool) int) (code int, err error) {
	ctx := context.Background()

	scripts, err := filepath.Glob(filepath.Join(migrations, "*.sql"))
	if err != nil {
		return 0, fmt.Errorf("list migrations: %w", err)
	}

	container, err := tcpostgres.Run(ctx, "postgres:18-alpine",
		tcpostgres.WithOrderedInitScripts(scripts...),
		tcpostgres.BasicWaitStrategies(),
	)
	defer func() {
		err = errors.Join(err, testcontainers.TerminateContainer(container))
	}()
	if err != nil {
		return 0, fmt.Errorf("start postgres: %w", err)
	}

	url, err := container.ConnectionString(ctx)
	if err != nil {
		return 0, fmt.Errorf("read connection string: %w", err)
	}
	pool, err := postgres.Open(ctx, url, "")
	if err != nil {
		return 0, err
	}
	defer pool.Close()

	return tests(pool), nil
}
