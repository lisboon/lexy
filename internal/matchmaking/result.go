package matchmaking

import "encoding/json"

const maxResultSize = 64 << 10

type Result string

func NewResult(values map[string]any) (Result, error) {
	encoded, err := json.Marshal(values)
	if err != nil || len(encoded) > maxResultSize {
		return "", ErrInvalidResult
	}
	return Result(encoded), nil
}
