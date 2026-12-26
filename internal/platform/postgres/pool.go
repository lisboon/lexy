package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	lockTimeout            = "1s"
	idleTransactionTimeout = "5s"
)

var ErrInvalidMaxConnections = errors.New("postgres: the largest number of connections must be 1 or more")

func Open(ctx context.Context, url, maxConnections string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("read the database url: %w", err)
	}
	config.ConnConfig.RuntimeParams["lock_timeout"] = lockTimeout
	config.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = idleTransactionTimeout

	if maxConnections != "" {
		size, err := strconv.ParseInt(maxConnections, 10, 32)
		if err != nil || size < 1 {
			return nil, ErrInvalidMaxConnections
		}
		config.MaxConns = int32(size)
	}

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("create the pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to the database: %w", err)
	}
	return pool, nil
}
