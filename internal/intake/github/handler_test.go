package github_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/chris-pasquali/engineer-factory/internal/api"
	"github.com/chris-pasquali/engineer-factory/internal/orchestrator"
	"github.com/chris-pasquali/engineer-factory/internal/store"
)

const fixtureSecret = "test-webhook-secret"

func fixtureDir(t *testing.T) string {
	t.Helper()
	return filepath.Join("..", "..", "..", "tests", "fixtures", "github")
}

func postFixture(t *testing.T, h http.Handler, name string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(fixtureDir(t), name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	hdrBytes, err := os.ReadFile(filepath.Join(fixtureDir(t), name+".headers.json"))
	if err != nil {
		t.Fatal(err)
	}
	var hdr map[string]string
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/hooks/github", bytes.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestWebhookIssuesLabeledCreatesTask(t *testing.T) {
	mem := store.NewMemory()
	srv := api.NewServer(mem, &orchestrator.MemoryStarter{}, "tok", fixtureSecret)

	rr := postFixture(t, srv.Handler(), "issues_labeled_factory")
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
	}
	var resp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["outcome"] != "created" {
		t.Fatalf("outcome=%v body=%s", resp["outcome"], rr.Body.String())
	}

	// Dedup on second delivery with new delivery id but same issue
	body, _ := os.ReadFile(filepath.Join(fixtureDir(t), "issues_labeled_factory.json"))
	hdrBytes, _ := os.ReadFile(filepath.Join(fixtureDir(t), "issues_labeled_factory.headers.json"))
	var hdr map[string]string
	_ = json.Unmarshal(hdrBytes, &hdr)
	req := httptest.NewRequest(http.MethodPost, "/hooks/github", bytes.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	req.Header.Set("X-GitHub-Delivery", "delivery-issues-labeled-again")
	rr2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr2, req)
	var resp2 map[string]any
	_ = json.Unmarshal(rr2.Body.Bytes(), &resp2)
	if resp2["outcome"] != "deduped" {
		t.Fatalf("expected deduped got %v", resp2)
	}

	tasks, _ := mem.ListTasks(nil, 10)
	if len(tasks) != 1 {
		t.Fatalf("want 1 task got %d", len(tasks))
	}
}

func TestWebhookRejectsBadSignature(t *testing.T) {
	mem := store.NewMemory()
	srv := api.NewServer(mem, &orchestrator.MemoryStarter{}, "tok", fixtureSecret)
	body, _ := os.ReadFile(filepath.Join(fixtureDir(t), "issues_labeled_factory.json"))
	req := httptest.NewRequest(http.MethodPost, "/hooks/github", bytes.NewReader(body))
	req.Header.Set("X-GitHub-Event", "issues")
	req.Header.Set("X-Hub-Signature-256", "sha256=00")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("got %d", rr.Code)
	}
}

func TestWebhookSkipsUnlabeledIssue(t *testing.T) {
	mem := store.NewMemory()
	srv := api.NewServer(mem, &orchestrator.MemoryStarter{}, "tok", fixtureSecret)
	rr := postFixture(t, srv.Handler(), "issues_opened_no_label")
	var resp map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &resp)
	if resp["outcome"] != "skipped_no_factory_label" {
		t.Fatalf("%v", resp)
	}
}

func TestWebhookSideEventsRecord(t *testing.T) {
	mem := store.NewMemory()
	srv := api.NewServer(mem, &orchestrator.MemoryStarter{}, "tok", fixtureSecret)
	_ = postFixture(t, srv.Handler(), "issues_labeled_factory")

	for _, name := range []string{"issue_comment", "pull_request_review", "check_run"} {
		rr := postFixture(t, srv.Handler(), name)
		if rr.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", name, rr.Code, rr.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(rr.Body.Bytes(), &resp)
		if resp["outcome"] != "recorded" && resp["outcome"] != "no_task" {
			// PR/check may be no_task if not linked; comment should record
			if name == "issue_comment" && resp["outcome"] != "recorded" {
				t.Fatalf("%s outcome %v", name, resp)
			}
		}
	}
}

func TestWebhookIdempotentDelivery(t *testing.T) {
	mem := store.NewMemory()
	srv := api.NewServer(mem, &orchestrator.MemoryStarter{}, "tok", fixtureSecret)
	rr1 := postFixture(t, srv.Handler(), "issues_labeled_factory")
	rr2 := postFixture(t, srv.Handler(), "issues_labeled_factory")
	var r2 map[string]any
	_ = json.Unmarshal(rr2.Body.Bytes(), &r2)
	if r2["duplicate"] != true {
		t.Fatalf("expected duplicate, got %v (first=%s)", r2, rr1.Body.String())
	}
}
