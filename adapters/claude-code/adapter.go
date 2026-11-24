package claudecode

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
	"github.com/chris-pasquali/engineer-factory/internal/gateway"
)

// Event is a normalized JSONL event.
type Event struct {
	T       string `json:"t"`
	Adapter string `json:"adapter"`
	Text    string `json:"text,omitempty"`
	Raw     any    `json:"raw,omitempty"`
	Model   string `json:"model,omitempty"`
	InTok   int64  `json:"input_tokens,omitempty"`
	OutTok  int64  `json:"output_tokens,omitempty"`
	Source  string `json:"source,omitempty"`
	At      string `json:"at"`
}

// Result is the Claude Code adapter outcome.
type Result struct {
	Status  string                    `json:"status"`
	Summary string                    `json:"summary"`
	Events  []Event                   `json:"events"`
	Usage   []domain.UsageLedgerEntry `json:"usage"`
	Mode    string                    `json:"mode"` // live | simulated
}

// Spec configures a Claude Code headless run via the gateway virtual key.
type Spec struct {
	TaskID       string
	RunID        string
	Workdir      string
	Instructions string
	GatewayURL   string
	VirtualKey   string
	CLIPath      string
	Model        string
	// Simulate skips invoking the real `claude` CLI and drives the gateway
	// with a scripted fix (used for SPIKE_MODE=mock and CI without Claude Code).
	Simulate bool
	OnUsage  func(domain.UsageLedgerEntry)
}

// Run executes Claude Code headless (or a gateway-backed simulation).
func Run(ctx context.Context, spec Spec) (*Result, error) {
	if spec.RunID == "" {
		spec.RunID = uuid.NewString()
	}
	if spec.CLIPath == "" {
		spec.CLIPath = envOr("CLAUDE_CLI", "claude")
	}
	if spec.Model == "" {
		spec.Model = "claude-sonnet-4-20250514"
	}

	if spec.Simulate || !claudeAvailable(spec.CLIPath) {
		return runSimulated(ctx, spec)
	}
	return runLive(ctx, spec)
}

func runSimulated(ctx context.Context, spec Spec) (*Result, error) {
	client := gateway.NewClient(spec.GatewayURL, spec.VirtualKey)
	client.TaskID = spec.TaskID
	client.RunID = spec.RunID
	var usage []domain.UsageLedgerEntry
	client.OnUsage = func(e domain.UsageLedgerEntry) {
		usage = append(usage, e)
		if spec.OnUsage != nil {
			spec.OnUsage(e)
		}
	}

	events := []Event{{
		T: "progress", Adapter: "claude-code", Text: "simulated headless path (no claude CLI)", At: now(),
	}}

	prompt := "Fix the hello.go bug so Hello() returns \"hello, factory\". Respond with the corrected file contents only."
	res, err := client.ChatCompletion(ctx, spec.Model, []gateway.ChatMessage{
		{Role: "user", Content: prompt + "\n\nTask: " + spec.Instructions},
	})
	if err != nil {
		return &Result{Status: "failed", Summary: err.Error(), Events: events, Usage: usage, Mode: "simulated"}, err
	}
	content := ""
	if len(res.Choices) > 0 {
		content = res.Choices[0].Message.Content
	}
	events = append(events, Event{T: "message", Adapter: "claude-code", Text: content, At: now()})
	events = append(events, Event{
		T: "usage", Adapter: "claude-code", Model: res.Model,
		InTok: res.Usage.PromptTokens, OutTok: res.Usage.CompletionTokens,
		Source: "gateway", At: now(),
	})

	// Apply the known fixture fix (simulation proves gateway+ledger+sandbox wiring).
	path := filepath.Join(spec.Workdir, "hello.go")
	fixed := `package hello

func Hello() string {
	return "hello, factory"
}
`
	if err := os.WriteFile(path, []byte(fixed), 0o644); err != nil {
		return &Result{Status: "failed", Summary: err.Error(), Events: events, Usage: usage, Mode: "simulated"}, err
	}
	events = append(events, Event{T: "file_edit", Adapter: "claude-code", Text: "hello.go", At: now()})
	events = append(events, Event{T: "progress", Adapter: "claude-code", Text: "simulated run completed", At: now()})

	return &Result{
		Status:  "completed",
		Summary: "claude-code simulated via gateway virtual key",
		Events:  events,
		Usage:   usage,
		Mode:    "simulated",
	}, nil
}

func runLive(ctx context.Context, spec Spec) (*Result, error) {
	events := []Event{{
		T: "progress", Adapter: "claude-code", Text: "starting claude -p via gateway", At: now(),
	}}
	var usage []domain.UsageLedgerEntry

	args := []string{
		"-p",
		"--output-format", "stream-json",
		spec.Instructions,
	}
	cmd := exec.CommandContext(ctx, spec.CLIPath, args...)
	cmd.Dir = spec.Workdir
	cmd.Env = append(os.Environ(),
		"ANTHROPIC_BASE_URL="+spec.GatewayURL,
		"ANTHROPIC_API_KEY="+spec.VirtualKey,
		// Do not pass real provider keys into the sandbox env.
	)
	// Strip provider secrets if present in inherited env.
	cmd.Env = filterEnv(cmd.Env, []string{"ANTHROPIC_API_KEY"}, spec.VirtualKey)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	go drain(stderr, func(line string) {
		events = append(events, Event{T: "raw", Adapter: "claude-code", Text: line, At: now()})
	})

	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		var raw map[string]any
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			events = append(events, Event{T: "raw", Adapter: "claude-code", Text: line, At: now()})
			continue
		}
		events = append(events, Event{T: "raw", Adapter: "claude-code", Raw: raw, At: now()})
		if u, ok := extractUsage(raw); ok {
			u.TaskID = spec.TaskID
			u.RunID = spec.RunID
			usage = append(usage, u)
			if spec.OnUsage != nil {
				spec.OnUsage(u)
			}
			events = append(events, Event{
				T: "usage", Adapter: "claude-code", Model: u.Model,
				InTok: u.InputTokens, OutTok: u.OutputTokens, Source: u.CostSource, At: now(),
			})
		}
	}

	waitErr := cmd.Wait()
	status := "completed"
	summary := "claude-code live run finished"
	if waitErr != nil {
		status = "failed"
		summary = waitErr.Error()
	}
	return &Result{Status: status, Summary: summary, Events: events, Usage: usage, Mode: "live"}, waitErr
}

func extractUsage(raw map[string]any) (domain.UsageLedgerEntry, bool) {
	// Best-effort parse of stream-json usage fields; shapes vary by CLI version.
	usage, _ := raw["usage"].(map[string]any)
	if usage == nil {
		return domain.UsageLedgerEntry{}, false
	}
	in := int64From(usage["input_tokens"])
	out := int64From(usage["output_tokens"])
	model, _ := raw["model"].(string)
	if model == "" {
		model = "unknown"
	}
	return domain.UsageLedgerEntry{
		ID:           uuid.NewString(),
		Model:        model,
		InputTokens:  in,
		OutputTokens: out,
		CostUSD:      0,
		CostSource:   "self_reported",
		PriceBookRev: "spike-v0",
		CreatedAt:    time.Now().UTC(),
	}, true
}

func int64From(v any) int64 {
	switch t := v.(type) {
	case float64:
		return int64(t)
	case int64:
		return t
	case json.Number:
		i, _ := t.Int64()
		return i
	default:
		return 0
	}
}

func claudeAvailable(path string) bool {
	_, err := exec.LookPath(path)
	return err == nil
}

func filterEnv(env []string, keys []string, replaceWith string) []string {
	block := map[string]bool{}
	for _, k := range keys {
		block[k] = true
	}
	out := make([]string, 0, len(env))
	for _, e := range env {
		parts := strings.SplitN(e, "=", 2)
		if len(parts) == 2 && block[parts[0]] {
			continue
		}
		out = append(out, e)
	}
	for _, k := range keys {
		out = append(out, fmt.Sprintf("%s=%s", k, replaceWith))
	}
	return out
}

func drain(r io.Reader, fn func(string)) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		fn(sc.Text())
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }
