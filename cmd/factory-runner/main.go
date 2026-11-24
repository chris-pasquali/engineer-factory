package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/chris-pasquali/engineer-factory/internal/gateway"
	"github.com/chris-pasquali/engineer-factory/internal/runner"
)

func main() {
	var (
		taskID   = flag.String("task", "local-task", "task id used in the branch name")
		title    = flag.String("title", "fixture run", "commit subject")
		repo     = flag.String("repo", "tests/fixtures/repos/hello-fix", "local path or git URL to clone")
		adapter  = flag.String("adapter", runner.AdapterClaude, "claude-code, native, cursor-cli, cursor-cloud")
		sandbox  = flag.String("sandbox", envOr("FACTORY_SANDBOX", "fake"), "fake or docker")
		allow    = flag.Bool("allow-cursor-cloud", false, "repo.allow_cursor_cloud")
		retain   = flag.Bool("retain", false, "run the 30-day retention pass against the configured blob store")
		simulate = flag.Bool("simulate-adapters", true, "do not invoke real claude/cursor CLIs")
	)
	flag.Parse()

	blobs := runner.NewMemoryBlobs()
	if *retain {
		// This process does not have the live bucket mounted. Chris runs retention
		// where MinIO credentials exist; CI checks the same Retain function in unit tests.
		n, err := runner.Retain(context.Background(), blobs, time.Now().UTC())
		if err != nil {
			fmt.Fprintf(os.Stderr, "retain: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("retention pass complete; deleted=%d (empty in-memory store on this process)\n", n)
		return
	}

	prov, git, err := backend(*sandbox)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	gw := envOr("SPIKE_GATEWAY_URL", "http://127.0.0.1:4000")
	key := envOr("SPIKE_VIRTUAL_KEY", gateway.IssueVirtualKey(*taskID))
	gitToken := os.Getenv("FACTORY_GIT_TOKEN")
	if gitToken == "" {
		gitToken = "ghs_local_fixture_not_a_github_token"
		fmt.Fprintln(os.Stderr, "FACTORY_GIT_TOKEN unset; using a local placeholder. A real push needs a short-lived installation token.")
	}

	res, err := (&runner.Runner{
		Sandbox: prov,
		Git:     git,
		Blobs:   blobs,
		Stdout:  os.Stdout,
	}).Execute(context.Background(), runner.Request{
		TaskID:           *taskID,
		Title:            *title,
		Instructions:     *title,
		RepoPath:         *repo,
		Adapter:          *adapter,
		AllowCursorCloud: *allow,
		GatewayURL:       gw,
		VirtualKey:       key,
		GitToken:         gitToken,
		ProxyURL:         os.Getenv("FACTORY_EGRESS_PROXY"),
		HostEnv:          os.Environ(),
		SimulateAdapters: *simulate,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "runner: %v\n", err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(res)
	if *sandbox == "fake" {
		fmt.Fprintln(os.Stderr, "sandbox=fake: branch push was recorded in-process, not sent to GitHub, and no container was started.")
	}
}

func backend(kind string) (runner.Provisioner, runner.Git, error) {
	switch kind {
	case "fake":
		return runner.NewFakeProvisioner(), &runner.FakeGit{}, nil
	case "docker":
		if _, err := os.Stat("/var/run/docker.sock"); err != nil && os.Getenv("DOCKER_HOST") == "" {
			return nil, nil, fmt.Errorf("docker sandbox requested but no docker socket was found; refusing to pretend a container ran")
		}
		return runner.DockerProvisioner{
			Image:   envOr("FACTORY_SANDBOX_IMAGE", "factory-sandbox:dev"),
			Network: envOr("FACTORY_SANDBOX_NETWORK", "none"),
		}, runner.CLIGit{}, nil
	default:
		return nil, nil, fmt.Errorf("unknown sandbox %q", kind)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
