package orchestrator

import (
	"context"
	"errors"
	"time"

	"encoding/json"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
	"github.com/chris-pasquali/engineer-factory/internal/notify"
	"github.com/chris-pasquali/engineer-factory/internal/ops"
	"github.com/chris-pasquali/engineer-factory/internal/router"
	"github.com/chris-pasquali/engineer-factory/internal/verify"
)

// Activities are the side effects a task workflow may call. Nil hooks stay local and safe.
type Activities struct {
	TransitionFn func(ctx context.Context, id string, status domain.TaskStatus) error
	GateFn       func(ctx context.Context, in GateRecord) error
	Host         CodeHost
	ImplementFn  func(ctx context.Context, in RunInput) (RunOutput, error)
	VerifyFn     func(ctx context.Context, in RunInput) (RunOutput, error)
	FixFn        func(ctx context.Context, in RunInput) (RunOutput, error)
	RebaseFn     func(ctx context.Context, in RunInput) (RebaseOutput, error)
	CapacityFn   func(ctx context.Context, in CapacityInput) (CapacityOutput, error)
	EscalateFn   func(ctx context.Context, in EscalateInput) error
	NotifyFn     func(ctx context.Context, in NotifyInput) error
	PRFn         func(ctx context.Context, taskID, url string) error
	RouteFn      func(ctx context.Context, in router.Request) (router.Decision, error)
	MailFn       func(ctx context.Context, in NotifyInput) error
	PipeFn       func(ctx context.Context, in verify.Input) (verify.Report, error)
	FindingFn    func(ctx context.Context, taskID string, body []byte) (string, error)
	Notifier     *notify.Service
	StageFn      func(ctx context.Context, note StageNote) error
}

// StageNote is one pipeline fact the worker already learned while a step ran.
type StageNote struct {
	TaskID      string
	Stage       string
	State       string
	Model       string
	Tier        string
	Reason      string
	Output      string
	DurationSec int
	CostUSD     float64
}

type GateRecord struct {
	TaskID string
	Type   string
	Prompt string
}

type RunInput struct {
	TaskID string
	Role   string
	Mode   string
	Tier   string
	Files  []string
}

type RunOutput struct {
	OK             bool
	NeedsInput     bool
	BudgetExceeded bool
	Summary        string
}

type RebaseOutput struct {
	Conflict bool
}

type CapacityInput struct {
	Repo      string
	Running   int
	OpenPRs   int
	Files     []string
	BusyFiles []string
}

type CapacityOutput struct {
	Admit     bool
	Serialize bool
	Reason    string
}

type EscalateInput struct {
	TaskID string
	Reason string
}

type NotifyInput struct {
	TaskID string
	Kind   string
	Body   string
}

type PRInput struct {
	Owner string
	Repo  string
	Task  string
	Head  string
	Base  string
	Body  string
	Risk  string
}

type PROutput struct {
	URL    string
	Number int
}

func (a *Activities) TransitionTask(ctx context.Context, id string, status domain.TaskStatus) error {
	if a != nil && a.TransitionFn != nil {
		if err := a.TransitionFn(ctx, id, status); err != nil {
			return err
		}
	}
	a.noteStatus(ctx, id, status)
	return nil
}

func (a *Activities) RecordGate(ctx context.Context, in GateRecord) error {
	if a != nil && a.GateFn != nil {
		if err := a.GateFn(ctx, in); err != nil {
			return err
		}
	}
	a.noteGate(ctx, in)
	return nil
}

func (a *Activities) Route(ctx context.Context, in router.Request) (router.Decision, error) {
	var decision router.Decision
	var err error
	if a != nil && a.RouteFn != nil {
		decision, err = a.RouteFn(ctx, in)
	} else {
		decision, err = router.Decide(in)
	}
	if err == nil {
		a.note(ctx, StageNote{
			TaskID: in.TaskID, Stage: "intake", State: "passed",
			Model: decision.Model, Tier: decision.Tier, Reason: decision.Rationale,
		})
		a.note(ctx, StageNote{TaskID: in.TaskID, Stage: "implement", Model: decision.Model, Tier: decision.Tier})
	}
	return decision, err
}

func (a *Activities) NotifyBudget(ctx context.Context, in NotifyInput) (string, error) {
	if a != nil && a.MailFn != nil {
		if err := a.MailFn(ctx, in); err != nil {
			return "unsent", nil
		}
		return "sent", nil
	}
	d := a.notice().Dispatch(ctx, notify.Event{TaskID: in.TaskID, Kind: "budget", Body: in.Body})
	if d.Email == "sent" {
		return "sent", nil
	}
	return "unsent", nil
}

func (a *Activities) Classify(ctx context.Context, taskID string) (string, error) {
	_ = ctx
	_ = taskID
	return "low", nil
}

func (a *Activities) Implement(ctx context.Context, in RunInput) (RunOutput, error) {
	start := time.Now()
	var out RunOutput
	var err error
	if a != nil && a.ImplementFn != nil {
		out, err = a.ImplementFn(ctx, in)
	} else {
		_ = ctx
		switch in.Mode {
		case "block":
			err = ErrHeartbeatLost
		case "fail":
			out = RunOutput{OK: false, Summary: "implement failed"}
		case "ask":
			out = RunOutput{OK: false, NeedsInput: true, Summary: "need a decision"}
		case "budget":
			out = RunOutput{OK: false, BudgetExceeded: true, Summary: "hard budget stop"}
		default:
			out = RunOutput{OK: true, Summary: "implemented"}
		}
	}
	a.noteRun(ctx, "implement", in, out, err, start)
	return out, err
}

func (a *Activities) VerifyPipeline(ctx context.Context, in verify.Input) (verify.Report, error) {
	start := time.Now()
	var rep verify.Report
	var err error
	if a != nil && a.PipeFn != nil {
		rep, err = a.PipeFn(ctx, in)
	} else {
		rep = verify.Run(in)
	}
	state := "passed"
	reason := rep.Summary
	if err != nil {
		state = "failed"
		reason = err.Error()
	} else if !rep.OK {
		state = "failed"
	}
	a.note(ctx, StageNote{
		TaskID: in.TaskID, Stage: "verify", State: state, Reason: reason, Output: rep.Summary,
		DurationSec: secondsSince(start),
	})
	return rep, err
}

func (a *Activities) RecordFindings(ctx context.Context, taskID string, rep verify.Report) (string, error) {
	raw, err := json.Marshal(rep)
	if err != nil {
		return "", err
	}
	if a != nil && a.FindingFn != nil {
		return a.FindingFn(ctx, taskID, raw)
	}
	return "memory://findings/" + taskID, nil
}

func (a *Activities) Verify(ctx context.Context, in RunInput) (RunOutput, error) {
	if a != nil && a.VerifyFn != nil {
		return a.VerifyFn(ctx, in)
	}
	if in.Mode == "verify-fail" {
		return RunOutput{OK: false, Summary: "tests failed"}, nil
	}
	return RunOutput{OK: true}, nil
}

func (a *Activities) Fix(ctx context.Context, in RunInput) (RunOutput, error) {
	start := time.Now()
	var out RunOutput
	var err error
	if a != nil && a.FixFn != nil {
		out, err = a.FixFn(ctx, in)
	} else {
		out = RunOutput{OK: true, Summary: "fixer applied"}
	}
	a.noteRun(ctx, "fix", in, out, err, start)
	return out, err
}

func (a *Activities) Review(ctx context.Context, taskID string) error {
	a.note(ctx, StageNote{TaskID: taskID, Stage: "review", State: "passed", Output: "Advisory review recorded."})
	return nil
}

func (a *Activities) Summarize(ctx context.Context, taskID, note string) (string, error) {
	_ = ctx
	if note == "" {
		note = "run summary for " + taskID
	}
	return note, nil
}

func (a *Activities) Rebase(ctx context.Context, in RunInput) (RebaseOutput, error) {
	if a != nil && a.RebaseFn != nil {
		return a.RebaseFn(ctx, in)
	}
	if in.Mode == "conflict" {
		return RebaseOutput{Conflict: true}, nil
	}
	return RebaseOutput{}, nil
}

func (a *Activities) CheckCapacity(ctx context.Context, in CapacityInput) (CapacityOutput, error) {
	if a != nil && a.CapacityFn != nil {
		return a.CapacityFn(ctx, in)
	}
	if ops.SpendStopped() {
		return CapacityOutput{Admit: false, Reason: "kill switch"}, nil
	}
	out := CapacityOutput{Admit: Admit(in.Running, in.OpenPRs)}
	if !out.Admit {
		out.Reason = "concurrency cap"
		return out, nil
	}
	if len(Overlap(in.Files, in.BusyFiles)) > 0 {
		out.Serialize = true
		out.Reason = "file overlap"
	}
	return out, nil
}

func (a *Activities) Escalate(ctx context.Context, in EscalateInput) error {
	if a != nil && a.EscalateFn != nil {
		if err := a.EscalateFn(ctx, in); err != nil {
			return err
		}
	}
	a.note(ctx, StageNote{TaskID: in.TaskID, Stage: "implement", Reason: in.Reason})
	return nil
}

func (a *Activities) RecordPullRequest(ctx context.Context, taskID, url string) error {
	if a != nil && a.PRFn != nil {
		if err := a.PRFn(ctx, taskID, url); err != nil {
			return err
		}
	}
	a.note(ctx, StageNote{TaskID: taskID, Stage: "pr_opened", State: "passed", Output: url})
	return nil
}

func (a *Activities) Notify(ctx context.Context, in NotifyInput) error {
	if a != nil && a.NotifyFn != nil {
		return a.NotifyFn(ctx, in)
	}
	a.notice().Dispatch(ctx, notify.Event{TaskID: in.TaskID, Kind: in.Kind, Body: in.Body})
	return nil
}

func (a *Activities) note(ctx context.Context, note StageNote) {
	if a == nil || a.StageFn == nil || note.TaskID == "" || note.Stage == "" {
		return
	}
	_ = a.StageFn(ctx, note)
}

func (a *Activities) noteRun(ctx context.Context, stage string, in RunInput, out RunOutput, err error, start time.Time) {
	state := "passed"
	reason := out.Summary
	if err != nil {
		state = "failed"
		reason = err.Error()
	} else if !out.OK {
		state = "failed"
	}
	a.note(ctx, StageNote{
		TaskID: in.TaskID, Stage: stage, State: state, Tier: in.Tier,
		Reason: reason, Output: out.Summary, DurationSec: secondsSince(start),
	})
}

func (a *Activities) noteStatus(ctx context.Context, id string, status domain.TaskStatus) {
	switch status {
	case domain.TaskTriaged, domain.TaskQueued:
		a.note(ctx, StageNote{TaskID: id, Stage: "intake", State: "passed"})
	case domain.TaskRunning:
		a.note(ctx, StageNote{TaskID: id, Stage: "implement", State: "running"})
	case domain.TaskAwaitingReview:
		a.note(ctx, StageNote{TaskID: id, Stage: "pr_opened", State: "passed"})
		a.note(ctx, StageNote{TaskID: id, Stage: "waiting", State: "waiting", Reason: "The pull request is open for you to review. You merge it on GitHub."})
	case domain.TaskNeedsHuman:
		a.note(ctx, StageNote{TaskID: id, Stage: "waiting", State: "waiting", Reason: "The factory stopped and is waiting on you."})
	case domain.TaskFailed:
		a.note(ctx, StageNote{TaskID: id, Stage: "implement", State: "failed", Reason: "The run failed."})
	case domain.TaskCancelled:
		a.note(ctx, StageNote{TaskID: id, Stage: "waiting", State: "skipped", Reason: "Cancelled."})
	case domain.TaskSucceeded:
		a.note(ctx, StageNote{TaskID: id, Stage: "waiting", State: "passed"})
	}
}

func (a *Activities) noteGate(ctx context.Context, in GateRecord) {
	switch in.Type {
	case "plan_approval":
		a.note(ctx, StageNote{TaskID: in.TaskID, Stage: "plan", State: "passed", Output: in.Prompt})
		a.note(ctx, StageNote{TaskID: in.TaskID, Stage: "plan_approval", State: "waiting", Reason: "Waiting for you to approve the plan.", Output: in.Prompt})
	case "pr_review":
		a.note(ctx, StageNote{TaskID: in.TaskID, Stage: "pr_opened", State: "passed"})
		a.note(ctx, StageNote{TaskID: in.TaskID, Stage: "waiting", State: "waiting", Reason: "The pull request is open for you to review. You merge it on GitHub.", Output: in.Prompt})
	case "ask_human":
		reason := in.Prompt
		if reason == "" {
			reason = "The factory asked you a question."
		}
		a.note(ctx, StageNote{TaskID: in.TaskID, Stage: "waiting", State: "waiting", Reason: reason, Output: in.Prompt})
	case "budget":
		reason := in.Prompt
		if reason == "" {
			reason = "Spend is over the cap. Approve more, or stop the task."
		}
		a.note(ctx, StageNote{TaskID: in.TaskID, Stage: "waiting", State: "waiting", Reason: reason, Output: in.Prompt})
	case "outcome_review":
		reason := in.Prompt
		if reason == "" {
			reason = "The factory stopped and is waiting on you."
		}
		a.note(ctx, StageNote{TaskID: in.TaskID, Stage: "waiting", State: "waiting", Reason: reason, Output: in.Prompt})
	}
}

func secondsSince(start time.Time) int {
	sec := int(time.Since(start).Round(time.Second).Seconds())
	if sec < 0 {
		return 0
	}
	return sec
}

func (a *Activities) notice() *notify.Service {
	if a != nil && a.Notifier != nil {
		return a.Notifier
	}
	return notify.Disabled()
}

func (a *Activities) OpenPullRequest(ctx context.Context, in PRInput) (PROutput, error) {
	host := CodeHost(UnconfiguredCodeHost{})
	if a != nil && a.Host != nil {
		host = a.Host
	}
	body := in.Body
	if body == "" {
		body = "Opened by the factory. A human merges this pull request."
	}
	pr, err := host.OpenPullRequest(ctx, PullRequestRequest{
		Owner: in.Owner,
		Repo:  in.Repo,
		Title: in.Task,
		Head:  in.Head,
		Base:  in.Base,
		Body:  body,
	})
	if err != nil {
		return PROutput{}, err
	}
	return PROutput{URL: pr.URL, Number: pr.Number}, nil
}

// ErrHeartbeatLost is returned when a run stops heartbeating.
var ErrHeartbeatLost = errors.New("heartbeat lost")

// FakeImplement preserves the M1 outcome hook.
func (a *Activities) FakeImplement(ctx context.Context, taskID string) (string, error) {
	_ = ctx
	_ = a
	if len(taskID) >= 5 && taskID[len(taskID)-5:] == "human" {
		return string(domain.TaskNeedsHuman), nil
	}
	return string(domain.TaskSucceeded), nil
}
