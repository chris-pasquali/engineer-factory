package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHashAndEqual(t *testing.T) {
	h := HashToken("secret")
	if !EqualHash("secret", h) {
		t.Fatal("expected equal")
	}
	if EqualHash("other", h) {
		t.Fatal("expected mismatch")
	}
}

func TestMiddleware(t *testing.T) {
	h := Middleware("tok")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/v1/tasks", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("got %d", rr.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("health got %d", rr.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/tasks", nil)
	req.Header.Set("Authorization", "Bearer tok")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("authed got %d", rr.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/hooks/github", nil)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("hooks path should bypass bearer auth, got %d", rr.Code)
	}
}
