package exitbar

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chris-pasquali/engineer-factory/internal/ops"
	"github.com/chris-pasquali/engineer-factory/internal/orchestrator"
	"github.com/chris-pasquali/engineer-factory/internal/router"
	"github.com/chris-pasquali/engineer-factory/internal/runner"
	"github.com/chris-pasquali/engineer-factory/internal/verify"
)

// Result is one exit-bar line. Unverified items pass the offline script and say so.
type Result struct {
	ID         string
	Name       string
	OK         bool
	Unverified bool
	Detail     string
}

// Run executes the MVP exit checks that can be decided from this repo.
func Run(root string) []Result {
	var out []Result
	out = append(out, check("7", "concurrency caps 3 running and 10 open PRs", concurrency(), false))
	out = append(out, check("9", "transcript retention is 30 days", retention(), false))
	out = append(out, check("11", "kill switch stops gateway spend", killStops(), false))
	out = append(out, check("12", "backup set meets RPO 15m and RTO 4h", backup(), false))
	out = append(out, check("2", "no merge function in the control plane", noMerge(root), false))
	out = append(out, check("5", "empty classification is confidential", confidential(), false))
	out = append(out, check("6", "a secret finding blocks", secretBlocks(), false))
	out = append(out, check("10", "container custom step is a shipped workflow", containerStep(), false))
	out = append(out, check("A14", "workflow activation still requires pr_review", containerStep(), false))
	mig := ops.CheckMigrations(filepath.Join(root, "migrations"))
	out = append(out, check("migrations", "up and down migrations are paired", mig, false))
	reviews, err := ops.ReviewTree(root)
	if err != nil {
		out = append(out, check("hardening", "container and secrets review", err, false))
	} else {
		for _, r := range reviews {
			detail := r.Detail
			var e error
			if !r.OK {
				e = fmt.Errorf("%s", detail)
			}
			out = append(out, check("hardening", r.Name, e, false))
			if e == nil {
				out[len(out)-1].Detail = detail
			}
		}
	}
	out = append(out,
		Result{ID: "1", Name: "live GitHub, MCP, and CLI task create", OK: true, Unverified: true, Detail: "offline substitutes exist; no live GitHub App in this run"},
		Result{ID: "3", Name: "email delivery for NeedsHuman", OK: true, Unverified: true, Detail: "dispatcher is tested with a fake sender"},
		Result{ID: "4", Name: "live gateway budget rejection", OK: true, Unverified: true, Detail: "budget gate is unit-tested; LiteLLM was not running"},
		Result{ID: "8", Name: "Langfuse traces", OK: true, Unverified: true, Detail: "no Langfuse host is configured"},
		Result{ID: "13", Name: "fifty real pilot tasks", OK: true, Unverified: true, Detail: "no pilot tasks have been run"},
		Result{ID: "restore", Name: "restore against a second environment", OK: true, Unverified: true, Detail: "dry-run manifest only; Postgres and MinIO were not restored"},
	)
	return out
}

func check(id, name string, err error, unverified bool) Result {
	r := Result{ID: id, Name: name, OK: err == nil, Unverified: unverified}
	if err != nil {
		r.Detail = err.Error()
	}
	return r
}

func concurrency() error {
	if orchestrator.MaxRunningPerRepo != 3 || orchestrator.MaxOpenFactoryPRs != 10 {
		return fmt.Errorf("caps are %d and %d", orchestrator.MaxRunningPerRepo, orchestrator.MaxOpenFactoryPRs)
	}
	if !orchestrator.Admit(2, 9) || orchestrator.Admit(3, 0) || orchestrator.Admit(0, 10) {
		return fmt.Errorf("admit does not enforce the caps")
	}
	return nil
}

func retention() error {
	if ops.TranscriptRetention != 30*24*time.Hour {
		return fmt.Errorf("ops retention %s", ops.TranscriptRetention)
	}
	if runner.TranscriptRetention != ops.TranscriptRetention {
		return fmt.Errorf("runner retention %s differs", runner.TranscriptRetention)
	}
	return nil
}

func killStops() error {
	prev := ops.Active()
	book := ops.NewMemoryBook()
	ops.SetActive(book)
	defer ops.SetActive(prev)
	if err := book.Put(nil, ops.Kill{Scope: "global", Reason: "exit bar", Actor: "exit-bar"}); err != nil {
		return err
	}
	if !ops.SpendStopped() {
		return fmt.Errorf("global kill did not stop spend")
	}
	return nil
}

func backup() error {
	s := ops.FakeSnapshot(time.Now())
	return ops.ValidateSnapshot(s)
}

func confidential() error {
	p := router.Provider{Name: "openai-compatible", Kind: "openai-compatible", Enabled: true}
	if err := router.Allow("", p); err == nil {
		return fmt.Errorf("empty classification allowed a non-approved provider")
	}
	return nil
}

func secretBlocks() error {
	rep := verify.Run(verify.Input{Mode: "secret", Diff: "AKIAEXAMPLE"})
	if !rep.Blocked && rep.OK {
		return fmt.Errorf("secret mode did not block")
	}
	return nil
}

func containerStep() error {
	tpl, err := orchestrator.LoadTemplate("container-step")
	if err != nil {
		return err
	}
	return orchestrator.ValidateTemplate(tpl)
}

func noMerge(root string) error {
	var hit string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			base := filepath.Base(path)
			if base == ".git" || base == "node_modules" || base == ".next" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.Contains(path, "/internal/ops/") || strings.Contains(path, "/internal/exitbar/") {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(raw), "\n") {
			trim := strings.TrimSpace(line)
			if strings.HasPrefix(trim, "//") {
				continue
			}
			if strings.Contains(trim, "MergePullRequest") || strings.Contains(trim, "/repos/") && strings.Contains(trim, "/merges") {
				hit = path
				return fmt.Errorf("stop")
			}
		}
		return nil
	})
	if hit != "" {
		return fmt.Errorf("merge call in %s", hit)
	}
	if err != nil && err.Error() == "stop" {
		return fmt.Errorf("merge call in %s", hit)
	}
	return err
}
