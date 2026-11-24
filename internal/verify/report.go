package verify

import (
	"fmt"
	"strings"
)

const DefaultFixRounds = 2

// Finding is one scanner or check result.
type Finding struct {
	Scanner  string `json:"scanner"`
	Severity string `json:"severity"`
	File     string `json:"file,omitempty"`
	Rule     string `json:"rule,omitempty"`
	Message  string `json:"message"`
	Blocking bool   `json:"blocking"`
}

// Report is the verification verdict attached to the run and the PR body.
type Report struct {
	OK            bool      `json:"ok"`
	Blocked       bool      `json:"blocked"`
	Flagged       bool      `json:"flagged"`
	FixerEligible bool      `json:"fixer_eligible"`
	MaxFixRounds  int       `json:"max_fix_rounds"`
	Risk          string    `json:"risk"`
	Steps         []string  `json:"steps"`
	Findings      []Finding `json:"findings"`
	CIStatus      string    `json:"ci_status,omitempty"`
	Summary       string    `json:"summary"`
}

// Input is what the workflow knows without a live sandbox.
type Input struct {
	TaskID          string
	Diff            string
	Mode            string
	Attempt         int
	Paths           []string
	CIStatus        string
	HasDevcontainer bool
}

// Run executes the pipeline with fakes. Scanner binaries are not required.
func Run(in Input) Report {
	rep := Report{OK: true, MaxFixRounds: DefaultFixRounds, Steps: []string{"setup", "build", "lint", "typecheck", "test", "diff-scope", "gitleaks", "semgrep", "osv", "trivy"}}
	if in.Mode == "verify-fail" && in.Attempt == 0 {
		rep.OK = false
		rep.FixerEligible = true
		rep.Findings = append(rep.Findings, Finding{Scanner: "test", Severity: "high", Message: "tests failed"})
	}
	rep.Findings = append(rep.Findings, scanDiff(in.Diff)...)
	if in.Mode == "secret" {
		rep.Findings = append(rep.Findings, Finding{Scanner: "gitleaks", Severity: "critical", Rule: "generic-api-key", Message: "secret in diff", Blocking: true})
	}
	if in.Mode == "semgrep" {
		sev := "high"
		blocking := false
		if in.Attempt == 0 {
			rep.OK = false
			rep.FixerEligible = true
		}
		rep.Findings = append(rep.Findings, Finding{Scanner: "semgrep", Severity: sev, Rule: "go.lang.security.audit", Message: "semgrep high finding", Blocking: blocking, File: "changed.go"})
		if in.Attempt > 0 {
			rep.Flagged = true
		}
	}
	if in.Mode == "ci-red" || in.CIStatus == "red" {
		rep.CIStatus = "red"
		rep.OK = false
		if in.Attempt < DefaultFixRounds {
			rep.FixerEligible = true
		}
		rep.Findings = append(rep.Findings, Finding{Scanner: "ci", Severity: "high", Message: "code-host check failed"})
	}
	applyPolicy(&rep, in)
	return rep
}

func scanDiff(diff string) []Finding {
	var out []Finding
	low := strings.ToLower(diff)
	if strings.Contains(diff, "AKIA") || strings.Contains(low, "begin private key") || strings.Contains(diff, "ghp_") {
		out = append(out, Finding{Scanner: "gitleaks", Severity: "critical", Rule: "secret", Message: "secret in diff", Blocking: true})
	}
	if strings.Contains(diff, "eval(") {
		out = append(out, Finding{Scanner: "semgrep", Severity: "high", Rule: "dangerous-eval", Message: "semgrep high finding", File: "changed.go"})
	}
	if strings.Contains(low, "cve-2024-") && strings.Contains(low, "critical") {
		out = append(out, Finding{Scanner: "osv", Severity: "critical", Message: "known critical dependency vulnerability", Blocking: true})
	} else if strings.Contains(low, "cve-") {
		out = append(out, Finding{Scanner: "osv", Severity: "medium", Message: "dependency vulnerability flagged"})
	}
	if strings.Contains(low, "trivy:critical") {
		out = append(out, Finding{Scanner: "trivy", Severity: "critical", Message: "trivy critical finding", Blocking: true})
	} else if strings.Contains(low, "trivy:") {
		out = append(out, Finding{Scanner: "trivy", Severity: "low", Message: "trivy finding flagged"})
	}
	return out
}

func applyPolicy(rep *Report, in Input) {
	for _, f := range rep.Findings {
		if f.Blocking || f.Severity == "critical" || (f.Scanner == "gitleaks") {
			rep.Blocked = true
			rep.OK = false
			rep.FixerEligible = false
		}
		if f.Scanner == "semgrep" && f.Severity == "high" {
			rep.Flagged = true
		}
		if !f.Blocking && (f.Severity == "medium" || f.Severity == "low" || f.Severity == "high") && f.Scanner != "test" && f.Scanner != "ci" {
			rep.Flagged = true
		}
	}
	rep.Risk = score(rep, in)
	if rep.Blocked {
		rep.Summary = "blocked: " + firstMessage(rep.Findings)
		return
	}
	if !rep.OK {
		rep.Summary = "verification failed: " + firstMessage(rep.Findings)
		return
	}
	if rep.Flagged {
		rep.Summary = "flagged findings; pull request may open"
		return
	}
	rep.Summary = "verification passed"
}

func score(rep *Report, in Input) string {
	if rep.Blocked || rep.CIStatus == "red" {
		return "high"
	}
	for _, p := range in.Paths {
		if strings.Contains(p, "migrations/") || strings.Contains(p, "auth/") {
			return "high"
		}
	}
	for _, f := range rep.Findings {
		if f.Severity == "high" || f.Severity == "critical" {
			return "high"
		}
		if f.Severity == "medium" {
			return "medium"
		}
	}
	if len(in.Diff) > 8000 {
		return "medium"
	}
	return "low"
}

func firstMessage(fs []Finding) string {
	if len(fs) == 0 {
		return "check failed"
	}
	return fs[0].Message
}

// Body renders the PR description. Risk never authorizes a merge.
func Body(task string, rep Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Opened by the factory for %s. A human merges this pull request.\n\n", task)
	fmt.Fprintf(&b, "Risk: %s\n\n", rep.Risk)
	fmt.Fprintf(&b, "Verification: %s\n", rep.Summary)
	if len(rep.Findings) == 0 {
		b.WriteString("\nNo scanner findings.\n")
	} else {
		b.WriteString("\nFindings:\n")
		for _, f := range rep.Findings {
			fmt.Fprintf(&b, "- %s %s: %s\n", f.Scanner, f.Severity, f.Message)
		}
	}
	b.WriteString("\nLabel: risk/" + rep.Risk + "\n")
	return b.String()
}
