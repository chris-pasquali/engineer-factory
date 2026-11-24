package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	claudecode "github.com/chris-pasquali/engineer-factory/adapters/claude-code"
	"github.com/chris-pasquali/engineer-factory/adapters/native"
	"github.com/chris-pasquali/engineer-factory/internal/domain"
	"github.com/chris-pasquali/engineer-factory/internal/gateway"
	"github.com/google/uuid"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "spike failed: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	mode := envOr("SPIKE_MODE", "mock")
	fixture := envOr("SPIKE_FIXTURE_REPO", "tests/fixtures/repos/hello-fix")
	outDir := envOr("SPIKE_OUT", ".tmp/spike")
	_ = os.MkdirAll(outDir, 0o755)

	taskID := "spike-task-" + uuid.NewString()[:8]
	fmt.Printf("spike mode=%s task_id=%s fixture=%s\n", mode, taskID, fixture)

	var gwURL, virtualKey string
	var mock *gateway.MockServer
	if mode == "mock" {
		mock = gateway.StartMockServer()
		defer mock.Close()
		gwURL = mock.URL()
		virtualKey = gateway.IssueVirtualKey("spike-mock")
		fmt.Printf("mock gateway at %s virtual_key=%s\n", gwURL, virtualKey)
	} else {
		gwURL = envOr("SPIKE_GATEWAY_URL", "http://localhost:4000")
		virtualKey = envOr("SPIKE_VIRTUAL_KEY", gateway.IssueVirtualKey("spike-live"))
		if os.Getenv("ANTHROPIC_API_KEY") == "" && os.Getenv("OPENAI_API_KEY") == "" {
			return fmt.Errorf("SPIKE_MODE=live requires ANTHROPIC_API_KEY or OPENAI_API_KEY in the host env for LiteLLM (never injected into sandbox beyond virtual key); use SPIKE_MODE=mock otherwise")
		}
		fmt.Printf("live gateway at %s virtual_key=%s\n", gwURL, virtualKey)
	}

	// Memory ledger for spike (Postgres ledger is wired in M1 store; spike proves per-call rows).
	var ledger []domain.UsageLedgerEntry
	record := func(e domain.UsageLedgerEntry) {
		if e.TaskID == "" {
			e.TaskID = taskID
		}
		ledger = append(ledger, e)
	}

	nativeWork, err := copyFixture(fixture, filepath.Join(outDir, "native-workdir"))
	if err != nil {
		return err
	}
	claudeWork, err := copyFixture(fixture, filepath.Join(outDir, "claude-workdir"))
	if err != nil {
		return err
	}

	instructions := `Fix Hello() in hello.go so it returns "hello, factory". Do not change tests.`

	// --- Native loop ---
	nativeRunID := uuid.NewString()
	gwNative := gateway.NewClient(gwURL, virtualKey)
	gwNative.OnUsage = record
	nativeRes, err := native.Run(context.Background(), native.Spec{
		TaskID:       taskID,
		RunID:        nativeRunID,
		Workdir:      nativeWork,
		Instructions: instructions,
		Gateway:      gwNative,
		Model:        envOr("SPIKE_MODEL", "mock-model"),
	})
	if err != nil && (nativeRes == nil || nativeRes.Status != "completed") {
		return fmt.Errorf("native adapter: %w", err)
	}
	writeJSONL(filepath.Join(outDir, "native.events.jsonl"), nativeRes.Events)
	if err := verifyHello(nativeWork); err != nil {
		return fmt.Errorf("native verify: %w", err)
	}
	fmt.Printf("native: status=%s usage_rows=%d\n", nativeRes.Status, len(nativeRes.Usage))

	// --- Claude Code (simulated in mock; live if claude CLI + keys) ---
	claudeRunID := uuid.NewString()
	simulate := mode == "mock"
	claudeRes, err := claudecode.Run(context.Background(), claudecode.Spec{
		TaskID:       taskID,
		RunID:        claudeRunID,
		Workdir:      claudeWork,
		Instructions: instructions,
		GatewayURL:   gwURL,
		VirtualKey:   virtualKey,
		Simulate:     simulate,
		Model:        envOr("SPIKE_MODEL", "mock-model"),
		OnUsage:      record,
	})
	if err != nil && (claudeRes == nil || claudeRes.Status != "completed") {
		return fmt.Errorf("claude-code adapter: %w", err)
	}
	writeJSONL(filepath.Join(outDir, "claude.events.jsonl"), claudeRes.Events)
	if err := verifyHello(claudeWork); err != nil {
		return fmt.Errorf("claude-code verify: %w", err)
	}
	fmt.Printf("claude-code: status=%s mode=%s usage_rows=%d\n", claudeRes.Status, claudeRes.Mode, len(claudeRes.Usage))

	// Merge usage from adapter results if OnUsage didn't catch all
	for _, e := range nativeRes.Usage {
		if !containsUsage(ledger, e.ID) {
			ledger = append(ledger, e)
		}
	}
	for _, e := range claudeRes.Usage {
		if !containsUsage(ledger, e.ID) {
			ledger = append(ledger, e)
		}
	}

	ledgerPath := filepath.Join(outDir, "usage_ledger.jsonl")
	if err := writeUsage(ledgerPath, ledger); err != nil {
		return err
	}
	fmt.Printf("ledger: %d rows -> %s\n", len(ledger), ledgerPath)

	if len(ledger) == 0 {
		return fmt.Errorf("expected per-model-call ledger rows, got 0")
	}

	summary := map[string]any{
		"mode":             mode,
		"task_id":          taskID,
		"native_status":    nativeRes.Status,
		"claude_status":    claudeRes.Status,
		"claude_mode":      claudeRes.Mode,
		"ledger_rows":      len(ledger),
		"gateway_url":      gwURL,
		"sandbox_env_note": "sandbox receives only virtual key + optional scoped git token; provider keys stay on gateway host",
		"verified_at":      time.Now().UTC().Format(time.RFC3339),
	}
	b, _ := json.MarshalIndent(summary, "", "  ")
	_ = os.WriteFile(filepath.Join(outDir, "summary.json"), b, 0o644)
	fmt.Println(string(b))
	fmt.Println("spike OK")
	return nil
}

func containsUsage(ledger []domain.UsageLedgerEntry, id string) bool {
	for _, e := range ledger {
		if e.ID == id {
			return true
		}
	}
	return false
}

func verifyHello(workdir string) error {
	cmd := exec.Command("go", "test", "./...")
	cmd.Dir = workdir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, string(out))
	}
	return nil
}

func copyFixture(src, dst string) (string, error) {
	_ = os.RemoveAll(dst)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return "", err
	}
	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
	return dst, err
}

func writeJSONL(path string, events any) {
	f, err := os.Create(path)
	if err != nil {
		return
	}
	defer f.Close()
	switch v := events.(type) {
	case []native.Event:
		for _, e := range v {
			b, _ := json.Marshal(e)
			_, _ = f.Write(append(b, '\n'))
		}
	case []claudecode.Event:
		for _, e := range v {
			b, _ := json.Marshal(e)
			_, _ = f.Write(append(b, '\n'))
		}
	}
}

func writeUsage(path string, ledger []domain.UsageLedgerEntry) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, e := range ledger {
		b, _ := json.Marshal(e)
		if _, err := f.Write(append(b, '\n')); err != nil {
			return err
		}
	}
	return nil
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}
