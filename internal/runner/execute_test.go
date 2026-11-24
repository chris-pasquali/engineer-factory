package runner

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chris-pasquali/engineer-factory/internal/gateway"
)

type holdSandbox struct {
	inner Provisioner
	last  *FakeSandbox
}

func (h *holdSandbox) Provision(ctx context.Context, name string) (Sandbox, error) {
	sb, err := h.inner.Provision(ctx, name)
	if err != nil {
		return nil, err
	}
	h.last = sb.(*FakeSandbox)
	return sb, nil
}

func TestExecutePushesBranchWithoutPR(t *testing.T) {
	mock := gateway.StartMockServer()
	defer mock.Close()

	repo := filepath.Join("..", "..", "tests", "fixtures", "repos", "hello-fix")
	git := &FakeGit{}
	blobs := NewMemoryBlobs()
	hold := &holdSandbox{inner: NewFakeProvisioner()}
	r := &Runner{Sandbox: hold, Git: git, Blobs: blobs}

	res, err := r.Execute(context.Background(), Request{
		TaskID:           "task-1",
		Title:            "Fix Hello",
		Instructions:     `Fix Hello() so it returns "hello, factory"`,
		RepoPath:         repo,
		Adapter:          AdapterClaude,
		AllowCursorCloud: false,
		GatewayURL:       mock.URL(),
		VirtualKey:       "sk-factory-virtual-only",
		GitToken:         "ghs_scoped_short_lived",
		ProxyURL:         "http://127.0.0.1:9",
		SimulateAdapters: true,
		HostEnv: []string{
			"PATH=/usr/bin",
			"ANTHROPIC_API_KEY=sk-ant-real-provider",
			"GITHUB_PAT=github_pat_real",
			"GITHUB_APP_PRIVATE_KEY=-----BEGIN PRIVATE KEY-----",
			"LITELLM_MASTER_KEY=sk-litellm-master",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Branch != "factory/task-1-r1" || !res.Pushed || res.OpenedPR {
		t.Fatalf("%+v", res)
	}
	if len(git.Pushes) != 1 || git.Pushes[0] != "factory/task-1-r1" {
		t.Fatalf("pushes %#v", git.Pushes)
	}
	if git.TokenSeen != "ghs_scoped_short_lived" {
		t.Fatal(git.TokenSeen)
	}
	if res.CostSource != CostGateway || len(res.Usage) == 0 || res.Usage[0].CostSource != "gateway" {
		t.Fatalf("cost %+v", res)
	}
	if len(res.Artifacts) != 3 {
		t.Fatalf("artifacts %v", res.Artifacts)
	}
	for _, k := range res.Artifacts {
		if _, ok := blobs.Items[k]; !ok {
			t.Fatalf("missing blob %s", k)
		}
	}
	if hold.last == nil || !hold.last.Destroyed {
		t.Fatal("sandbox not torn down")
	}
	joined := strings.Join(hold.last.Env(), "\n")
	for _, leak := range []string{"sk-ant-real-provider", "github_pat_real", "BEGIN PRIVATE KEY", "sk-litellm-master"} {
		if strings.Contains(joined, leak) {
			t.Fatalf("leaked %s", leak)
		}
	}
	if !strings.Contains(joined, "GIT_TOKEN=ghs_scoped_short_lived") || !strings.Contains(joined, "sk-factory-virtual-only") {
		t.Fatalf("missing scoped creds: %s", joined)
	}
}

func TestCursorCloudOffUnlessRepoAllows(t *testing.T) {
	r := &Runner{Sandbox: NewFakeProvisioner(), Git: &FakeGit{}, Blobs: NewMemoryBlobs()}
	_, err := r.Execute(context.Background(), Request{TaskID: "t", Adapter: AdapterCloud, GitToken: "ghs", RepoPath: "."})
	if err != ErrCursorCloudDisabled {
		t.Fatalf("got %v", err)
	}
	_, err = r.Execute(context.Background(), Request{TaskID: "t", Adapter: AdapterCloud, AllowCursorCloud: true, GitToken: "ghs", RepoPath: "."})
	if err == nil || !strings.Contains(err.Error(), "not configured") {
		t.Fatalf("got %v", err)
	}
}

func TestCursorCLIEstimated(t *testing.T) {
	repo := filepath.Join("..", "..", "tests", "fixtures", "repos", "hello-fix")
	git := &FakeGit{}
	r := &Runner{Sandbox: NewFakeProvisioner(), Git: git, Blobs: NewMemoryBlobs()}
	res, err := r.Execute(context.Background(), Request{
		TaskID:           "task-9",
		Title:            "cursor",
		Instructions:     "fix",
		RepoPath:         repo,
		Adapter:          AdapterCursor,
		GitToken:         "ghs_scoped",
		VirtualKey:       "sk-v",
		SimulateAdapters: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.CostSource != CostEstimated || res.OpenedPR || res.Branch != "factory/task-9-r1" {
		t.Fatalf("%+v", res)
	}
}
