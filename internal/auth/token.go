package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
)

// HashToken returns a hex SHA-256 of the raw API token.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// EqualHash compares a raw token to a stored hash in constant time.
func EqualHash(raw, hash string) bool {
	want := HashToken(raw)
	return subtle.ConstantTimeCompare([]byte(want), []byte(hash)) == 1
}

func isPublicPath(path string) bool {
	return path == "/healthz" || path == "/readyz" || path == "/hooks/github"
}

// Middleware validates Authorization: Bearer <token> against the expected raw token.
func Middleware(expectedRaw string) func(http.Handler) http.Handler {
	expectedHash := HashToken(expectedRaw)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isPublicPath(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			authz := r.Header.Get("Authorization")
			if !strings.HasPrefix(authz, "Bearer ") {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}
			token := strings.TrimPrefix(authz, "Bearer ")
			if !EqualHash(token, expectedHash) {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
