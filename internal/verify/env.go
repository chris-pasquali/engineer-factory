package verify

import "strings"

// EnvPlan is how the sandbox should be built. Docker is not started here.
type EnvPlan struct {
	Source string
	Image  string
	Setup  []string
}

// Environment prefers a devcontainer, then factory.yaml image and setup.
func Environment(files []string, image string, setup []string) EnvPlan {
	for _, f := range files {
		if strings.Contains(f, ".devcontainer/") || strings.HasSuffix(f, ".devcontainer.json") {
			return EnvPlan{Source: "devcontainer", Image: image, Setup: setup}
		}
	}
	if image == "" {
		image = "factory-sandbox:dev"
	}
	if len(setup) == 0 {
		setup = []string{"go test ./..."}
	}
	return EnvPlan{Source: "factory.yaml", Image: image, Setup: setup}
}

// InitDraft is the factory.yaml a `factory repo init` would open. It does not call GitHub.
func InitDraft(repo string) (yaml string, classification string, readiness int) {
	classification = "confidential"
	readiness = 40
	yaml = "repo: " + repo + "\nclassification: confidential\nverification:\n  steps: [setup, build, lint, typecheck, test]\nscanners: [gitleaks, semgrep, osv, trivy]\nmerge: never\n"
	return yaml, classification, readiness
}

// Readiness adds points when a devcontainer or tests are present. 100 is not claimed from fakes.
func Readiness(files []string, base int) int {
	score := base
	for _, f := range files {
		if strings.Contains(f, ".devcontainer") {
			score += 20
		}
		if strings.HasSuffix(f, "_test.go") || strings.Contains(f, "factory.yaml") {
			score += 10
		}
	}
	if score > 100 {
		return 100
	}
	return score
}
