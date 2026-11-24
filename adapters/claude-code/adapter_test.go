package claudecode_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	claudecode "github.com/chris-pasquali/engineer-factory/adapters/claude-code"
	"github.com/chris-pasquali/engineer-factory/internal/gateway"
)

func TestSimulatedClaudeCodeViaGateway(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join("..", "..", "tests", "fixtures", "repos", "hello-fix")
	b, err := os.ReadFile(filepath.Join(src, "hello.go"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hello.go"), b, 0o644); err != nil {
		t.Fatal(err)
	}

	mock := gateway.StartMockServer()
	defer mock.Close()
	vk := gateway.IssueVirtualKey("claude-test")

	res, err := claudecode.Run(context.Background(), claudecode.Spec{
		TaskID:       "t1",
		RunID:        "r1",
		Workdir:      dir,
		Instructions: `Fix hello.go`,
		GatewayURL:   mock.URL(),
		VirtualKey:   vk,
		Simulate:     true,
		Model:        "mock-model",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "completed" || res.Mode != "simulated" {
		t.Fatalf("%+v", res)
	}
	if len(res.Usage) == 0 {
		t.Fatal("expected usage")
	}
	if got := mock.LastAuth; got != "Bearer "+vk {
		t.Fatalf("virtual key not used: %q", got)
	}
	out, _ := os.ReadFile(filepath.Join(dir, "hello.go"))
	if string(out) == string(b) {
		t.Fatal("expected file edit")
	}
}
