package orchestrator

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	TaskQueue = "factory-task"

	MaxRunningPerRepo = 3
	MaxOpenFactoryPRs = 10
	GateSLA           = 4 * time.Hour
	AskHumanSLA       = 2 * time.Hour
	PRReminder        = 48 * time.Hour
	HeartbeatTimeout  = 5 * time.Minute
	SignalGate        = "gate_decision"
	SignalCancel      = "cancel"
)

// WorkflowIDForTask is the durable workflow id for one task.
func WorkflowIDForTask(taskID string) string {
	return "task-" + taskID
}

// Admit reports whether another run may start under the concurrency caps.
func Admit(runningInRepo, openFactoryPRs int) bool {
	return runningInRepo < MaxRunningPerRepo && openFactoryPRs < MaxOpenFactoryPRs
}

// Overlap returns files present in both sets. Any overlap serializes the run.
func Overlap(a, b []string) []string {
	seen := map[string]struct{}{}
	for _, f := range a {
		seen[f] = struct{}{}
	}
	var out []string
	for _, f := range b {
		if _, ok := seen[f]; ok {
			out = append(out, f)
		}
	}
	return out
}

// Template is a shipped workflow definition.
type Template struct {
	Workflow string   `yaml:"workflow"`
	Version  int      `yaml:"version"`
	Roles    []string `yaml:"roles"`
	Steps    []Step   `yaml:"steps"`
}

// Step is one workflow step. A merge step is rejected.
// A custom step must name a container image and cannot embed a script.
type Step struct {
	ID     string `yaml:"id"`
	Role   string `yaml:"role"`
	Gate   string `yaml:"gate"`
	Type   string `yaml:"type"`
	Image  string `yaml:"image"`
	Script string `yaml:"script"`
}

// ValidateTemplate enforces invariants YAML cannot remove.
func ValidateTemplate(t Template) error {
	if t.Workflow == "" {
		return fmt.Errorf("workflow name required")
	}
	hasPR := false
	for _, s := range t.Steps {
		if s.Gate == "merge" || s.Role == "merge" || s.ID == "merge" {
			return fmt.Errorf("workflow %s contains a merge step", t.Workflow)
		}
		if s.Script != "" || s.Type == "script" || s.Type == "eval" || s.Type == "inline" {
			return fmt.Errorf("workflow %s custom steps cannot embed a script", t.Workflow)
		}
		if s.Type == "custom" && s.Image == "" {
			return fmt.Errorf("workflow %s custom step %s requires a container image", t.Workflow, s.ID)
		}
		if s.Gate == "pr_review" {
			hasPR = true
		}
	}
	if !hasPR {
		return fmt.Errorf("workflow %s is missing the pr_review gate", t.Workflow)
	}
	return nil
}

func (t Template) HasGate(name string) bool {
	for _, s := range t.Steps {
		if s.Gate == name {
			return true
		}
	}
	return false
}

// LoadTemplate reads workflows/<name>.yaml, walking up from the working directory.
func LoadTemplate(name string) (Template, error) {
	if name == "" {
		name = "standard"
	}
	var last error
	for _, dir := range []string{"workflows", "../workflows", "../../workflows"} {
		b, err := os.ReadFile(filepath.Join(dir, name+".yaml"))
		if err != nil {
			last = err
			continue
		}
		var t Template
		if err := yaml.Unmarshal(b, &t); err != nil {
			return Template{}, err
		}
		if err := ValidateTemplate(t); err != nil {
			return Template{}, err
		}
		return t, nil
	}
	return Template{}, fmt.Errorf("load workflow %s: %w", name, last)
}
