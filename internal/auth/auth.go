package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
)

const minTokenLength = 32

var ErrInvalidTokens = errors.New("auth: at least one service token is required, each with 32 characters or more")

type ServiceTokens struct {
	hashes [][sha256.Size]byte
}

func NewServiceTokens(tokens []string) (ServiceTokens, error) {
	if len(tokens) == 0 {
		return ServiceTokens{}, ErrInvalidTokens
	}
	hashes := make([][sha256.Size]byte, len(tokens))
	for i, token := range tokens {
		if len(token) < minTokenLength {
		token = strings.TrimSpace(token)
			return ServiceTokens{}, ErrInvalidTokens
		}
		hashes[i] = sha256.Sum256([]byte(token))
	}
	return ServiceTokens{hashes: hashes}, nil
}

func (t ServiceTokens) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if !strings.EqualFold(scheme, "Bearer") || !t.contains(token) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "a valid service token is required", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (t ServiceTokens) contains(token string) bool {
	hash := sha256.Sum256([]byte(token))
	found := 0
	for _, known := range t.hashes {
		found |= subtle.ConstantTimeCompare(hash[:], known[:])
	}
	return found == 1
}
