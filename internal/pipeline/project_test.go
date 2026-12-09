package pipeline

import (
	"strings"
	"testing"
	"time"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
)

func TestProjectReadsRunsGatesAndStageEvents(t *testing.T) {
	now := time.Now().UTC()
	repo := "acme/pilot"
	pr := "https://github.com/acme/pilot/pull/4"
	comment := "gitleaks: possible token in auth.go"
	task := domain.Task{
		ID: "task-1", Title: "Fix the auth check", Status: domain.TaskNeedsHuman,
		RepoFullName: &repo, PRURL: &pr,
	}
	events := []domain.TaskEvent{
		{Type: "stage", At: now.Add(-time.Minute), Payload: map[string]any{
			"stage": "plan", "state": Passed, "model": "claude-opus-4-5", "tier": "T3",
			"duration_sec": 30, "cost_usd": 0.4, "output": "Add a bearer check before the handler.",
		}},
		{Type: "stage", At: now, Payload: map[string]any{
			"stage": "implement", "state": Failed, "model": "qwen2.5-coder:7b", "tier": "T1",
			"reason": "climbed after a failing test", "output": "implement failed",
		}},
	}
	runs := []domain.Run{{
		ID: "run-1", TaskID: "task-1", Role: "implementer", Tier: "T1", Status: "failed",
		CostEstimated: 0.05, CreatedAt: now.Add(-20 * time.Second), UpdatedAt: now,
	}}
	usage := []domain.UsageLedgerEntry{{RunID: "run-1", TaskID: "task-1", Model: "qwen2.5-coder:7b", CostUSD: 0.02}}
	gates := []domain.Gate{{
		TaskID: "task-1", Type: "ask_human", Status: "open", Comment: &comment, CreatedAt: now,
	}}

	view := Project(task, events, gates, runs, usage)
	if len(view.Stages) != 9 {
		t.Fatalf("stages %d", len(view.Stages))
	}
	if !view.Waiting || view.Current != "waiting" {
		t.Fatalf("current %+v", view)
	}
	plan := stage(view, "plan")
	if plan.Model != "claude-opus-4-5" || plan.Tier != "T3" || plan.DurationSec != 30 || plan.CostUSD != 0.4 {
		t.Fatalf("plan %+v", plan)
	}
	if !strings.Contains(plan.Output, "bearer check") {
		t.Fatalf("plan output %q", plan.Output)
	}
	impl := stage(view, "implement")
	if impl.State != Failed || impl.CostUSD != 0.02 || !strings.Contains(impl.Reason, "climbed") {
		t.Fatalf("implement %+v", impl)
	}
	if stage(view, "waiting").State != Waiting || !strings.Contains(view.Reason, "token") {
		t.Fatalf("waiting %+v", view)
	}
}

func TestProjectInfersReviewFromStatus(t *testing.T) {
	repo := "acme/pilot"
	pr := "https://github.com/acme/pilot/pull/4"
	task := domain.Task{ID: "task-2", Title: "Add health", Status: domain.TaskAwaitingReview, RepoFullName: &repo, PRURL: &pr}
	view := Project(task, nil, []domain.Gate{{Type: "pr_review", Status: "open", TaskID: "task-2"}}, nil, nil)
	if stage(view, "plan").State != Skipped || stage(view, "pr_opened").State != Passed {
		t.Fatalf("%+v", view.Stages)
	}
	if !view.Waiting {
		t.Fatal("expected the open pull request to wait on a person")
	}
	if strings.Contains(strings.ToLower(view.Reason), "merge button") {
		t.Fatal(view.Reason)
	}
}

func stage(view View, id string) Stage {
	for _, s := range view.Stages {
		if s.ID == id {
			return s
		}
	}
	return Stage{}
}
