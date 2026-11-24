package orchestrator

import (
	"strings"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
	"github.com/chris-pasquali/engineer-factory/internal/router"
	"github.com/chris-pasquali/engineer-factory/internal/verify"
)

// TaskWorkflowInput starts one durable workflow for one task.
type TaskWorkflowInput struct {
	TaskID         string
	Repo           string
	Owner          string
	RepoName       string
	Workflow       string
	Base           string
	Head           string
	Mode           string
	Files          []string
	BusyFiles      []string
	Running        int
	OpenPRs        int
	Title          string
	Body           string
	Classification string
	BudgetCapUSD   float64
	Labels         []string
	Diff           string
}

// TaskWorkflowResult is the terminal view. Merged is always false.
type TaskWorkflowResult struct {
	Status   domain.TaskStatus
	PRURL    string
	Merged   bool
	Reason   string
	Notified []string
}

// GateDecision is the human signal for a gate.
type GateDecision struct {
	Type     string
	Decision string
}

// TaskWorkflow runs classify → route → implement → verify → review → open PR → pr_review.
// It never merges.
func TaskWorkflow(ctx workflow.Context, in TaskWorkflowInput) (TaskWorkflowResult, error) {
	logger := workflow.GetLogger(ctx)
	ao := workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 3},
	}
	ctx = workflow.WithActivityOptions(ctx, ao)
	var a *Activities
	res := TaskWorkflowResult{}
	if in.Base == "" {
		in.Base = "main"
	}
	if in.Head == "" {
		in.Head = "factory/" + in.TaskID + "-r1"
	}
	if in.Workflow == "" {
		in.Workflow = "standard"
	}

	cancelCh := workflow.GetSignalChannel(ctx, SignalCancel)
	if cancelled(ctx, cancelCh) {
		return finish(ctx, a, in.TaskID, domain.TaskCancelled, "cancelled")
	}

	if err := workflow.ExecuteActivity(ctx, a.TransitionTask, in.TaskID, domain.TaskTriaged).Get(ctx, nil); err != nil {
		return res, err
	}
	var decision router.Decision
	if err := workflow.ExecuteActivity(ctx, a.Route, router.Request{
		TaskID: in.TaskID, Title: in.Title, Body: in.Body, Repo: in.Repo,
		Classification: in.Classification, Labels: in.Labels, Paths: in.Files,
		BudgetCapUSD: in.BudgetCapUSD, Role: "implementer",
	}).Get(ctx, &decision); err != nil {
		return res, err
	}
	logger.Info("routed", "task", in.TaskID, "tier", decision.Tier, "rule", decision.Rule)
	if decision.Rejected {
		if strings.Contains(decision.Reason, "cap") || strings.Contains(decision.Reason, "budget") {
			out, stop, err := budgetGate(ctx, a, cancelCh, in.TaskID, decision.Reason, &res)
			if err != nil || stop {
				return out, err
			}
		}
		return needsHuman(ctx, a, in.TaskID, decision.Reason, &res)
	}
	if decision.Workflow != "" && (in.Workflow == "" || in.Workflow == "standard") {
		in.Workflow = decision.Workflow
	}
	if decision.NeedsPlan && in.Workflow == "standard" {
		in.Workflow = "plan-then-execute"
	}

	tpl, err := LoadTemplate(in.Workflow)
	if err != nil {
		return needsHuman(ctx, a, in.TaskID, err.Error(), &res)
	}

	if tpl.HasGate("plan_approval") {
		dec, why := waitGate(ctx, cancelCh, in.TaskID, "plan_approval", GateSLA, &res)
		if why == "cancelled" {
			return finish(ctx, a, in.TaskID, domain.TaskCancelled, "cancelled")
		}
		if why != "" || dec.Decision != "approved" {
			return needsHuman(ctx, a, in.TaskID, "plan_approval: "+whyOr(why, dec.Decision), &res)
		}
	}

	if err := workflow.ExecuteActivity(ctx, a.TransitionTask, in.TaskID, domain.TaskQueued).Get(ctx, nil); err != nil {
		return res, err
	}
	var cap CapacityOutput
	if err := workflow.ExecuteActivity(ctx, a.CheckCapacity, CapacityInput{
		Repo: in.Repo, Running: in.Running, OpenPRs: in.OpenPRs, Files: in.Files, BusyFiles: in.BusyFiles,
	}).Get(ctx, &cap); err != nil {
		return res, err
	}
	if !cap.Admit {
		return needsHuman(ctx, a, in.TaskID, "queued past capacity: "+cap.Reason, &res)
	}
	if cap.Serialize {
		_ = workflow.ExecuteActivity(ctx, a.Notify, NotifyInput{TaskID: in.TaskID, Kind: "serialize", Body: cap.Reason}).Get(ctx, nil)
		res.Notified = append(res.Notified, "serialize")
	}

	if err := workflow.ExecuteActivity(ctx, a.TransitionTask, in.TaskID, domain.TaskRunning).Get(ctx, nil); err != nil {
		return res, err
	}

	rung := decision.Tier
	var impl RunOutput
	for attempt := 0; attempt < 4; attempt++ {
		mode := in.Mode
		if attempt > 0 {
			mode = ""
		}
		impl, err = runRole(ctx, a.Implement, RunInput{TaskID: in.TaskID, Role: "implementer", Mode: mode, Files: in.Files, Tier: rung})
		if err != nil {
			_ = workflow.ExecuteActivity(ctx, a.Escalate, EscalateInput{TaskID: in.TaskID, Reason: err.Error()}).Get(ctx, nil)
			res.Notified = append(res.Notified, "escalate")
			return needsHuman(ctx, a, in.TaskID, "implement stuck: "+err.Error(), &res)
		}
		if impl.BudgetExceeded {
			out, stop, err := budgetGate(ctx, a, cancelCh, in.TaskID, impl.Summary, &res)
			if err != nil || stop {
				return out, err
			}
			impl.OK = true
			break
		}
		if impl.OK {
			break
		}
		if impl.NeedsInput {
			break
		}
		next, human := router.Climb(decision.Ladder, rung)
		_ = workflow.ExecuteActivity(ctx, a.Escalate, EscalateInput{TaskID: in.TaskID, Reason: impl.Summary + " → " + next}).Get(ctx, nil)
		res.Notified = append(res.Notified, "escalate")
		if human {
			return needsHuman(ctx, a, in.TaskID, "escalated to human from "+rung, &res)
		}
		rung = next
		if attempt == 3 {
			return needsHuman(ctx, a, in.TaskID, "implement failed after ladder", &res)
		}
	}
	if impl.NeedsInput {
		dec, why := waitGate(ctx, cancelCh, in.TaskID, "ask_human", AskHumanSLA, &res)
		if why == "cancelled" {
			return finish(ctx, a, in.TaskID, domain.TaskCancelled, "cancelled")
		}
		if why != "" || dec.Decision != "approved" {
			return needsHuman(ctx, a, in.TaskID, "ask_human: "+whyOr(why, dec.Decision), &res)
		}
	}
	var rebase RebaseOutput
	if err := workflow.ExecuteActivity(ctx, a.Rebase, RunInput{TaskID: in.TaskID, Mode: in.Mode, Files: in.Files}).Get(ctx, &rebase); err != nil {
		return res, err
	}
	if rebase.Conflict {
		_, _ = runRole(ctx, a.Fix, RunInput{TaskID: in.TaskID, Role: "fixer", Mode: in.Mode})
		if err := workflow.ExecuteActivity(ctx, a.Rebase, RunInput{TaskID: in.TaskID, Files: in.Files}).Get(ctx, &rebase); err != nil {
			return res, err
		}
		if rebase.Conflict {
			return needsHuman(ctx, a, in.TaskID, "rebase conflict", &res)
		}
	}

	var report verify.Report
	if err := workflow.ExecuteActivity(ctx, a.VerifyPipeline, verify.Input{TaskID: in.TaskID, Diff: in.Diff, Mode: in.Mode, Paths: in.Files}).Get(ctx, &report); err != nil {
		return res, err
	}
	fixes := 0
	for !report.OK && report.FixerEligible && fixes < report.MaxFixRounds {
		if _, err := runRole(ctx, a.Fix, RunInput{TaskID: in.TaskID, Role: "fixer", Mode: in.Mode}); err != nil {
			return needsHuman(ctx, a, in.TaskID, "fixer stuck", &res)
		}
		fixes++
		if err := workflow.ExecuteActivity(ctx, a.VerifyPipeline, verify.Input{TaskID: in.TaskID, Diff: in.Diff, Mode: in.Mode, Attempt: fixes, Paths: in.Files}).Get(ctx, &report); err != nil {
			return res, err
		}
	}
	_ = workflow.ExecuteActivity(ctx, a.RecordFindings, in.TaskID, report).Get(ctx, nil)
	if report.Blocked || !report.OK {
		return needsHuman(ctx, a, in.TaskID, report.Summary, &res)
	}

	_ = workflow.ExecuteActivity(ctx, a.Review, in.TaskID).Get(ctx, nil)
	var summary string
	_ = workflow.ExecuteActivity(ctx, a.Summarize, in.TaskID, impl.Summary+"\n"+verify.Body(in.TaskID, report)).Get(ctx, &summary)

	if !tpl.HasGate("pr_review") {
		return needsHuman(ctx, a, in.TaskID, "pr_review missing", &res)
	}
	var pr PROutput
	if err := workflow.ExecuteActivity(ctx, a.OpenPullRequest, PRInput{
		Owner: in.Owner, Repo: in.RepoName, Task: in.TaskID, Head: in.Head, Base: in.Base,
		Body: verify.Body(in.TaskID, report), Risk: report.Risk,
	}).Get(ctx, &pr); err != nil {
		return needsHuman(ctx, a, in.TaskID, "open pull request: "+err.Error(), &res)
	}
	res.PRURL = pr.URL
	_ = workflow.ExecuteActivity(ctx, a.RecordPullRequest, in.TaskID, pr.URL).Get(ctx, nil)
	if err := workflow.ExecuteActivity(ctx, a.TransitionTask, in.TaskID, domain.TaskAwaitingReview).Get(ctx, nil); err != nil {
		return res, err
	}
	_ = workflow.ExecuteActivity(ctx, a.RecordGate, GateRecord{TaskID: in.TaskID, Type: "pr_review", Prompt: summary}).Get(ctx, nil)
	_ = workflow.ExecuteActivity(ctx, a.Notify, NotifyInput{TaskID: in.TaskID, Kind: "pr_ready", Body: pr.URL}).Get(ctx, nil)

	dec, why := waitPRReview(ctx, cancelCh, &res)
	if why == "cancelled" {
		return finish(ctx, a, in.TaskID, domain.TaskCancelled, "cancelled")
	}
	if why != "" || dec.Decision != "approved" {
		return needsHuman(ctx, a, in.TaskID, "pr_review: "+whyOr(why, dec.Decision), &res)
	}
	res.Status = domain.TaskAwaitingReview
	res.Merged = false
	res.Reason = "pull request open; a human merges it"
	return res, nil
}

func budgetGate(ctx workflow.Context, a *Activities, cancelCh workflow.ReceiveChannel, taskID, reason string, res *TaskWorkflowResult) (TaskWorkflowResult, bool, error) {
	var sent string
	_ = workflow.ExecuteActivity(ctx, a.NotifyBudget, NotifyInput{TaskID: taskID, Kind: "budget-email", Body: reason}).Get(ctx, &sent)
	if sent == "sent" {
		res.Notified = append(res.Notified, "budget-email")
	} else {
		res.Notified = append(res.Notified, "budget-email-unsent")
	}
	dec, why := waitGate(ctx, cancelCh, taskID, "budget", GateSLA, res)
	if why == "cancelled" {
		out, err := finish(ctx, a, taskID, domain.TaskCancelled, "cancelled")
		return out, true, err
	}
	if why != "" || dec.Decision != "approved" {
		out, err := needsHuman(ctx, a, taskID, "budget: "+whyOr(why, dec.Decision), res)
		return out, true, err
	}
	return *res, false, nil
}

func needsHuman(ctx workflow.Context, a *Activities, taskID, reason string, res *TaskWorkflowResult) (TaskWorkflowResult, error) {
	_ = workflow.ExecuteActivity(ctx, a.TransitionTask, taskID, domain.TaskNeedsHuman).Get(ctx, nil)
	_ = workflow.ExecuteActivity(ctx, a.RecordGate, GateRecord{TaskID: taskID, Type: "outcome_review", Prompt: reason}).Get(ctx, nil)
	_ = workflow.ExecuteActivity(ctx, a.Notify, NotifyInput{TaskID: taskID, Kind: "needs_human", Body: reason}).Get(ctx, nil)
	if res == nil {
		res = &TaskWorkflowResult{}
	}
	res.Status = domain.TaskNeedsHuman
	res.Reason = reason
	res.Merged = false
	return *res, nil
}

func finish(ctx workflow.Context, a *Activities, taskID string, status domain.TaskStatus, reason string) (TaskWorkflowResult, error) {
	_ = workflow.ExecuteActivity(ctx, a.TransitionTask, taskID, status).Get(ctx, nil)
	return TaskWorkflowResult{Status: status, Reason: reason, Merged: false}, nil
}

func whyOr(why, decision string) string {
	if why != "" {
		return why
	}
	if decision == "" {
		return "unanswered"
	}
	return decision
}

func cancelled(ctx workflow.Context, ch workflow.ReceiveChannel) bool {
	var msg string
	return ch.ReceiveAsync(&msg)
}

func runRole(ctx workflow.Context, activity any, in RunInput) (RunOutput, error) {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 15 * time.Minute,
		HeartbeatTimeout:    HeartbeatTimeout,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 1},
	})
	timerCtx, cancelTimer := workflow.WithCancel(ctx)
	defer cancelTimer()
	actCtx, cancelAct := workflow.WithCancel(ctx)
	defer cancelAct()
	fut := workflow.ExecuteActivity(actCtx, activity, in)
	timer := workflow.NewTimer(timerCtx, HeartbeatTimeout)
	sel := workflow.NewSelector(ctx)
	var out RunOutput
	var actErr error
	done := false
	lost := false
	sel.AddFuture(fut, func(f workflow.Future) {
		actErr = f.Get(ctx, &out)
		done = true
	})
	sel.AddFuture(timer, func(f workflow.Future) {
		_ = f.Get(ctx, nil)
		lost = true
	})
	sel.Select(ctx)
	if done {
		return out, actErr
	}
	cancelAct()
	_ = fut.Get(ctx, &out)
	if lost {
		return RunOutput{}, ErrHeartbeatLost
	}
	return out, actErr
}

func waitGate(ctx workflow.Context, cancelCh workflow.ReceiveChannel, taskID, gate string, sla time.Duration, res *TaskWorkflowResult) (GateDecision, string) {
	var a *Activities
	_ = workflow.ExecuteActivity(ctx, a.RecordGate, GateRecord{TaskID: taskID, Type: gate}).Get(ctx, nil)
	_ = workflow.ExecuteActivity(ctx, a.Notify, NotifyInput{TaskID: taskID, Kind: gate, Body: "waiting"}).Get(ctx, nil)
	ch := workflow.GetSignalChannel(ctx, SignalGate)
	timerCtx, cancel := workflow.WithCancel(ctx)
	defer cancel()
	timer := workflow.NewTimer(timerCtx, sla)
	sel := workflow.NewSelector(ctx)
	var dec GateDecision
	got := false
	timedOut := false
	wasCancelled := false
	sel.AddReceive(ch, func(c workflow.ReceiveChannel, more bool) {
		c.Receive(ctx, &dec)
		got = true
	})
	sel.AddReceive(cancelCh, func(c workflow.ReceiveChannel, more bool) {
		var msg string
		c.Receive(ctx, &msg)
		wasCancelled = true
	})
	sel.AddFuture(timer, func(f workflow.Future) {
		_ = f.Get(ctx, nil)
		timedOut = true
	})
	sel.Select(ctx)
	if wasCancelled {
		return GateDecision{}, "cancelled"
	}
	if timedOut {
		_ = workflow.ExecuteActivity(ctx, a.Notify, NotifyInput{TaskID: gate, Kind: "sla", Body: gate + " exceeded " + sla.String()}).Get(ctx, nil)
		if res != nil {
			res.Notified = append(res.Notified, gate+"-sla")
		}
		return GateDecision{}, "sla"
	}
	if got && dec.Type != "" && dec.Type != gate {
		return waitGate(ctx, cancelCh, taskID, gate, sla, res)
	}
	return dec, ""
}

func waitPRReview(ctx workflow.Context, cancelCh workflow.ReceiveChannel, res *TaskWorkflowResult) (GateDecision, string) {
	var a *Activities
	ch := workflow.GetSignalChannel(ctx, SignalGate)
	start := workflow.Now(ctx)
	notifiedGate := false
	reminded := false
	for {
		wait := GateSLA
		if notifiedGate && !reminded {
			elapsed := workflow.Now(ctx).Sub(start)
			remain := PRReminder - elapsed
			if remain < 0 {
				remain = time.Millisecond
			}
			wait = remain
		}
		timerCtx, cancel := workflow.WithCancel(ctx)
		timer := workflow.NewTimer(timerCtx, wait)
		sel := workflow.NewSelector(ctx)
		var dec GateDecision
		got := false
		timedOut := false
		wasCancelled := false
		sel.AddReceive(ch, func(c workflow.ReceiveChannel, more bool) {
			c.Receive(ctx, &dec)
			got = true
		})
		sel.AddReceive(cancelCh, func(c workflow.ReceiveChannel, more bool) {
			var msg string
			c.Receive(ctx, &msg)
			wasCancelled = true
		})
		sel.AddFuture(timer, func(f workflow.Future) {
			_ = f.Get(ctx, nil)
			timedOut = true
		})
		sel.Select(ctx)
		cancel()
		if wasCancelled {
			return GateDecision{}, "cancelled"
		}
		if got {
			if dec.Type != "" && dec.Type != "pr_review" {
				continue
			}
			return dec, ""
		}
		if !timedOut {
			continue
		}
		if !notifiedGate {
			_ = workflow.ExecuteActivity(ctx, a.Notify, NotifyInput{Kind: "gate-sla", Body: "pr_review open for 4h"}).Get(ctx, nil)
			if res != nil {
				res.Notified = append(res.Notified, "pr_review-sla")
			}
			notifiedGate = true
			continue
		}
		if !reminded {
			_ = workflow.ExecuteActivity(ctx, a.Notify, NotifyInput{Kind: "pr-reminder", Body: "pull request still open after 2 days"}).Get(ctx, nil)
			if res != nil {
				res.Notified = append(res.Notified, "pr-reminder")
			}
			reminded = true
		}
		continue
	}
}
