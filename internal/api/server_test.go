package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chris-pasquali/engineer-factory/internal/api"
	"github.com/chris-pasquali/engineer-factory/internal/domain"
	"github.com/chris-pasquali/engineer-factory/internal/notify"
	"github.com/chris-pasquali/engineer-factory/internal/ops"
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

type recSender struct{ n int }

func (r *recSender) Name() string  { return "rec" }
func (r *recSender) Enabled() bool { return true }
func (r *recSender) Send(context.Context, string, string) error {
	r.n++
	return nil
}

func TestReadyIsSeparateFromLiveness(t *testing.T) {
	srv := api.NewServer(store.NewMemory(), &orchestrator.MemoryStarter{}, "t", "s")
	rec := &recSender{}
	srv.Notifier = notify.New(rec, nil)
	srv.Ready = func(context.Context) error { return fmt.Errorf("postgres down") }

	live := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, live)
	if rr.Code != http.StatusOK {
		t.Fatalf("healthz %d", rr.Code)
	}
	ready := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, ready)
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz %d %s", rr.Code, rr.Body.String())
	}
	if rec.n != 1 {
		t.Fatalf("alerts %d", rec.n)
	}
}

func TestKillSwitchPersistsInFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kill.json")
	book, err := ops.OpenFileBook(path)
	if err != nil {
		t.Fatal(err)
	}
	srv := api.NewServer(store.NewMemory(), &orchestrator.MemoryStarter{}, "t", "s")
	srv.Kills = book
	ops.SetActive(book)
	req := httptest.NewRequest(http.MethodPost, "/v1/controls/kill", bytes.NewReader([]byte(`{"scope":"global","reason":"stop spend"}`)))
	req.Header.Set("Authorization", "Bearer t")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("kill %d %s", rr.Code, rr.Body.String())
	}
	again, err := ops.OpenFileBook(path)
	if err != nil {
		t.Fatal(err)
	}
	kills, err := again.List(context.Background())
	if err != nil || len(kills) != 1 {
		t.Fatalf("%+v %v", kills, err)
	}
}

func TestPipelineRequiresBearerAndReadsRecordedState(t *testing.T) {
	mem := store.NewMemory()
	srv := api.NewServer(mem, &orchestrator.MemoryStarter{}, "test-token", "whsec")
	created := createTask(t, srv, "Fix the auth check")
	if err := mem.UpdateTaskStatus(context.Background(), created.ID, domain.TaskNeedsHuman); err != nil {
		t.Fatal(err)
	}
	if _, err := mem.CreateGate(context.Background(), created.ID, "ask_human"); err != nil {
		t.Fatal(err)
	}
	if err := mem.AppendEvent(context.Background(), created.ID, "stage", "worker", map[string]any{
		"stage": "implement", "state": "failed", "model": "qwen2.5-coder:7b", "tier": "T1",
		"reason": "climbed after a failing test", "output": "implement failed", "cost_usd": 0.02,
	}); err != nil {
		t.Fatal(err)
	}

	open := httptest.NewRequest(http.MethodGet, "/v1/pipeline", nil)
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, open)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("open pipeline %d", rr.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/tasks/"+created.ID+"/pipeline", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("pipeline %d %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), `"waiting"`) || !strings.Contains(rr.Body.String(), "qwen2.5-coder:7b") {
		t.Fatalf("body %s", rr.Body.String())
	}
	if strings.Contains(rr.Body.String(), `"Merge"`) {
		t.Fatal("pipeline offered a merge control")
	}
}

func createTask(t *testing.T, srv *api.Server, title string) domain.Task {
	t.Helper()
	body, _ := json.Marshal(domain.CreateTaskRequest{Title: title, Source: "cli"})
	req := httptest.NewRequest(http.MethodPost, "/v1/tasks", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rr.Code, rr.Body.String())
	}
	var created domain.Task
	if err := json.Unmarshal(rr.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	return created
}
