package router

import (
	"strings"
)

// Classification is the difficulty estimate for one task.
type Classification struct {
	Difficulty int
	Tier       string
	TaskType   string
	Risk       string
	Confidence float64
	NeedsPlan  bool
	Rationale  string
	EstFiles   int
}

// Classify combines explicit overrides and heuristics. An LLM classifier is optional
// and only used when Classifier is set; tests leave it nil.
func Classify(in Request, llm Classifier) Classification {
	c := heuristic(in)
	if override, ok := tierOverride(in.Labels); ok {
		c.Tier = override
		c.Difficulty = tierDifficulty(override)
		c.Confidence = 1
		c.Rationale = "explicit tier override"
	}
	if llm != nil {
		if extra, err := llm(in); err == nil {
			if extra.Difficulty > c.Difficulty && c.Confidence < 1 {
				c.Difficulty = extra.Difficulty
				c.Tier = TierFor(c.Difficulty)
			}
			if extra.TaskType != "" {
				c.TaskType = extra.TaskType
			}
			if extra.NeedsPlan {
				c.NeedsPlan = true
			}
			if extra.Rationale != "" {
				c.Rationale = c.Rationale + "; " + extra.Rationale
			}
		}
	}
	if c.Confidence < 0.5 && c.Difficulty < 3 && !hasOverride(in.Labels) {
		c.Difficulty++
		c.Tier = TierFor(c.Difficulty)
		c.Rationale += "; low confidence bumped one tier"
	}
	for _, p := range in.Paths {
		if strings.Contains(p, "migrations/") {
			if c.Difficulty < 2 {
				c.Difficulty = 2
				c.Tier = TierFor(c.Difficulty)
			}
			c.NeedsPlan = true
			c.Rationale += "; migrations path"
		}
	}
	return c
}

// Classifier is the optional cheap-model hook. The default path does not call a network.
type Classifier func(Request) (Classification, error)

func heuristic(in Request) Classification {
	text := strings.ToLower(in.Title + "\n" + in.Body)
	c := Classification{Difficulty: 1, Tier: "T1", TaskType: "bugfix", Risk: "low", Confidence: 0.7, Rationale: "default standard task"}
	switch {
	case containsAny(text, "typo", "rename", "changelog", "docs", "dependency bump", "dep bump"):
		c = Classification{Difficulty: 0, Tier: "T0", TaskType: "chore", Risk: "low", Confidence: 0.8, Rationale: "chore keywords"}
	case containsAny(text, "architecture", "refactor", "concurrency", "deadlock"):
		c = Classification{Difficulty: 3, Tier: "T3", TaskType: "feature", Risk: "high", Confidence: 0.75, NeedsPlan: true, Rationale: "complex keywords"}
	case containsAny(text, "security", "auth bypass", "rce", "secret"):
		c = Classification{Difficulty: 3, Tier: "T3", TaskType: "security-fix", Risk: "high", Confidence: 0.7, NeedsPlan: true, Rationale: "security keywords"}
	case containsAny(text, "stack trace", "panic:", "goroutine"):
		c = Classification{Difficulty: 2, Tier: "T2", TaskType: "bugfix", Risk: "medium", Confidence: 0.7, Rationale: "stack trace"}
	}
	if len(in.Title) < 8 && len(in.Body) < 20 {
		c.Confidence = 0.4
	}
	if len(in.Paths) >= 4 {
		if c.Difficulty < 2 {
			c.Difficulty = 2
			c.Tier = TierFor(c.Difficulty)
		}
		c.EstFiles = len(in.Paths)
	}
	return c
}

func TierFor(difficulty int) string {
	switch {
	case difficulty <= 0:
		return "T0"
	case difficulty == 1:
		return "T1"
	case difficulty == 2:
		return "T2"
	default:
		return "T3"
	}
}

func tierDifficulty(tier string) int {
	switch tier {
	case "T0":
		return 0
	case "T1":
		return 1
	case "T2":
		return 2
	default:
		return 3
	}
}

func tierOverride(labels []string) (string, bool) {
	for _, l := range labels {
		l = strings.ToLower(strings.TrimSpace(l))
		switch l {
		case "factory:tier-0", "factory:tier-1", "factory:tier-2", "factory:tier-3":
			return "T" + strings.TrimPrefix(l, "factory:tier-"), true
		}
	}
	return "", false
}

func hasOverride(labels []string) bool {
	_, ok := tierOverride(labels)
	return ok
}

func containsAny(text string, parts ...string) bool {
	for _, p := range parts {
		if strings.Contains(text, p) {
			return true
		}
	}
	return false
}
