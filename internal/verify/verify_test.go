package verify_test

import (
	"strings"
	"testing"

	"github.com/chris-pasquali/engineer-factory/internal/verify"
)

func TestSecretBlocksPR(t *testing.T) {
	rep := verify.Run(verify.Input{Diff: "const key = \"AKIAIOSFODNN7EXAMPLE\""})
	if !rep.Blocked || rep.FixerEligible || rep.Risk != "high" {
		t.Fatalf("%+v", rep)
	}
	if !strings.Contains(verify.Body("task", rep), "gitleaks") {
		t.Fatal(verify.Body("task", rep))
	}
}

func TestSemgrepHighFixerThenFlag(t *testing.T) {
	first := verify.Run(verify.Input{Mode: "semgrep"})
	if first.OK || !first.FixerEligible {
		t.Fatalf("%+v", first)
	}
	second := verify.Run(verify.Input{Mode: "semgrep", Attempt: 1})
	if !second.OK || !second.Flagged || second.Blocked {
		t.Fatalf("%+v", second)
	}
	body := verify.Body("task", second)
	if !strings.Contains(body, "semgrep") || !strings.Contains(body, "Risk:") {
		t.Fatal(body)
	}
}

func TestCIRedBoundedFixer(t *testing.T) {
	r0 := verify.Run(verify.Input{Mode: "ci-red", Attempt: 0})
	r1 := verify.Run(verify.Input{Mode: "ci-red", Attempt: 1})
	r2 := verify.Run(verify.Input{Mode: "ci-red", Attempt: 2})
	if !r0.FixerEligible || !r1.FixerEligible || r2.FixerEligible || r2.OK {
		t.Fatalf("%+v %+v %+v", r0, r1, r2)
	}
}

func TestCriticalOSVBlocks(t *testing.T) {
	rep := verify.Run(verify.Input{Diff: "CVE-2024-1234 critical"})
	if !rep.Blocked {
		t.Fatalf("%+v", rep)
	}
	flagged := verify.Run(verify.Input{Diff: "CVE-2021-1 moderate"})
	if flagged.Blocked || !flagged.Flagged {
		t.Fatalf("%+v", flagged)
	}
}

func TestEnvAndInit(t *testing.T) {
	env := verify.Environment([]string{".devcontainer/devcontainer.json"}, "img", nil)
	if env.Source != "devcontainer" {
		t.Fatal(env.Source)
	}
	env = verify.Environment(nil, "", nil)
	if env.Source != "factory.yaml" || env.Image == "" {
		t.Fatalf("%+v", env)
	}
	yaml, class, score := verify.InitDraft("acme/pilot")
	if class != "confidential" || !strings.Contains(yaml, "merge: never") || score < 1 {
		t.Fatalf("%s %s %d", yaml, class, score)
	}
}
