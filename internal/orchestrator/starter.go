package orchestrator

import (
	"context"
	"fmt"
	"strings"

	"go.temporal.io/sdk/client"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
)

// WorkflowStarter starts TaskWorkflow instances.
type WorkflowStarter interface {
	StartTaskWorkflow(ctx context.Context, taskID string) (workflowID string, err error)
}

// WorkflowSignals delivers human decisions into a running task workflow.
type WorkflowSignals interface {
	SignalGate(ctx context.Context, taskID, gateType, decision string) error
	SignalCancel(ctx context.Context, taskID, reason string) error
}

// InputFromTask fills the workflow input from a stored task.
func InputFromTask(t domain.Task) TaskWorkflowInput {
	in := TaskWorkflowInput{TaskID: t.ID, Title: t.Title, Body: t.Body, Base: "main", Workflow: "standard"}
	if t.BudgetCapUSD != nil {
		in.BudgetCapUSD = *t.BudgetCapUSD
	}
	if t.BaseBranch != nil && *t.BaseBranch != "" {
		in.Base = *t.BaseBranch
	}
	if t.Type == "plan-then-execute" {
		in.Workflow = "plan-then-execute"
	}
	if t.RepoFullName != nil {
		in.Repo = *t.RepoFullName
		parts := strings.SplitN(*t.RepoFullName, "/", 2)
		if len(parts) == 2 {
			in.Owner, in.RepoName = parts[0], parts[1]
		}
	}
	return in
}

// StartForTask starts the durable workflow, including repo fields when the starter supports them.
func StartForTask(ctx context.Context, starter WorkflowStarter, t domain.Task) (string, error) {
	if starter == nil {
		return "", fmt.Errorf("workflow starter is nil")
	}
	if rich, ok := starter.(interface {
		StartTask(context.Context, TaskWorkflowInput) (string, error)
	}); ok {
		return rich.StartTask(ctx, InputFromTask(t))
	}
	return starter.StartTaskWorkflow(ctx, t.ID)
}

// ClientStarter starts TaskWorkflow using the Temporal SDK client.
type ClientStarter struct {
	Client    client.Client
	TaskQueue string
}

func (s *ClientStarter) StartTaskWorkflow(ctx context.Context, taskID string) (string, error) {
	if s.Client == nil {
		return "", fmt.Errorf("temporal client is nil")
	}
	tq := s.TaskQueue
	if tq == "" {
		tq = TaskQueue
	}
	wfID := WorkflowIDForTask(taskID)
	_, err := s.Client.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID:        wfID,
		TaskQueue: tq,
	}, TaskWorkflow, TaskWorkflowInput{TaskID: taskID})
	if err != nil {
		return "", err
	}
	return wfID, nil
}

func (s *ClientStarter) StartTask(ctx context.Context, in TaskWorkflowInput) (string, error) {
	if s.Client == nil {
		return "", fmt.Errorf("temporal client is nil")
	}
	tq := s.TaskQueue
	if tq == "" {
		tq = TaskQueue
	}
	wfID := WorkflowIDForTask(in.TaskID)
	_, err := s.Client.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID:        wfID,
		TaskQueue: tq,
	}, TaskWorkflow, in)
	if err != nil {
		return "", err
	}
	return wfID, nil
}

func (s *ClientStarter) SignalGate(ctx context.Context, taskID, gateType, decision string) error {
	if s.Client == nil {
		return fmt.Errorf("temporal client is nil")
	}
	return s.Client.SignalWorkflow(ctx, WorkflowIDForTask(taskID), "", SignalGate, GateDecision{Type: gateType, Decision: decision})
}

func (s *ClientStarter) SignalCancel(ctx context.Context, taskID, reason string) error {
	if s.Client == nil {
		return fmt.Errorf("temporal client is nil")
	}
	return s.Client.SignalWorkflow(ctx, WorkflowIDForTask(taskID), "", SignalCancel, reason)
}

// MemoryStarter records starts without Temporal (unit tests / migrate-only).
type MemoryStarter struct {
	Started []string
	Signals []string
}

func (m *MemoryStarter) StartTaskWorkflow(ctx context.Context, taskID string) (string, error) {
	_ = ctx
	id := WorkflowIDForTask(taskID)
	m.Started = append(m.Started, id)
	return id, nil
}

func (m *MemoryStarter) StartTask(ctx context.Context, in TaskWorkflowInput) (string, error) {
	return m.StartTaskWorkflow(ctx, in.TaskID)
}

func (m *MemoryStarter) SignalGate(_ context.Context, taskID, gateType, decision string) error {
	m.Signals = append(m.Signals, "gate:"+taskID+":"+gateType+":"+decision)
	return nil
}

func (m *MemoryStarter) SignalCancel(_ context.Context, taskID, reason string) error {
	m.Signals = append(m.Signals, "cancel:"+taskID+":"+reason)
	return nil
}
