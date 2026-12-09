package pipeline

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
)

const (
	Pending = "pending"
	Running = "running"
	Passed  = "passed"
	Failed  = "failed"
	Skipped = "skipped"
	Waiting = "waiting"
)

// Stage is one step Chris can read on a task.
type Stage struct {
	ID          string  `json:"id"`
	Label       string  `json:"label"`
	State       string  `json:"state"`
	Model       string  `json:"model,omitempty"`
	Tier        string  `json:"tier,omitempty"`
	DurationSec int     `json:"duration_sec,omitempty"`
	CostUSD     float64 `json:"cost_usd,omitempty"`
	Reason      string  `json:"reason,omitempty"`
	Output      string  `json:"output,omitempty"`
}

// View is the pipeline for one task.
type View struct {
	TaskID       string  `json:"task_id"`
	Title        string  `json:"title"`
	Status       string  `json:"status"`
	Repo         string  `json:"repo,omitempty"`
	Waiting      bool    `json:"waiting"`
	Current      string  `json:"current"`
	CurrentLabel string  `json:"current_label"`
	Reason       string  `json:"reason,omitempty"`
	Stages       []Stage `json:"stages"`
}

type spec struct {
	id    string
	label string
}

var order = []spec{
	{"intake", "Intake"},
	{"plan", "Plan"},
	{"plan_approval", "Plan approval"},
	{"implement", "Implement"},
	{"verify", "Verify and scan"},
	{"review", "Review"},
	{"fix", "Fix rounds"},
	{"pr_opened", "PR opened"},
	{"waiting", "Waiting on you"},
}

// Project builds a stage row from the task, its events, gates, runs, and usage.
// Recorded stage events and runs fill model, tier, duration, cost, and the stop reason.
// Status and open gates fill any stage the workflow has not written yet.
func Project(task domain.Task, events []domain.TaskEvent, gates []domain.Gate, runs []domain.Run, usage []domain.UsageLedgerEntry) View {
	stages := make([]Stage, len(order))
	index := map[string]int{}
	for i, spec := range order {
		stages[i] = Stage{ID: spec.id, Label: spec.label, State: Pending}
		index[spec.id] = i
	}
	seen := map[string]bool{}

	chronological := append([]domain.TaskEvent(nil), events...)
	sort.SliceStable(chronological, func(i, j int) bool {
		return chronological[i].At.Before(chronological[j].At)
	})
	for _, ev := range chronological {
		if ev.Type != "stage" {
			continue
		}
		id := canonical(str(ev.Payload, "stage"))
		i, ok := index[id]
		if !ok {
			continue
		}
		seen[id] = true
		merge(&stages[i], ev.Payload)
	}

	byRun := map[string][]domain.UsageLedgerEntry{}
	for _, row := range usage {
		byRun[row.RunID] = append(byRun[row.RunID], row)
	}
	for _, run := range runs {
		id := roleStage(run.Role)
		i, ok := index[id]
		if !ok {
			continue
		}
		seen[id] = true
		st := &stages[i]
		if st.State == Pending || st.State == "" {
			st.State = runState(run.Status)
		}
		if st.Tier == "" {
			st.Tier = run.Tier
		}
		if run.CostEstimated > 0 && st.CostUSD == 0 {
			st.CostUSD = run.CostEstimated
		}
		if d := int(run.UpdatedAt.Sub(run.CreatedAt).Round(time.Second).Seconds()); d > 0 && st.DurationSec == 0 {
			st.DurationSec = d
		}
		var cost float64
		var model string
		for _, row := range byRun[run.ID] {
			cost += row.CostUSD
			if model == "" {
				model = row.Model
			}
		}
		if st.Model == "" {
			st.Model = model
		}
		if cost > 0 {
			st.CostUSD = cost
		}
	}

	sortedGates := append([]domain.Gate(nil), gates...)
	sort.SliceStable(sortedGates, func(i, j int) bool {
		return sortedGates[i].CreatedAt.Before(sortedGates[j].CreatedAt)
	})
	planGate := false
	fixer := seen["fix"]
	for _, g := range sortedGates {
		text := strings.TrimSpace(deref(g.Comment))
		switch g.Type {
		case "plan_approval":
			planGate = true
			if g.Status == "open" {
				set(&stages[index["plan"]], Passed, "", text)
				set(&stages[index["plan_approval"]], Waiting, "Waiting for you to approve the plan.", text)
			} else if decision(g) == "approved" {
				set(&stages[index["plan"]], Passed, "", "")
				set(&stages[index["plan_approval"]], Passed, "", text)
			} else if g.Status == "answered" {
				set(&stages[index["plan_approval"]], Failed, "Plan approval stopped: "+decision(g), text)
			}
		case "pr_review":
			if g.Status == "open" {
				set(&stages[index["pr_opened"]], Passed, "", "")
				set(&stages[index["waiting"]], Waiting, "The pull request is open for you to review. You merge it on GitHub.", text)
			} else if decision(g) == "approved" {
				set(&stages[index["waiting"]], Passed, "You approved the review. Merge the pull request on GitHub.", text)
			}
		case "ask_human":
			if g.Status == "open" {
				reason := text
				if reason == "" {
					reason = "The factory asked you a question."
				}
				set(&stages[index["waiting"]], Waiting, reason, text)
			}
		case "budget":
			if g.Status == "open" {
				reason := text
				if reason == "" {
					reason = "Spend is over the cap. Approve more, or stop the task."
				}
				set(&stages[index["waiting"]], Waiting, reason, text)
			}
		case "outcome_review":
			if g.Status == "open" {
				reason := text
				if reason == "" {
					reason = "The factory stopped and is waiting on you."
				}
				set(&stages[index["waiting"]], Waiting, reason, text)
			}
		}
	}

	applyStatus(stages, index, task, planGate || seen["plan"] || seen["plan_approval"], fixer)

	if task.PRURL != nil && *task.PRURL != "" && stages[index["pr_opened"]].State == Pending {
		stages[index["pr_opened"]].State = Passed
		if stages[index["pr_opened"]].Output == "" {
			stages[index["pr_opened"]].Output = *task.PRURL
		}
	}

	view := View{
		TaskID: task.ID,
		Title:  task.Title,
		Status: string(task.Status),
		Stages: stages,
	}
	if task.RepoFullName != nil {
		view.Repo = *task.RepoFullName
	}
	finish(&view)
	return view
}

func applyStatus(stages []Stage, index map[string]int, task domain.Task, planTouched, fixer bool) {
	at := func(id string) *Stage { return &stages[index[id]] }
	passIfPending := func(ids ...string) {
		for _, id := range ids {
			if at(id).State == Pending {
				at(id).State = Passed
			}
		}
	}
	skipIfPending := func(ids ...string) {
		for _, id := range ids {
			if at(id).State == Pending {
				at(id).State = Skipped
			}
		}
	}

	switch task.Status {
	case domain.TaskReceived:
		if at("intake").State == Pending {
			at("intake").State = Running
		}
	case domain.TaskTriaged, domain.TaskQueued:
		passIfPending("intake")
		if !planTouched {
			skipIfPending("plan", "plan_approval")
		}
	case domain.TaskRunning:
		passIfPending("intake")
		if !planTouched {
			skipIfPending("plan", "plan_approval")
		}
		if at("implement").State == Pending {
			at("implement").State = Running
		}
	case domain.TaskAwaitingReview:
		passIfPending("intake", "implement", "verify", "review", "pr_opened")
		if !planTouched {
			skipIfPending("plan", "plan_approval")
		}
		if !fixer {
			skipIfPending("fix")
		}
		if at("waiting").State == Pending {
			at("waiting").State = Waiting
			at("waiting").Reason = "The pull request is open for you to review. You merge it on GitHub."
		}
	case domain.TaskNeedsHuman:
		passIfPending("intake")
		if !planTouched {
			skipIfPending("plan", "plan_approval")
		}
		if at("waiting").State == Pending || at("waiting").State == Skipped {
			at("waiting").State = Waiting
		}
		if at("waiting").Reason == "" {
			at("waiting").Reason = "The factory stopped and is waiting on you."
		}
	case domain.TaskFailed:
		passIfPending("intake")
		if at("implement").State == Pending || at("implement").State == Running {
			at("implement").State = Failed
			if at("implement").Reason == "" {
				at("implement").Reason = "The run failed."
			}
		}
	case domain.TaskCancelled:
		for i := range stages {
			if stages[i].State == Pending || stages[i].State == Running {
				stages[i].State = Skipped
			}
		}
		if at("waiting").Reason == "" {
			at("waiting").Reason = "Cancelled."
		}
	case domain.TaskSucceeded:
		passIfPending("intake", "implement", "verify", "review", "pr_opened")
		if !planTouched {
			skipIfPending("plan", "plan_approval")
		}
		if !fixer {
			skipIfPending("fix")
		}
		if at("waiting").State == Pending {
			at("waiting").State = Passed
		}
	}
}

func finish(view *View) {
	current := 0
	for i, stage := range view.Stages {
		if stage.State == Waiting || stage.State == Running || stage.State == Failed {
			current = i
			break
		}
		if stage.State == Passed {
			current = i
		}
	}
	view.Current = view.Stages[current].ID
	view.CurrentLabel = view.Stages[current].Label
	view.Reason = view.Stages[current].Reason
	for _, stage := range view.Stages {
		if stage.State == Waiting {
			view.Waiting = true
			view.Current = stage.ID
			view.CurrentLabel = stage.Label
			if stage.Reason != "" {
				view.Reason = stage.Reason
			}
			break
		}
	}
	if view.Status == string(domain.TaskNeedsHuman) || view.Status == string(domain.TaskAwaitingReview) {
		view.Waiting = true
	}
}

func merge(stage *Stage, payload map[string]any) {
	if state := str(payload, "state"); state != "" {
		stage.State = state
	}
	if model := str(payload, "model"); model != "" {
		stage.Model = model
	}
	if tier := str(payload, "tier"); tier != "" {
		stage.Tier = tier
	}
	if reason := str(payload, "reason"); reason != "" {
		stage.Reason = reason
	}
	if output := str(payload, "output"); output != "" {
		stage.Output = output
	}
	if sec := num(payload, "duration_sec"); sec > 0 {
		stage.DurationSec = int(sec)
	}
	if cost := num(payload, "cost_usd"); cost > 0 {
		stage.CostUSD = cost
	}
}

func set(stage *Stage, state, reason, output string) {
	if state != "" {
		stage.State = state
	}
	if reason != "" {
		stage.Reason = reason
	}
	if output != "" && stage.Output == "" {
		stage.Output = output
	}
}

func canonical(stage string) string {
	switch strings.ToLower(strings.TrimSpace(stage)) {
	case "intake", "triage":
		return "intake"
	case "plan", "planner":
		return "plan"
	case "plan_approval", "plan-approval":
		return "plan_approval"
	case "implement", "implementer":
		return "implement"
	case "verify", "verifier", "scan":
		return "verify"
	case "review", "reviewer":
		return "review"
	case "fix", "fixer", "fix_rounds":
		return "fix"
	case "pr", "pr_opened", "pull_request":
		return "pr_opened"
	case "waiting", "needs_human", "human":
		return "waiting"
	default:
		return stage
	}
}

func roleStage(role string) string {
	return canonical(role)
}

func runState(status string) string {
	switch strings.ToLower(status) {
	case "succeeded", "success", "passed", "ok":
		return Passed
	case "failed", "error":
		return Failed
	case "running":
		return Running
	case "cancelled", "canceled", "skipped":
		return Skipped
	case "waiting", "needs_human":
		return Waiting
	default:
		return Pending
	}
}

func decision(g domain.Gate) string {
	if g.Decision == nil {
		return ""
	}
	return *g.Decision
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func str(payload map[string]any, key string) string {
	if payload == nil {
		return ""
	}
	v, ok := payload[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case fmt.Stringer:
		return t.String()
	default:
		return fmt.Sprint(t)
	}
}

func num(payload map[string]any, key string) float64 {
	if payload == nil {
		return 0
	}
	switch t := payload[key].(type) {
	case float64:
		return t
	case float32:
		return float64(t)
	case int:
		return float64(t)
	case int64:
		return float64(t)
	default:
		return 0
	}
}
