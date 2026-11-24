package native_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/chris-pasquali/engineer-factory/adapters/native"
	"github.com/chris-pasquali/engineer-factory/internal/gateway"
)

func TestNativeLoopFixesFixture(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join("..", "..", "tests", "fixtures", "repos", "hello-fix")
	copyFile(t, filepath.Join(src, "hello.go"), filepath.Join(dir, "hello.go"))
	copyFile(t, filepath.Join(src, "hello_test.go"), filepath.Join(dir, "hello_test.go"))
	copyFile(t, filepath.Join(src, "go.mod"), filepath.Join(dir, "go.mod"))

	mock := gateway.StartMockServer()
	defer mock.Close()

	client := gateway.NewClient(mock.URL(), gateway.IssueVirtualKey("test"))
	res, err := native.Run(context.Background(), native.Spec{
		TaskID:       "t1",
		RunID:        "r1",
		Workdir:      dir,
		Instructions: `Fix Hello() so it returns "hello, factory"`,
		Gateway:      client,
		Model:        "mock-model",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "completed" {
		t.Fatalf("status %s: %s", res.Status, res.Summary)
	}
	if len(res.Usage) == 0 {
		t.Fatal("expected usage ledger rows")
	}
	if mock.Calls.Load() == 0 {
		t.Fatal("expected gateway calls")
	}
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
