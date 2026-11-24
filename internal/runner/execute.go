package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	claudecode "github.com/chris-pasquali/engineer-factory/adapters/claude-code"
	"github.com/chris-pasquali/engineer-factory/adapters/cursor-cli"
	"github.com/chris-pasquali/engineer-factory/adapters/native"
	"github.com/chris-pasquali/engineer-factory/internal/domain"
	"github.com/chris-pasquali/engineer-factory/internal/gateway"
	"github.com/google/uuid"
)

// Request is one sandboxed run. Opening a PR is out of scope.
type Request struct {
	TaskID           string
	Title            string
	Instructions     string
	RepoPath         string
	Adapter          string
	Attempt          int
	AllowCursorCloud bool
	GatewayURL       string
	VirtualKey       string
	GitToken         string
	ProxyURL         string
	HostEnv          []string
	SimulateAdapters bool
}

// Result is what the runner persisted. OpenedPR is always false in M3.
type Result struct {
	RunID      string                    `json:"run_id"`
	Branch     string                    `json:"branch"`
	Pushed     bool                      `json:"pushed"`
	OpenedPR   bool                      `json:"opened_pr"`
	Status     string                    `json:"status"`
	CostSource string                    `json:"cost_source"`
	Artifacts  []string                  `json:"artifacts"`
	Usage      []domain.UsageLedgerEntry `json:"usage"`
}

// Runner wires sandbox, git, and artifact storage.
type Runner struct {
	Sandbox Provisioner
	Git     Git
	Blobs   Blobs
	Stdout  io.Writer
	Now     func() time.Time
}

func (r *Runner) Execute(ctx context.Context, req Request) (*Result, error) {
	if err := CheckCursorCloud(req.Adapter, req.AllowCursorCloud); err != nil {
		return nil, err
	}
	caps, err := LookupCapabilities(req.Adapter)
	if err != nil {
		return nil, err
	}
	if caps.RemoteExecution {
		return nil, fmt.Errorf("cursor cloud client is not configured; refusing to invent a remote run")
	}
	if req.GitToken == "" {
		return nil, fmt.Errorf("scoped git token required")
	}
	if req.VirtualKey == "" {
		req.VirtualKey = gateway.IssueVirtualKey(req.TaskID)
	}
	if req.Attempt == 0 {
		req.Attempt = 1
	}
	runID := uuid.NewString()
	branch := BranchName(req.TaskID, req.Attempt)
	now := time.Now().UTC()
	if r.Now != nil {
		now = r.Now()
	}

	sb, err := r.Sandbox.Provision(ctx, runID)
	if err != nil {
		return nil, err
	}
	defer sb.Destroy(ctx)

	env := SandboxEnv(SandboxCreds{
		GitToken:   req.GitToken,
		VirtualKey: req.VirtualKey,
		GatewayURL: req.GatewayURL,
		ProxyURL:   req.ProxyURL,
	}, req.HostEnv)
	sb.SetEnv(env)
	var commands []string
	commands = append(commands, "provision "+runID)

	if err := r.Git.Clone(ctx, req.RepoPath, sb.Dir()); err != nil {
		return nil, err
	}
	commands = append(commands, "clone "+req.RepoPath)
	if err := r.Git.CheckoutNewBranch(ctx, sb.Dir(), branch); err != nil {
		return nil, err
	}
	commands = append(commands, "checkout "+branch)

	events, usage, summary, err := r.runAdapter(ctx, req, runID, sb.Dir())
	if err != nil {
		return nil, err
	}
	commands = append(commands, "adapter "+req.Adapter+" "+summary)

	diff, err := r.Git.Diff(ctx, sb.Dir())
	if err != nil {
		return nil, err
	}
	if err := r.Git.CommitAll(ctx, sb.Dir(), "factory: "+req.Title); err != nil {
		return nil, err
	}
	if err := r.Git.Push(ctx, sb.Dir(), branch, req.GitToken); err != nil {
		return nil, err
	}
	commands = append(commands, "push "+branch)

	transcript := encodeEvents(events, r.Stdout)
	keys, err := r.storeArtifacts(ctx, runID, now, transcript, diff, strings.Join(commands, "\n")+"\n")
	if err != nil {
		return nil, err
	}
	if err := sb.Destroy(ctx); err != nil {
		return nil, err
	}

	return &Result{
		RunID:      runID,
		Branch:     branch,
		Pushed:     true,
		OpenedPR:   false,
		Status:     "completed",
		CostSource: caps.CostSource,
		Artifacts:  keys,
		Usage:      usage,
	}, nil
}

func (r *Runner) runAdapter(ctx context.Context, req Request, runID, dir string) (any, []domain.UsageLedgerEntry, string, error) {
	switch req.Adapter {
	case AdapterClaude:
		res, err := claudecode.Run(ctx, claudecode.Spec{
			TaskID:       req.TaskID,
			RunID:        runID,
			Workdir:      dir,
			Instructions: req.Instructions,
			GatewayURL:   req.GatewayURL,
			VirtualKey:   req.VirtualKey,
			Simulate:     req.SimulateAdapters,
			Model:        "mock-model",
		})
		if err != nil {
			return nil, nil, "", err
		}
		return res.Events, res.Usage, res.Summary, nil
	case AdapterNative:
		gw := gateway.NewClient(req.GatewayURL, req.VirtualKey)
		res, err := native.Run(ctx, native.Spec{
			TaskID:       req.TaskID,
			RunID:        runID,
			Workdir:      dir,
			Instructions: req.Instructions,
			Gateway:      gw,
			Model:        "mock-model",
		})
		if err != nil && (res == nil || res.Status != "completed") {
			return nil, nil, "", err
		}
		return res.Events, res.Usage, res.Summary, nil
	case AdapterCursor:
		res, err := cursorcli.Run(ctx, cursorcli.Spec{
			TaskID:       req.TaskID,
			RunID:        runID,
			Workdir:      dir,
			Instructions: req.Instructions,
			Simulate:     true,
		})
		if err != nil {
			return nil, nil, "", err
		}
		return res.Events, res.Usage, res.Summary, nil
	default:
		return nil, nil, "", fmt.Errorf("adapter %s not runnable in sandbox", req.Adapter)
	}
}

func (r *Runner) storeArtifacts(ctx context.Context, runID string, now time.Time, transcript, diff, commands string) ([]string, error) {
	exp := now.Add(TranscriptRetention)
	items := []Artifact{
		{RunID: runID, Kind: "transcript", ObjectKey: "runs/" + runID + "/transcript.jsonl", ExpiresAt: exp, Body: []byte(transcript)},
		{RunID: runID, Kind: "diff", ObjectKey: "runs/" + runID + "/diff.patch", ExpiresAt: exp, Body: []byte(diff)},
		{RunID: runID, Kind: "command_log", ObjectKey: "runs/" + runID + "/commands.log", ExpiresAt: exp, Body: []byte(commands)},
	}
	var keys []string
	for _, a := range items {
		if err := r.Blobs.Put(ctx, a); err != nil {
			return nil, err
		}
		keys = append(keys, a.ObjectKey)
	}
	return keys, nil
}

func encodeEvents(events any, stdout io.Writer) string {
	var b strings.Builder
	write := func(v any) {
		raw, err := json.Marshal(v)
		if err != nil {
			return
		}
		b.Write(raw)
		b.WriteByte('\n')
		if stdout != nil {
			_, _ = stdout.Write(append(raw, '\n'))
		}
	}
	switch v := events.(type) {
	case []claudecode.Event:
		for _, e := range v {
			write(e)
		}
	case []native.Event:
		for _, e := range v {
			write(e)
		}
	case []cursorcli.Event:
		for _, e := range v {
			write(e)
		}
	}
	return b.String()
}
