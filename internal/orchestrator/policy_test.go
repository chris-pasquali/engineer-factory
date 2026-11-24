package orchestrator_test

import (
	"strings"
	"testing"

	"github.com/chris-pasquali/engineer-factory/internal/orchestrator"
)

func TestAdmitCaps(t *testing.T) {
	if !orchestrator.Admit(2, 9) {
		t.Fatal("expected admit")
	}
	if orchestrator.Admit(3, 0) || orchestrator.Admit(0, 10) {
		t.Fatal("expected queue")
	}
}

func TestOverlapSerializes(t *testing.T) {
	got := orchestrator.Overlap([]string{"a.go", "b.go"}, []string{"b.go", "c.go"})
	if len(got) != 1 || got[0] != "b.go" {
		t.Fatalf("%v", got)
	}
	if len(orchestrator.Overlap([]string{"a.go"}, []string{"c.go"})) != 0 {
		t.Fatal("expected no overlap")
	}
}

func TestShippedWorkflowsRequirePRReview(t *testing.T) {
	for _, name := range []string{"standard", "plan-then-execute", "container-step"} {
		t.Run(name, func(t *testing.T) {
			tpl, err := orchestrator.LoadTemplate(name)
			if err != nil {
				t.Fatal(err)
			}
			if !tpl.HasGate("pr_review") {
				t.Fatal("missing pr_review")
			}
		})
	}
}

func TestRejectsRemovedPRReviewAndMerge(t *testing.T) {
	err := orchestrator.ValidateTemplate(orchestrator.Template{Workflow: "bad", Steps: []orchestrator.Step{{ID: "implement", Role: "implementer"}}})
	if err == nil || !strings.Contains(err.Error(), "pr_review") {
		t.Fatal(err)
	}
	err = orchestrator.ValidateTemplate(orchestrator.Template{Workflow: "bad", Steps: []orchestrator.Step{{ID: "merge", Gate: "merge"}, {Gate: "pr_review"}}})
	if err == nil || !strings.Contains(err.Error(), "merge") {
		t.Fatal(err)
	}
}
