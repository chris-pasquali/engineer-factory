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

func TestCreateGetListCancelInbox(t *testing.T) {
	mem := store.NewMemory()
	starter := &orchestrator.MemoryStarter{}
	srv := api.NewServer(mem, starter, "test-token", "whsec")

	body, _ := json.Marshal(domain.CreateTaskRequest{Title: "Fix flake", Body: "auth test", Source: "cli"})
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

	req = httptest.NewRequest(http.MethodPost, "/v1/tasks/"+created.ID+"/cancel", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("cancel: %d %s", rr.Code, rr.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/inbox", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("inbox: %d", rr.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/tasks/"+created.ID+"/events", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("events: %d", rr.Code)
	}
}

func TestAnswerGate(t *testing.T) {
	mem := store.NewMemory()
	starter := &orchestrator.MemoryStarter{}
	srv := api.NewServer(mem, starter, "t", "s")
	task, err := mem.CreateTask(nil, domain.CreateTaskRequest{Title: "g"})
	if err != nil {
		t.Fatal(err)
	}
	gate, err := mem.CreateGate(nil, task.ID, "ask_human")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(domain.AnswerGateRequest{Decision: "retry", Comment: "go"})
	req := httptest.NewRequest(http.MethodPost, "/v1/gates/"+gate.ID+"/answer", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer t")
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("answer: %d %s", rr.Code, rr.Body.String())
	}
	if len(starter.Signals) != 1 || starter.Signals[0] != "gate:"+task.ID+":ask_human:retry" {
		t.Fatalf("signals %v", starter.Signals)
	}
}

func TestNoMergeEndpoints(t *testing.T) {
	mem := store.NewMemory()
	srv := api.NewServer(mem, &orchestrator.MemoryStarter{}, "t", "s")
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

func TestKillSwitchRequiresReason(t *testing.T) {
	mem := store.NewMemory()
	srv := api.NewServer(mem, &orchestrator.MemoryStarter{}, "t", "s")
	req := httptest.NewRequest(http.MethodPost, "/v1/controls/kill", bytes.NewReader([]byte(`{"scope":"global"}`)))
	req.Header.Set("Authorization", "Bearer t")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("missing reason: %d", rr.Code)
	}
	req = httptest.NewRequest(http.MethodPost, "/v1/controls/kill", bytes.NewReader([]byte(`{"scope":"global","reason":"stop spend"}`)))
	req.Header.Set("Authorization", "Bearer t")
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("kill: %d %s", rr.Code, rr.Body.String())
	}
}
