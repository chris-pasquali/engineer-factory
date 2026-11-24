package orchestrator

import (
	"context"
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
)

const TaskQueue = "factory-task"

// TaskWorkflowInput is passed when starting TaskWorkflow.
type TaskWorkflowInput struct {
	TaskID string `json:"task_id"`
}

// TaskWorkflow is the M1 stub: received → triaged → queued → running → succeeded|needs_human.
func TaskWorkflow(ctx workflow.Context, in TaskWorkflowInput) (string, error) {
	logger := workflow.GetLogger(ctx)
	logger.Info("TaskWorkflow started", "task_id", in.TaskID)

	ao := workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			MaximumAttempts: 3,
		},
	}
	ctx = workflow.WithActivityOptions(ctx, ao)

	var a *Activities
	transitions := []domain.TaskStatus{
		domain.TaskTriaged,
		domain.TaskQueued,
		domain.TaskRunning,
	}
	for _, st := range transitions {
		if err := workflow.ExecuteActivity(ctx, a.TransitionTask, in.TaskID, string(st)).Get(ctx, nil); err != nil {
			return "", err
		}
	}

	var outcome string
	if err := workflow.ExecuteActivity(ctx, a.FakeImplement, in.TaskID).Get(ctx, &outcome); err != nil {
		return "", err
	}

	final := domain.TaskSucceeded
	if outcome == "needs_human" {
		final = domain.TaskNeedsHuman
	}
	if err := workflow.ExecuteActivity(ctx, a.TransitionTask, in.TaskID, string(final)).Get(ctx, nil); err != nil {
		return "", err
	}
	return string(final), nil
}

// Activities holds Temporal activities.
type Activities struct {
	TransitionFn func(ctx context.Context, taskID, status string) error
}

func (a *Activities) TransitionTask(ctx context.Context, taskID, status string) error {
	if a != nil && a.TransitionFn != nil {
		return a.TransitionFn(ctx, taskID, status)
	}
	return nil
}

func (a *Activities) FakeImplement(ctx context.Context, taskID string) (string, error) {
	_ = ctx
	if len(taskID) >= 5 && taskID[len(taskID)-5:] == "human" {
		return "needs_human", nil
	}
	return "succeeded", nil
}

// WorkflowStarter starts TaskWorkflow instances.
type WorkflowStarter interface {
	StartTaskWorkflow(ctx context.Context, taskID string) (workflowID string, err error)
}

// WorkflowIDForTask returns the Temporal workflow id for a task.
func WorkflowIDForTask(taskID string) string {
	return fmt.Sprintf("task-%s", taskID)
}
