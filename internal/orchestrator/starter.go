package orchestrator

import (
	"context"
	"fmt"

	"go.temporal.io/sdk/client"
)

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

// MemoryStarter records starts without Temporal (unit tests / migrate-only).
type MemoryStarter struct {
	Started []string
}

func (m *MemoryStarter) StartTaskWorkflow(ctx context.Context, taskID string) (string, error) {
	_ = ctx
	id := WorkflowIDForTask(taskID)
	m.Started = append(m.Started, id)
	return id, nil
}
