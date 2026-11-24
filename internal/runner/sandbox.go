package runner

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Sandbox is one isolated workspace for a run.
type Sandbox interface {
	Dir() string
	Env() []string
	SetEnv(env []string)
	Exec(ctx context.Context, name string, args ...string) (string, error)
	Destroy(ctx context.Context) error
}

// Provisioner creates sandboxes. Docker and fake implementations both satisfy it.
type Provisioner interface {
	Provision(ctx context.Context, name string) (Sandbox, error)
}

// FakeSandbox is a local directory used when Docker is not available (tests, CI).
type FakeSandbox struct {
	dir       string
	env       []string
	Log       []string
	Destroyed bool
}

func NewFakeProvisioner() *FakeProvisioner { return &FakeProvisioner{} }

type FakeProvisioner struct{}

func (p *FakeProvisioner) Provision(ctx context.Context, name string) (Sandbox, error) {
	_ = ctx
	dir, err := os.MkdirTemp("", "factory-sbx-"+sanitize(name)+"-")
	if err != nil {
		return nil, err
	}
	return &FakeSandbox{dir: dir}, nil
}

func (s *FakeSandbox) Dir() string         { return s.dir }
func (s *FakeSandbox) Env() []string       { return append([]string(nil), s.env...) }
func (s *FakeSandbox) SetEnv(env []string) { s.env = append([]string(nil), env...) }

func (s *FakeSandbox) Exec(ctx context.Context, name string, args ...string) (string, error) {
	s.Log = append(s.Log, strings.TrimSpace(name+" "+strings.Join(args, " ")))
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = s.dir
	cmd.Env = s.env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (s *FakeSandbox) Destroy(ctx context.Context) error {
	_ = ctx
	s.Destroyed = true
	return os.RemoveAll(s.dir)
}

// DockerProvisioner shells out to the docker CLI. It is not used in unit tests.
type DockerProvisioner struct {
	Bin     string
	Image   string
	Network string
}

func (p DockerProvisioner) bin() string {
	if p.Bin != "" {
		return p.Bin
	}
	return "docker"
}

func (p DockerProvisioner) image() string {
	if p.Image != "" {
		return p.Image
	}
	return "factory-sandbox:dev"
}

func (p DockerProvisioner) network() string {
	if p.Network != "" {
		return p.Network
	}
	return "none"
}

func (p DockerProvisioner) Provision(ctx context.Context, name string) (Sandbox, error) {
	args := DockerRunArgs(p.image(), name, p.network())
	cmd := exec.CommandContext(ctx, p.bin(), args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("docker run: %w: %s", err, out)
	}
	id := strings.TrimSpace(string(out))
	return &DockerSandbox{Bin: p.bin(), ID: id, Name: name}, nil
}

// DockerRunArgs is the create invocation. Env is applied later via docker exec -e
// from SandboxEnv only, so the host secret set is never passed through.
func DockerRunArgs(image, name, network string) []string {
	if network == "" {
		network = "none"
	}
	return []string{
		"run", "-d", "--name", name,
		"--network", network, // "none" until the egress proxy network is attached
		"--user", "10001:10001",
		"--cap-drop", "ALL",
		"--read-only",
		"--tmpfs", "/tmp:rw,nosuid,size=256m",
		"--tmpfs", "/workspace:rw,nosuid,size=2g",
		"-w", "/workspace",
		image,
		"sleep", "infinity",
	}
}

// DockerExecArgs runs a command with an explicit env, not the host environment.
func DockerExecArgs(container string, env []string, name string, args ...string) []string {
	out := []string{"exec", "-w", "/workspace"}
	for _, e := range env {
		out = append(out, "-e", e)
	}
	out = append(out, container, name)
	out = append(out, args...)
	return out
}

type DockerSandbox struct {
	Bin  string
	ID   string
	Name string
	env  []string
}

func (s *DockerSandbox) Dir() string         { return "/workspace" }
func (s *DockerSandbox) Env() []string       { return append([]string(nil), s.env...) }
func (s *DockerSandbox) SetEnv(env []string) { s.env = append([]string(nil), env...) }

func (s *DockerSandbox) Exec(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, s.Bin, DockerExecArgs(s.ID, s.env, name, args...)...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (s *DockerSandbox) Destroy(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, s.Bin, "rm", "-f", s.ID)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker rm: %w: %s", err, out)
	}
	return nil
}

func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return '-'
	}, strings.ToLower(s))
}
