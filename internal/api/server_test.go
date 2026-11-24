package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chris-pasquali/engineer-factory/internal/api"
	"github.com/chris-pasquali/engineer-factory/internal/domain"
	"github.com/chris-pasquali/engineer-factory/internal/orchestrator"
	"github.com/chris-pasquali/engineer-factory/internal/store"
)

func TestCreateGetListTask(t *testing.T) {
	mem := store.NewMemory()
	starter := &orchestrator.MemoryStarter{}
	srv := api.NewServer(mem, starter, "test-token")

	body, _ := json.Marshal(domain.CreateTaskRequest{Title: "Fix flake", Body: "auth test"})
	req := httptest.NewRequest(http.MethodPost, "/v1/tasks", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rr.Code, rr.Body.String())
	}
	var created domain.Task
	if err := json.Unmarshal(rr.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Status != domain.TaskReceived {
		t.Fatalf("status %s", created.Status)
	}
	if len(starter.Started) != 1 {
		t.Fatalf("expected workflow start, got %v", starter.Started)
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/tasks/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("get: %d", rr.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/tasks", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("list: %d", rr.Code)
	}
}

func TestNoMergeEndpoints(t *testing.T) {
	// Invariant: API must not expose merge.
	mem := store.NewMemory()
	srv := api.NewServer(mem, &orchestrator.MemoryStarter{}, "t")
	for _, path := range []string{"/v1/merge", "/v1/tasks/x/merge", "/merge"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header.Set("Authorization", "Bearer t")
		rr := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rr, req)
		if rr.Code == http.StatusOK || rr.Code == http.StatusCreated {
			t.Fatalf("merge path %s unexpectedly succeeded", path)
		}
	}
}
