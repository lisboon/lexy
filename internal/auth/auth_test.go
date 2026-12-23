package auth_test

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lisboon/lexy/internal/auth"
)

var (
	current = strings.Repeat("a", 32)
	next    = strings.Repeat("b", 32)
)

func TestRequireAcceptsOnlyKnownTokens(t *testing.T) {
	tokens, err := auth.NewServiceTokens([]string{current, next})
	if err != nil {
		t.Fatalf("NewServiceTokens: %v", err)
	}
	handler := tokens.Require(slog.New(slog.DiscardHandler), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	tests := map[string]struct {
		header string
		want   int
	}{
		"current token":    {"Bearer " + current, http.StatusNoContent},
		"next token":       {"Bearer " + next, http.StatusNoContent},
		"lowercase scheme": {"bearer " + current, http.StatusNoContent},
		"no header":        {"", http.StatusUnauthorized},
		"empty token":      {"Bearer ", http.StatusUnauthorized},
		"unknown token":    {"Bearer " + strings.Repeat("c", 32), http.StatusUnauthorized},
		"token prefix":     {"Bearer " + current[:31], http.StatusUnauthorized},
		"other scheme":     {"Basic " + current, http.StatusUnauthorized},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/", nil)
			request.Header.Set("Authorization", test.header)
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			if response.Code != test.want {
				t.Fatalf("status = %d, want %d", response.Code, test.want)
			}
		})
	}
}

func TestNewServiceTokensIgnoresSpacesAroundTokens(t *testing.T) {
	tokens, err := auth.NewServiceTokens([]string{current, " " + next + "\n"})
	if err != nil {
		t.Fatalf("NewServiceTokens: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	request.Header.Set("Authorization", "Bearer "+next)
	response := httptest.NewRecorder()

	tokens.Require(slog.New(slog.DiscardHandler), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
}

func TestNewServiceTokensRefusesWeakConfiguration(t *testing.T) {
	tests := map[string][]string{
		"no token":          nil,
		"empty token":       {""},
		"only spaces":       {strings.Repeat(" ", 32)},
		"short token":       {current[:31]},
		"one short of many": {current, "short"},
	}
	for name, tokens := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := auth.NewServiceTokens(tokens); !errors.Is(err, auth.ErrInvalidTokens) {
				t.Fatalf("err = %v, want %v", err, auth.ErrInvalidTokens)
			}
		})
	}
}
