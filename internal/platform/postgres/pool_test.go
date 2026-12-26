package postgres_test

import (
	"errors"
	"testing"

	"github.com/lisboon/lexy/internal/platform/postgres"
)

func TestOpenRefusesAnInvalidNumberOfConnections(t *testing.T) {
	for _, connections := range []string{"0", "-1", "many", "3000000000"} {
		if _, err := postgres.Open(t.Context(), "postgres://localhost/unused", connections); !errors.Is(err, postgres.ErrInvalidMaxConnections) {
			t.Errorf("%s connections: err = %v, want %v", connections, err, postgres.ErrInvalidMaxConnections)
		}
	}
}
