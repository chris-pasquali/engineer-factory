package router

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Request is everything the router needs. No network.
type Request struct {
	TaskID         string
	Title          string
	Body           string
	Repo           string
	Classification string
	Labels         []string
	Paths          []string
	BudgetCapUSD   float64
	Role           string
}

// Decision is the route. Rejected means policy blocked the provider before any spend.
type Decision struct {
	Difficulty   int
	Tier         string
	TaskType     string
	Risk         string
	Confidence   float64
	NeedsPlan    bool
	Rationale    string
	Profile      string
	Workflow     string
	Model        string
	Provider     string
	SelfHosted   bool
	RunBudgetUSD float64
	Ladder       []string
	VirtualKey   string
	Rejected     bool
	Reason       string
	Rule         string
}

type fileRoute struct {
	Routing struct {
		Rules []rule `yaml:"rules"`
	} `yaml:"routing"`
}

type rule struct {
	Name   string   `yaml:"name"`
	When   when     `yaml:"when"`
	Use    use      `yaml:"use"`
	Ladder []string `yaml:"ladder"`
}

type when struct {
	TaskType   []string `yaml:"task_type"`
	Difficulty struct {
		LTE *int `yaml:"lte"`
		GTE *int `yaml:"gte"`
	} `yaml:"difficulty"`
	PathPrefix []string `yaml:"path_prefix"`
	Repo       string   `yaml:"repo"`
}

type use struct {
	Profile   string  `yaml:"profile"`
	Tier      string  `yaml:"tier"`
	Workflow  string  `yaml:"workflow"`
	BudgetUSD float64 `yaml:"budget_usd"`
}

type tierFile struct {
	Tiers map[string][]tierModel `yaml:"tiers"`
	Roles map[string]string      `yaml:"roles"`
}

type tierModel struct {
	Provider   string `yaml:"provider"`
	Model      string `yaml:"model"`
	SelfHosted bool   `yaml:"self_hosted"`
}

// Decide classifies, matches the first routing rule, then picks an allowed model.
func Decide(in Request) (Decision, error) {
	class := Classify(in, nil)
	rules, err := loadRules()
	if err != nil {
		return Decision{}, err
	}
	tiers, err := loadTiers()
	if err != nil {
		return Decision{}, err
	}
	matched, ok := firstMatch(rules, class, in)
	if !ok {
		matched = rule{Name: "builtin-default", Use: use{Profile: "claude-code-std", Tier: class.Tier, BudgetUSD: 2}, Ladder: []string{"T2", "T3", "human"}}
	}
	tierName := matched.Use.Tier
	if tierName == "" {
		tierName = class.Tier
	}
	if o, ok := tierOverride(in.Labels); ok {
		tierName = o
	}
	role := in.Role
	if role == "" {
		role = "implementer"
	}
	if mapped, ok := tiers.Roles[role]; ok && role != "implementer" && !hasOverride(in.Labels) {
		tierName = mapped
	}
	model, prov, self, err := pickModel(tiers, tierName, in.Classification)
	d := Decision{
		Difficulty:   class.Difficulty,
		Tier:         tierName,
		TaskType:     class.TaskType,
		Risk:         class.Risk,
		Confidence:   class.Confidence,
		NeedsPlan:    class.NeedsPlan || matched.Use.Workflow == "plan-then-execute",
		Rationale:    class.Rationale,
		Profile:      matched.Use.Profile,
		Workflow:     matched.Use.Workflow,
		RunBudgetUSD: matched.Use.BudgetUSD,
		Ladder:       append([]string(nil), matched.Ladder...),
		Rule:         matched.Name,
	}
	if err != nil {
		d.Rejected = true
		d.Reason = err.Error()
		return d, nil
	}
	d.Model = model
	d.Provider = prov
	d.SelfHosted = self
	cap := in.BudgetCapUSD
	key := DefaultLedger().Issue(in.TaskID, "r1", cap)
	d.VirtualKey = key.Token
	if cap > 0 && d.RunBudgetUSD > cap {
		d.Rejected = true
		d.Reason = "run budget exceeds per-task cap"
	}
	if len(d.Ladder) == 0 {
		d.Ladder = []string{"T2", "human"}
	}
	return d, nil
}

func pickModel(tf tierFile, tier, classification string) (model, provider string, self bool, err error) {
	list := tf.Tiers[tier]
	if len(list) == 0 {
		return "", "", false, fmt.Errorf("tier %s has no models", tier)
	}
	byName := map[string]Provider{}
	for _, p := range DefaultProviders() {
		byName[p.Name] = p
	}
	var skipped []string
	for _, m := range list {
		p, ok := byName[m.Provider]
		if !ok {
			skipped = append(skipped, m.Provider)
			continue
		}
		if m.SelfHosted {
			p.SelfHosted = true
		}
		if err := Allow(classification, p); err != nil {
			skipped = append(skipped, p.Name)
			continue
		}
		return m.Model, p.Name, p.SelfHosted || m.SelfHosted, nil
	}
	return "", "", false, fmt.Errorf("no allowed provider in %s for %s (skipped %s)", tier, classificationOr(classification), strings.Join(skipped, ","))
}

func classificationOr(c string) string {
	if c == "" {
		return "confidential"
	}
	return c
}

func firstMatch(rules []rule, class Classification, in Request) (rule, bool) {
	for _, r := range rules {
		if match(r.When, class, in) {
			return r, true
		}
	}
	return rule{}, false
}

func match(w when, class Classification, in Request) bool {
	if len(w.TaskType) > 0 && !contains(w.TaskType, class.TaskType) {
		return false
	}
	if w.Difficulty.LTE != nil && class.Difficulty > *w.Difficulty.LTE {
		return false
	}
	if w.Difficulty.GTE != nil && class.Difficulty < *w.Difficulty.GTE {
		return false
	}
	if len(w.PathPrefix) > 0 {
		hit := false
		for _, path := range in.Paths {
			for _, pre := range w.PathPrefix {
				if strings.Contains(path, pre) {
					hit = true
				}
			}
		}
		if !hit {
			return false
		}
	}
	if w.Repo != "" && !glob(w.Repo, in.Repo) {
		return false
	}
	return true
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func glob(pattern, name string) bool {
	if strings.HasSuffix(pattern, "*") {
		return strings.HasPrefix(name, strings.TrimSuffix(pattern, "*"))
	}
	return pattern == name
}

// Climb returns the next ladder rung. The last rung is human.
func Climb(ladder []string, current string) (next string, human bool) {
	if len(ladder) == 0 {
		ladder = []string{"T2", "human"}
	}
	idx := -1
	for i, rung := range ladder {
		if strings.EqualFold(rung, current) {
			idx = i
			break
		}
	}
	var n string
	if idx >= 0 && idx+1 < len(ladder) {
		n = ladder[idx+1]
	} else if idx < 0 {
		n = ladder[0]
	} else {
		n = "human"
	}
	return n, strings.EqualFold(n, "human")
}

func loadRules() ([]rule, error) {
	b, err := readConfig("default.yaml")
	if err != nil {
		return nil, err
	}
	var f fileRoute
	if err := yaml.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	if len(f.Routing.Rules) == 0 {
		return nil, fmt.Errorf("routing rules empty")
	}
	return f.Routing.Rules, nil
}

func loadTiers() (tierFile, error) {
	b, err := readConfig("tiers.yaml")
	if err != nil {
		return tierFile{}, err
	}
	var tf tierFile
	if err := yaml.Unmarshal(b, &tf); err != nil {
		return tierFile{}, err
	}
	return tf, nil
}

func readConfig(name string) ([]byte, error) {
	var last error
	for _, dir := range []string{"routing", "../routing", "../../routing"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			last = err
			continue
		}
		return b, nil
	}
	return nil, fmt.Errorf("read routing/%s: %w", name, last)
}
