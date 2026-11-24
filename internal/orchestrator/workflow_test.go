package orchestrator_test

import (
	"testing"

	"github.com/chris-pasquali/engineer-factory/internal/orchestrator"
)

func TestFakeImplementOutcomes(t *testing.T) {
	var a orchestrator.Activities
	got, err := a.FakeImplement(nil, "abc")
	if err != nil || got != "succeeded" {
		t.Fatalf("got %s %v", got, err)
	}
	got, err = a.FakeImplement(nil, "task-human")
	if err != nil || got != "needs_human" {
		t.Fatalf("got %s %v", got, err)
	}
}

func TestWorkflowID(t *testing.T) {
	if orchestrator.WorkflowIDForTask("x") != "task-x" {
		t.Fatal("unexpected id")
	}
}
