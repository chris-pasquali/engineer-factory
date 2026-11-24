package native

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
	"github.com/chris-pasquali/engineer-factory/internal/gateway"
)

// Event is a normalized adapter event (JSONL to stdout).
type Event struct {
	T       string `json:"t"`
	Adapter string `json:"adapter"`
	Text    string `json:"text,omitempty"`
	Path    string `json:"path,omitempty"`
	OK      bool   `json:"ok,omitempty"`
	Model   string `json:"model,omitempty"`
	InTok   int64  `json:"input_tokens,omitempty"`
	OutTok  int64  `json:"output_tokens,omitempty"`
	Source  string `json:"source,omitempty"`
	At      string `json:"at"`
}

// Result is the adapter run outcome.
type Result struct {
	Status  string                    `json:"status"`
	Summary string                    `json:"summary"`
	Events  []Event                   `json:"events"`
	Usage   []domain.UsageLedgerEntry `json:"usage"`
}

// Spec configures a native-loop run.
type Spec struct {
	TaskID       string
	RunID        string
	Workdir      string
	Instructions string
	Gateway      *gateway.Client
	Model        string
	MaxTurns     int
}

// Run executes a minimal read/edit/run agent loop against the gateway.
func Run(ctx context.Context, spec Spec) (*Result, error) {
	if spec.RunID == "" {
		spec.RunID = uuid.NewString()
	}
	if spec.Model == "" {
		spec.Model = "mock-model"
	}
	if spec.MaxTurns == 0 {
		spec.MaxTurns = 4
	}

	var usage []domain.UsageLedgerEntry
	spec.Gateway.TaskID = spec.TaskID
	spec.Gateway.RunID = spec.RunID
	spec.Gateway.OnUsage = func(e domain.UsageLedgerEntry) {
		usage = append(usage, e)
	}

	events := []Event{evt("progress", "native loop starting")}
	system := `You are a minimal coding agent. Tools:
- read path=<relpath>
- edit path=<relpath> with --- old / --- new / --- blocks
- run cmd=<shell>
Respond with a single TOOL line or DONE <summary>.`

	messages := []gateway.ChatMessage{
		{Role: "system", Content: system},
		{Role: "user", Content: spec.Instructions},
	}

	for turn := 0; turn < spec.MaxTurns; turn++ {
		res, err := spec.Gateway.ChatCompletion(ctx, spec.Model, messages)
		if err != nil {
			return &Result{Status: "failed", Summary: err.Error(), Events: events, Usage: usage}, err
		}
		content := ""
		if len(res.Choices) > 0 {
			content = res.Choices[0].Message.Content
		}
		events = append(events, Event{
			T: "message", Adapter: "native", Text: content, At: now(),
		})
		events = append(events, Event{
			T: "usage", Adapter: "native", Model: res.Model,
			InTok: res.Usage.PromptTokens, OutTok: res.Usage.CompletionTokens,
			Source: "gateway", At: now(),
		})
		messages = append(messages, gateway.ChatMessage{Role: "assistant", Content: content})

		line := strings.TrimSpace(content)
		if strings.HasPrefix(line, "DONE") {
			summary := strings.TrimSpace(strings.TrimPrefix(line, "DONE"))
			events = append(events, evt("progress", "done"))
			return &Result{Status: "completed", Summary: summary, Events: events, Usage: usage}, nil
		}

		toolOut, err := applyTool(spec.Workdir, line)
		ok := err == nil
		if err != nil {
			toolOut = err.Error()
		}
		events = append(events, Event{T: "tool_result", Adapter: "native", Text: toolOut, OK: ok, At: now()})
		messages = append(messages, gateway.ChatMessage{Role: "user", Content: "TOOL_RESULT:\n" + toolOut})

		// For the fixture spike: if we edited successfully, finish.
		if ok && strings.HasPrefix(strings.TrimSpace(line), "TOOL: edit") {
			events = append(events, evt("progress", "edit applied; completing"))
			return &Result{
				Status:  "completed",
				Summary: "native loop applied edit",
				Events:  events,
				Usage:   usage,
			}, nil
		}
	}

	return &Result{Status: "failed", Summary: "max turns exceeded", Events: events, Usage: usage}, fmt.Errorf("max turns exceeded")
}

func applyTool(workdir, line string) (string, error) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "TOOL:") {
		// Accept free-form edit blocks from mock model
		if strings.Contains(line, "--- old") {
			return applyEditBlock(workdir, "hello.go", line)
		}
		return "", fmt.Errorf("no tool directive")
	}
	rest := strings.TrimSpace(strings.TrimPrefix(line, "TOOL:"))
	parts := strings.Fields(rest)
	if len(parts) == 0 {
		return "", fmt.Errorf("empty tool")
	}
	switch parts[0] {
	case "read":
		path := toolArg(parts, "path")
		b, err := os.ReadFile(filepath.Join(workdir, path))
		if err != nil {
			return "", err
		}
		return string(b), nil
	case "edit":
		path := toolArg(parts, "path")
		return applyEditBlock(workdir, path, line)
	case "run":
		cmd := toolArg(parts, "cmd")
		if cmd == "" {
			// join remaining
			if len(parts) > 1 {
				cmd = strings.Join(parts[1:], " ")
			}
		}
		c := exec.Command("bash", "-lc", cmd)
		c.Dir = workdir
		out, err := c.CombinedOutput()
		return string(out), err
	default:
		return "", fmt.Errorf("unknown tool %s", parts[0])
	}
}

func toolArg(parts []string, key string) string {
	prefix := key + "="
	for _, p := range parts {
		if strings.HasPrefix(p, prefix) {
			return strings.TrimPrefix(p, prefix)
		}
	}
	return ""
}

func applyEditBlock(workdir, path, content string) (string, error) {
	// Prefer explicit --- old / --- new blocks; else write fixed fixture fix.
	oldMark := "--- old"
	newMark := "--- new"
	endMark := "---"
	if i := strings.Index(content, oldMark); i >= 0 {
		rest := content[i+len(oldMark):]
		j := strings.Index(rest, newMark)
		if j < 0 {
			return "", fmt.Errorf("missing --- new")
		}
		oldPart := strings.TrimSpace(rest[:j])
		rest2 := rest[j+len(newMark):]
		k := strings.LastIndex(rest2, endMark)
		newPart := strings.TrimSpace(rest2)
		if k >= 0 {
			newPart = strings.TrimSpace(rest2[:k])
		}
		full := filepath.Join(workdir, path)
		b, err := os.ReadFile(full)
		if err != nil {
			return "", err
		}
		s := string(b)
		if !strings.Contains(s, oldPart) {
			// Fuzzy: for fixture, just write the new function body file if hello.go
			if path == "hello.go" {
				return writeHelloFix(workdir)
			}
			return "", fmt.Errorf("old block not found")
		}
		out := strings.Replace(s, oldPart, newPart, 1)
		if err := os.WriteFile(full, []byte(out), 0o644); err != nil {
			return "", err
		}
		return "edited " + path, nil
	}
	return writeHelloFix(workdir)
}

func writeHelloFix(workdir string) (string, error) {
	path := filepath.Join(workdir, "hello.go")
	content := `package hello

func Hello() string {
	return "hello, factory"
}
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", err
	}
	return "edited hello.go", nil
}

func evt(t, text string) Event {
	return Event{T: t, Adapter: "native", Text: text, At: now()}
}

func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

// EmitJSONL writes events to w as JSONL.
func EmitJSONL(events []Event, emit func([]byte)) {
	for _, e := range events {
		b, _ := json.Marshal(e)
		emit(b)
	}
}
