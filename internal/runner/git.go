package runner

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Git prepares a worktree and pushes a factory branch.
// It has no method that opens or merges a pull request.
type Git interface {
	Clone(ctx context.Context, src, dest string) error
	CheckoutNewBranch(ctx context.Context, dest, branch string) error
	Diff(ctx context.Context, dest string) (string, error)
	CommitAll(ctx context.Context, dest, message string) error
	Push(ctx context.Context, dest, branch, gitToken string) error
}

// FakeGit records pushes. OpenPR is intentionally absent.
type FakeGit struct {
	Pushes    []string
	TokenSeen string
}

func (g *FakeGit) Clone(ctx context.Context, src, dest string) error {
	_ = ctx
	return copyTree(src, dest)
}

func (g *FakeGit) CheckoutNewBranch(ctx context.Context, dest, branch string) error {
	_ = ctx
	_ = dest
	if branch == "" {
		return fmt.Errorf("empty branch")
	}
	return nil
}

func (g *FakeGit) Diff(ctx context.Context, dest string) (string, error) {
	_ = ctx
	b, err := os.ReadFile(filepath.Join(dest, "hello.go"))
	if err != nil {
		return "", err
	}
	return "diff --git a/hello.go b/hello.go\n" + string(b), nil
}

func (g *FakeGit) CommitAll(ctx context.Context, dest, message string) error {
	_ = ctx
	_ = dest
	if strings.TrimSpace(message) == "" {
		return fmt.Errorf("empty commit message")
	}
	return nil
}

func (g *FakeGit) Push(ctx context.Context, dest, branch, gitToken string) error {
	_ = ctx
	_ = dest
	if gitToken == "" {
		return fmt.Errorf("refusing push without scoped git token")
	}
	g.TokenSeen = gitToken
	g.Pushes = append(g.Pushes, branch)
	return nil
}

// CLIGit uses the git binary. The token is passed only as an http extraheader
// for the push, not written into a stored credential helper.
type CLIGit struct{}

func (g CLIGit) Clone(ctx context.Context, src, dest string) error {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "git", "clone", "--depth", "1", src, dest)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git clone: %w: %s", err, out)
	}
	return nil
}

func (g CLIGit) CheckoutNewBranch(ctx context.Context, dest, branch string) error {
	cmd := exec.CommandContext(ctx, "git", "checkout", "-b", branch)
	cmd.Dir = dest
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git checkout: %w: %s", err, out)
	}
	return nil
}

func (g CLIGit) Diff(ctx context.Context, dest string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "diff")
	cmd.Dir = dest
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git diff: %w: %s", err, out)
	}
	return string(out), nil
}

func (g CLIGit) CommitAll(ctx context.Context, dest, message string) error {
	add := exec.CommandContext(ctx, "git", "add", "-A")
	add.Dir = dest
	if out, err := add.CombinedOutput(); err != nil {
		return fmt.Errorf("git add: %w: %s", err, out)
	}
	cmd := exec.CommandContext(ctx, "git", "-c", "user.email=factory@localhost", "-c", "user.name=factory", "commit", "-m", message)
	cmd.Dir = dest
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git commit: %w: %s", err, out)
	}
	return nil
}

func (g CLIGit) Push(ctx context.Context, dest, branch, gitToken string) error {
	if gitToken == "" {
		return fmt.Errorf("refusing push without scoped git token")
	}
	// Header is process-local. The token is not stored in the repo config.
	cmd := exec.CommandContext(ctx, "git", "-c", "http.extraheader=AUTHORIZATION: bearer "+gitToken, "push", "origin", "HEAD:"+branch)
	cmd.Dir = dest
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git push: %w: %s", err, out)
	}
	return nil
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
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
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
}
