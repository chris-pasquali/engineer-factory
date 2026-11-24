package orchestrator

import (
	"context"
	"errors"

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
		return a.TransitionFn(ctx, id, status)
	}
	return nil
}

func (a *Activities) RecordGate(ctx context.Context, in GateRecord) error {
	if a != nil && a.GateFn != nil {
		return a.GateFn(ctx, in)
	}
	return nil
}

func (a *Activities) Route(ctx context.Context, in router.Request) (router.Decision, error) {
	if a != nil && a.RouteFn != nil {
		return a.RouteFn(ctx, in)
	}
	return router.Decide(in)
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
	if a != nil && a.ImplementFn != nil {
		return a.ImplementFn(ctx, in)
	}
	_ = ctx
	if in.Mode == "block" {
		return RunOutput{}, ErrHeartbeatLost
	}
	if in.Mode == "fail" {
		return RunOutput{OK: false, Summary: "implement failed"}, nil
	}
	if in.Mode == "ask" {
		return RunOutput{OK: false, NeedsInput: true, Summary: "need a decision"}, nil
	}
	if in.Mode == "budget" {
		return RunOutput{OK: false, BudgetExceeded: true, Summary: "hard budget stop"}, nil
	}
	return RunOutput{OK: true, Summary: "implemented"}, nil
}

func (a *Activities) VerifyPipeline(ctx context.Context, in verify.Input) (verify.Report, error) {
	if a != nil && a.PipeFn != nil {
		return a.PipeFn(ctx, in)
	}
	return verify.Run(in), nil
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
	if a != nil && a.FixFn != nil {
		return a.FixFn(ctx, in)
	}
	return RunOutput{OK: true, Summary: "fixer applied"}, nil
}

func (a *Activities) Review(ctx context.Context, taskID string) error {
	_ = ctx
	_ = taskID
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
		return a.EscalateFn(ctx, in)
	}
	return nil
}

func (a *Activities) RecordPullRequest(ctx context.Context, taskID, url string) error {
	if a != nil && a.PRFn != nil {
		return a.PRFn(ctx, taskID, url)
	}
	return nil
}

func (a *Activities) Notify(ctx context.Context, in NotifyInput) error {
	if a != nil && a.NotifyFn != nil {
		return a.NotifyFn(ctx, in)
	}
	a.notice().Dispatch(ctx, notify.Event{TaskID: in.TaskID, Kind: in.Kind, Body: in.Body})
	return nil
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
