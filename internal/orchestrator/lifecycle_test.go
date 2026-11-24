package orchestrator_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
	"github.com/chris-pasquali/engineer-factory/internal/orchestrator"
	"github.com/chris-pasquali/engineer-factory/internal/verify"
	"go.temporal.io/sdk/testsuite"
)

func exec(t *testing.T, in orchestrator.TaskWorkflowInput, acts *orchestrator.Activities, signal func(env *testsuite.TestWorkflowEnvironment)) orchestrator.TaskWorkflowResult {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflow(orchestrator.TaskWorkflow)
	env.RegisterActivity(acts)
	if signal != nil {
		signal(env)
	}
	env.ExecuteWorkflow(orchestrator.TaskWorkflow, in)
	if !env.IsWorkflowCompleted() {
		t.Fatal("workflow did not complete")
	}
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	var res orchestrator.TaskWorkflowResult
	if err := env.GetWorkflowResult(&res); err != nil {
		t.Fatal(err)
	}
	if res.Merged {
		t.Fatal("factory merged a pull request")
	}
	return res
}

func approvePR(env *testsuite.TestWorkflowEnvironment, after time.Duration) {
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(orchestrator.SignalGate, orchestrator.GateDecision{Type: "pr_review", Decision: "approved"})
	}, after)
}

func TestWorkflowOpensPRAndDoesNotMerge(t *testing.T) {
	host := &orchestrator.FakeCodeHost{URL: "https://github.com/acme/pilot/pull/4"}
	res := exec(t, orchestrator.TaskWorkflowInput{TaskID: "task-1", Owner: "acme", RepoName: "pilot"}, &orchestrator.Activities{Host: host}, func(env *testsuite.TestWorkflowEnvironment) {
		approvePR(env, time.Second)
	})
	if res.Status != domain.TaskAwaitingReview || res.PRURL != host.URL {
		t.Fatalf("%+v", res)
	}
	if len(host.Opened) != 1 || host.Opened[0].Head != "factory/task-1-r1" {
		t.Fatalf("%+v", host.Opened)
	}
}

func TestPlanGateAndCancel(t *testing.T) {
	host := &orchestrator.FakeCodeHost{}
	res := exec(t, orchestrator.TaskWorkflowInput{TaskID: "task-2", Workflow: "plan-then-execute"}, &orchestrator.Activities{Host: host}, func(env *testsuite.TestWorkflowEnvironment) {
		env.RegisterDelayedCallback(func() {
			env.SignalWorkflow(orchestrator.SignalCancel, "stop")
		}, time.Second)
	})
	if res.Status != domain.TaskCancelled {
		t.Fatalf("%+v", res)
	}
	if len(host.Opened) != 0 {
		t.Fatal("opened a PR after cancel")
	}
}

func TestAskHumanSLAMovesToNeedsHuman(t *testing.T) {
	res := exec(t, orchestrator.TaskWorkflowInput{TaskID: "task-3", Mode: "ask"}, &orchestrator.Activities{Host: &orchestrator.FakeCodeHost{}}, nil)
	if res.Status != domain.TaskNeedsHuman {
		t.Fatalf("%+v", res)
	}
	found := false
	for _, n := range res.Notified {
		if n == "ask_human-sla" {
			found = true
		}
	}
	if !found {
		t.Fatalf("notify %v", res.Notified)
	}
}

func TestBudgetGateRejects(t *testing.T) {
	res := exec(t, orchestrator.TaskWorkflowInput{TaskID: "task-4", Mode: "budget"}, &orchestrator.Activities{Host: &orchestrator.FakeCodeHost{}}, func(env *testsuite.TestWorkflowEnvironment) {
		env.RegisterDelayedCallback(func() {
			env.SignalWorkflow(orchestrator.SignalGate, orchestrator.GateDecision{Type: "budget", Decision: "rejected"})
		}, time.Second)
	})
	if res.Status != domain.TaskNeedsHuman {
		t.Fatalf("%+v", res)
	}
}

func TestImplementRetryThenPR(t *testing.T) {
	host := &orchestrator.FakeCodeHost{}
	var escalated int
	res := exec(t, orchestrator.TaskWorkflowInput{TaskID: "task-5", Mode: "fail"}, &orchestrator.Activities{
		Host: host,
		ImplementFn: func(ctx context.Context, in orchestrator.RunInput) (orchestrator.RunOutput, error) {
			_ = ctx
			if in.Mode == "fail" {
				return orchestrator.RunOutput{OK: false, Summary: "red"}, nil
			}
			return orchestrator.RunOutput{OK: true, Summary: "green"}, nil
		},
		EscalateFn: func(ctx context.Context, in orchestrator.EscalateInput) error {
			_ = ctx
			escalated++
			return nil
		},
	}, func(env *testsuite.TestWorkflowEnvironment) {
		approvePR(env, time.Second)
	})
	if res.Status != domain.TaskAwaitingReview || escalated == 0 || len(host.Opened) != 1 {
		t.Fatalf("status %s escalated %d opened %d", res.Status, escalated, len(host.Opened))
	}
}

func TestHeartbeatStuckNeedsHuman(t *testing.T) {
	res := exec(t, orchestrator.TaskWorkflowInput{TaskID: "task-6", Mode: "block"}, &orchestrator.Activities{Host: &orchestrator.FakeCodeHost{}}, nil)
	if res.Status != domain.TaskNeedsHuman {
		t.Fatalf("%+v", res)
	}
}

func TestPRReviewSLAAndReminder(t *testing.T) {
	host := &orchestrator.FakeCodeHost{}
	res := exec(t, orchestrator.TaskWorkflowInput{TaskID: "task-7"}, &orchestrator.Activities{Host: host}, func(env *testsuite.TestWorkflowEnvironment) {
		approvePR(env, 49*time.Hour)
	})
	if res.Status != domain.TaskAwaitingReview || host.Opened == nil {
		t.Fatalf("%+v opened %d", res, len(host.Opened))
	}
	var sawSLA, sawReminder bool
	for _, n := range res.Notified {
		if n == "pr_review-sla" {
			sawSLA = true
		}
		if n == "pr-reminder" {
			sawReminder = true
		}
	}
	if !sawSLA || !sawReminder {
		t.Fatalf("notified %v", res.Notified)
	}
}

func TestCapacityAndMissingHost(t *testing.T) {
	res := exec(t, orchestrator.TaskWorkflowInput{TaskID: "task-8", Running: 3}, &orchestrator.Activities{}, nil)
	if res.Status != domain.TaskNeedsHuman {
		t.Fatalf("%+v", res)
	}
	res = exec(t, orchestrator.TaskWorkflowInput{TaskID: "task-9"}, &orchestrator.Activities{}, func(env *testsuite.TestWorkflowEnvironment) {
		approvePR(env, time.Hour)
	})
	if res.Status != domain.TaskNeedsHuman || res.PRURL != "" {
		t.Fatalf("%+v", res)
	}
}

func TestRestrictedRepoDoesNotOpenPR(t *testing.T) {
	host := &orchestrator.FakeCodeHost{}
	res := exec(t, orchestrator.TaskWorkflowInput{TaskID: "task-r", Title: "Fix the auth check", Classification: "restricted"}, &orchestrator.Activities{Host: host}, nil)
	if res.Status != domain.TaskNeedsHuman || len(host.Opened) != 0 {
		t.Fatalf("%+v opened %d", res, len(host.Opened))
	}
}

func TestBudgetCapEmailsAndGates(t *testing.T) {
	var mailed int
	res := exec(t, orchestrator.TaskWorkflowInput{TaskID: "task-b", Title: "Fix the auth check", BudgetCapUSD: 0.01}, &orchestrator.Activities{
		Host: &orchestrator.FakeCodeHost{},
		MailFn: func(ctx context.Context, in orchestrator.NotifyInput) error {
			_ = ctx
			if in.Kind != "budget-email" {
				t.Fatalf("kind %s", in.Kind)
			}
			mailed++
			return nil
		},
	}, nil)
	if res.Status != domain.TaskNeedsHuman || mailed != 1 {
		t.Fatalf("%+v mailed %d", res, mailed)
	}
	found := false
	for _, n := range res.Notified {
		if n == "budget-email" {
			found = true
		}
	}
	if !found {
		t.Fatalf("notified %v", res.Notified)
	}
}

func TestSecretBlocksPullRequest(t *testing.T) {
	host := &orchestrator.FakeCodeHost{}
	var stored int
	res := exec(t, orchestrator.TaskWorkflowInput{TaskID: "task-sec", Title: "Fix the auth check", Diff: "AKIAIOSFODNN7EXAMPLE"}, &orchestrator.Activities{
		Host: host,
		FindingFn: func(ctx context.Context, taskID string, body []byte) (string, error) {
			_ = ctx
			_ = taskID
			if !strings.Contains(string(body), "gitleaks") {
				t.Fatalf("artifact %s", body)
			}
			stored++
			return "memory://findings/" + taskID, nil
		},
	}, nil)
	if res.Status != domain.TaskNeedsHuman || len(host.Opened) != 0 || stored != 1 {
		t.Fatalf("%+v stored %d opened %d", res, stored, len(host.Opened))
	}
}

func TestSemgrepFlaggedOnPR(t *testing.T) {
	host := &orchestrator.FakeCodeHost{}
	var fixes int
	res := exec(t, orchestrator.TaskWorkflowInput{TaskID: "task-sg", Title: "Fix the auth check", Mode: "semgrep", Owner: "acme", RepoName: "pilot"}, &orchestrator.Activities{
		Host: host,
		FixFn: func(ctx context.Context, in orchestrator.RunInput) (orchestrator.RunOutput, error) {
			_ = ctx
			_ = in
			fixes++
			return orchestrator.RunOutput{OK: true}, nil
		},
	}, func(env *testsuite.TestWorkflowEnvironment) {
		approvePR(env, time.Second)
	})
	if res.Status != domain.TaskAwaitingReview || fixes != 1 || len(host.Opened) != 1 {
		t.Fatalf("%+v fixes %d", res, fixes)
	}
	if !strings.Contains(host.Opened[0].Body, "semgrep") || !strings.Contains(host.Opened[0].Body, "Risk:") {
		t.Fatal(host.Opened[0].Body)
	}
}

func TestCIRedFixerThenNeedsHuman(t *testing.T) {
	host := &orchestrator.FakeCodeHost{}
	var fixes int
	res := exec(t, orchestrator.TaskWorkflowInput{TaskID: "task-ci", Title: "Fix the auth check", Mode: "ci-red"}, &orchestrator.Activities{
		Host: host,
		FixFn: func(ctx context.Context, in orchestrator.RunInput) (orchestrator.RunOutput, error) {
			_ = ctx
			fixes++
			return orchestrator.RunOutput{OK: true}, nil
		},
	}, nil)
	if res.Status != domain.TaskNeedsHuman || fixes != verify.DefaultFixRounds || len(host.Opened) != 0 {
		t.Fatalf("%+v fixes %d opened %d", res, fixes, len(host.Opened))
	}
}

func TestRebaseConflictThenFixer(t *testing.T) {
	var fixes int
	host := &orchestrator.FakeCodeHost{}
	res := exec(t, orchestrator.TaskWorkflowInput{TaskID: "task-10", Mode: "conflict"}, &orchestrator.Activities{
		Host: host,
		FixFn: func(ctx context.Context, in orchestrator.RunInput) (orchestrator.RunOutput, error) {
			_ = ctx
			_ = in
			fixes++
			return orchestrator.RunOutput{OK: true}, nil
		},
	}, func(env *testsuite.TestWorkflowEnvironment) {
		approvePR(env, time.Second)
	})
	if res.Status != domain.TaskAwaitingReview || fixes != 1 {
		t.Fatalf("%+v fixes %d", res, fixes)
	}
}
