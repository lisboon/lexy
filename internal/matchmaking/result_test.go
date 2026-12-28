package matchmaking_test

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/lisboon/lexy/internal/matchmaking"
)

func TestNewResult(t *testing.T) {
	const quotesAndName = len(`{"a":""}`)
	tests := map[string]struct {
		values map[string]any
		want   matchmaking.Result
		err    error
	}{
		"empty":       {map[string]any{}, "{}", nil},
		"any order":   {map[string]any{"winner": 0.0, "score": []any{13.0, 9.0}}, `{"score":[13,9],"winner":0}`, nil},
		"largest":     {map[string]any{"a": strings.Repeat("a", 64<<10-quotesAndName)}, matchmaking.Result(`{"a":"` + strings.Repeat("a", 64<<10-quotesAndName) + `"}`), nil},
		"too large":   {map[string]any{"a": strings.Repeat("a", 64<<10-quotesAndName+1)}, "", matchmaking.ErrInvalidResult},
		"not in JSON": {map[string]any{"a": math.NaN()}, "", matchmaking.ErrInvalidResult},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if got, err := matchmaking.NewResult(test.values); got != test.want || !errors.Is(err, test.err) {
				t.Fatalf("result = %.100s, err = %v, want %.100s and %v", got, err, test.want, test.err)
			}
		})
	}
}
