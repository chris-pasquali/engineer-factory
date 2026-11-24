package router

import "fmt"

// Provider is a model vendor the router may select.
type Provider struct {
	Name          string
	Kind          string // anthropic, openai, openai-compatible, ollama
	SelfHosted    bool
	ZeroRetention bool
	NoTraining    bool
	Approved      bool
	Enabled       bool
}

// DefaultProviders is the Phase 1 catalog. Approved cloud vendors are zero-retention.
func DefaultProviders() []Provider {
	return []Provider{
		{Name: "anthropic", Kind: "anthropic", ZeroRetention: true, NoTraining: true, Approved: true, Enabled: true},
		{Name: "openai", Kind: "openai", ZeroRetention: true, NoTraining: true, Approved: true, Enabled: true},
		{Name: "openai-compatible", Kind: "openai-compatible", Enabled: true},
		{Name: "ollama", Kind: "ollama", SelfHosted: true, ZeroRetention: true, NoTraining: true, Approved: true, Enabled: true},
	}
}

// Allow reports whether a provider may see a repo at this classification.
// Classification is enforced before cost. Empty classification is confidential.
func Allow(classification string, p Provider) error {
	if !p.Enabled {
		return fmt.Errorf("provider %s is disabled", p.Name)
	}
	if classification == "" {
		classification = "confidential"
	}
	switch classification {
	case "public":
		return nil
	case "internal":
		if p.SelfHosted || (p.ZeroRetention && p.NoTraining) {
			return nil
		}
		return fmt.Errorf("internal repo cannot use %s", p.Name)
	case "confidential":
		if p.SelfHosted {
			return nil
		}
		if p.Approved && p.ZeroRetention && p.NoTraining {
			return nil
		}
		return fmt.Errorf("confidential repo cannot use non-approved provider %s", p.Name)
	case "restricted":
		if p.SelfHosted {
			return nil
		}
		return fmt.Errorf("restricted repo requires a self-hosted model, not %s", p.Name)
	default:
		return fmt.Errorf("unknown classification %q", classification)
	}
}

// AllowReviewer permits a cross-vendor reviewer when both providers are zero-retention.
func AllowReviewer(classification string, implementer, reviewer Provider) error {
	if err := Allow(classification, reviewer); err != nil {
		return err
	}
	if classification == "public" || classification == "" {
		return nil
	}
	if implementer.Name != reviewer.Name && !(implementer.ZeroRetention && reviewer.ZeroRetention) {
		return fmt.Errorf("cross-vendor reviewer %s requires zero-retention on both sides", reviewer.Name)
	}
	return nil
}

// Strictest returns the higher classification of two labels.
func Strictest(a, b string) string {
	rank := map[string]int{"": 2, "public": 0, "internal": 1, "confidential": 2, "restricted": 3}
	if rank[b] > rank[a] {
		return b
	}
	if a == "" {
		return "confidential"
	}
	return a
}
