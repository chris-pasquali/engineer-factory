package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
	"github.com/chris-pasquali/engineer-factory/internal/orchestrator"
	"github.com/chris-pasquali/engineer-factory/internal/store"
)

// Handler serves POST /hooks/github.
type Handler struct {
	Store         store.TaskRepository
	Starter       orchestrator.WorkflowStarter
	WebhookSecret string
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, `{"error":"read body"}`, http.StatusBadRequest)
		return
	}
	sig := r.Header.Get("X-Hub-Signature-256")
	if err := VerifySignature(h.WebhookSecret, body, sig); err != nil {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}

	event := r.Header.Get("X-GitHub-Event")
	delivery := r.Header.Get("X-GitHub-Delivery")
	if delivery != "" {
		seen, err := h.Store.SeenWebhookDelivery(r.Context(), delivery)
		if err == nil && seen {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "duplicate": true})
			return
		}
	}

	outcome := "ignored"
	var result any
	switch event {
	case "issues":
		outcome, result = h.handleIssues(r.Context(), body)
	case "issue_comment":
		outcome, result = h.handleSideEvent(r.Context(), event, body)
	case "pull_request_review":
		outcome, result = h.handleSideEvent(r.Context(), event, body)
	case "check_run":
		outcome, result = h.handleSideEvent(r.Context(), event, body)
	case "ping":
		outcome = "pong"
		result = map[string]string{"zen": "pong"}
	default:
		outcome = "ignored_event"
	}

	if delivery != "" {
		_ = h.Store.RecordWebhookDelivery(r.Context(), delivery, event, outcome)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "event": event, "outcome": outcome, "result": result})
}

func (h *Handler) handleIssues(ctx context.Context, body []byte) (string, any) {
	ev, err := ParseIssueEvent(body)
	if err != nil {
		return "parse_error", map[string]string{"error": err.Error()}
	}
	if !ev.ShouldCreateTask() {
		return "skipped_no_factory_label", nil
	}
	n := NormalizeIssue(ev)
	req := n.ToCreateRequest()
	ghID := n.GitHubRepoID
	repo, err := h.Store.UpsertRepo(ctx, n.RepoFullName, &ghID, n.DefaultBranch)
	if err != nil {
		return "repo_error", map[string]string{"error": err.Error()}
	}
	_ = repo

	existing, err := h.Store.FindTaskByRepoExternalRef(ctx, repo.ID, n.ExternalRef)
	if err == nil {
		return "deduped", map[string]any{"task_id": existing.ID, "status": existing.Status}
	}

	t, err := h.Store.CreateTask(ctx, req)
	if err != nil {
		return "create_error", map[string]string{"error": err.Error()}
	}
	h.startWorkflow(ctx, t)
	return "created", map[string]any{"task_id": t.ID, "external_ref": n.ExternalRef}
}

func (h *Handler) handleSideEvent(ctx context.Context, event string, body []byte) (string, any) {
	meta, err := ParseGenericMeta(event, body)
	if err != nil {
		return "parse_error", map[string]string{"error": err.Error()}
	}
	task, err := h.findRelatedTask(ctx, meta)
	if err != nil {
		return "no_task", map[string]any{"meta": meta}
	}
	payload := map[string]any{
		"action": meta.Action, "summary": meta.Summary,
		"issue": meta.IssueNumber, "pr": meta.PRNumber,
	}
	if err := h.Store.AppendEvent(ctx, task.ID, "github_"+event, "github", payload); err != nil {
		return "event_error", map[string]string{"error": err.Error()}
	}
	return "recorded", map[string]any{"task_id": task.ID}
}

func (h *Handler) findRelatedTask(ctx context.Context, meta EventMeta) (*domain.Task, error) {
	if meta.RepoFullName == "" {
		return nil, fmt.Errorf("no repo")
	}
	repo, err := h.Store.GetRepoByFullName(ctx, meta.RepoFullName)
	if err != nil {
		return nil, err
	}
	if meta.IssueNumber > 0 {
		ref := ExternalRefIssue(meta.RepoFullName, meta.IssueNumber)
		return h.Store.FindTaskByRepoExternalRef(ctx, repo.ID, ref)
	}
	// PR-linked events: look for external_ref github:pr:repo#n (recorded when PR opens in M4);
	// for M2, also try matching open tasks on the repo by scanning list (small solo MVP).
	if meta.PRNumber > 0 {
		ref := fmt.Sprintf("github:pr:%s#%d", meta.RepoFullName, meta.PRNumber)
		if t, err := h.Store.FindTaskByRepoExternalRef(ctx, repo.ID, ref); err == nil {
			return t, nil
		}
	}
	tasks, err := h.Store.ListTasks(ctx, 50)
	if err != nil {
		return nil, err
	}
	for i := range tasks {
		if tasks[i].RepoID != nil && *tasks[i].RepoID == repo.ID &&
			tasks[i].Status != domain.TaskCancelled && tasks[i].Status != domain.TaskFailed {
			return &tasks[i], nil
		}
	}
	return nil, store.ErrNotFound
}

func (h *Handler) startWorkflow(ctx context.Context, t *domain.Task) {
	if h.Starter == nil {
		return
	}
	wfID, err := orchestrator.StartForTask(ctx, h.Starter, *t)
	if err != nil {
		log.Printf("workflow start failed for %s: %v", t.ID, err)
		_ = h.Store.AppendEvent(ctx, t.ID, "workflow_start_failed", "github", map[string]any{"error": err.Error()})
		return
	}
	_ = h.Store.SetTemporalWorkflowID(ctx, t.ID, wfID)
	_ = h.Store.AppendEvent(ctx, t.ID, "workflow_started", "github", map[string]any{"workflow_id": wfID})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
