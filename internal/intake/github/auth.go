package github

import (
	"fmt"
	"os"
)

// AuthMode is how the factory authenticates to GitHub for outbound API calls.
type AuthMode string

const (
	AuthApp  AuthMode = "app"
	AuthPAT  AuthMode = "pat"
	AuthNone AuthMode = "none"
)

// AuthConfig holds GitHub credentials. Prefer App; PAT is solo-MVP fallback.
// The factory must never be given merge capability — App permissions and PAT scopes
// must exclude anything that enables merging (enforced operationally; this client
// intentionally has no Merge method).
type AuthConfig struct {
	Mode           AuthMode
	AppID          string
	InstallationID string
	PrivateKeyPEM  string
	PAT            string
	WebhookSecret  string
}

// LoadAuthConfig reads env (no live calls).
func LoadAuthConfig() AuthConfig {
	cfg := AuthConfig{
		WebhookSecret:  os.Getenv("GITHUB_WEBHOOK_SECRET"),
		AppID:          os.Getenv("GITHUB_APP_ID"),
		InstallationID: os.Getenv("GITHUB_APP_INSTALLATION_ID"),
		PrivateKeyPEM:  os.Getenv("GITHUB_APP_PRIVATE_KEY"),
		PAT:            firstNonEmpty(os.Getenv("GITHUB_PAT"), os.Getenv("GITHUB_TOKEN")),
	}
	switch {
	case cfg.AppID != "" && cfg.PrivateKeyPEM != "":
		cfg.Mode = AuthApp
	case cfg.PAT != "":
		cfg.Mode = AuthPAT
	default:
		cfg.Mode = AuthNone
	}
	return cfg
}

// ValidatePermissionsDoc returns human setup notes (not a live check).
func (c AuthConfig) ValidatePermissionsDoc() string {
	switch c.Mode {
	case AuthApp:
		return "Using GitHub App auth. Ensure App has Contents/PRs/Issues/Checks write as needed and NO merge / administration. Webhook secret must match GITHUB_WEBHOOK_SECRET."
	case AuthPAT:
		return "Using fine-grained PAT fallback. PAT cannot call Checks API. Do not grant Administration. Prefer migrating to a GitHub App."
	default:
		return "No GitHub credentials configured. Webhooks can still be verified with GITHUB_WEBHOOK_SECRET; outbound GitHub API calls will fail until App or PAT is set."
	}
}

// AssertNoMergeAPI is a compile-time / doc guard: this package exposes no merge helper.
func AssertNoMergeAPI() {
	// Intentionally empty — grep CI / reviews should fail if a MergePR function is added here.
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// Describe returns a safe summary without secrets.
func (c AuthConfig) Describe() string {
	return fmt.Sprintf("mode=%s app_id_set=%t pat_set=%t webhook_secret_set=%t",
		c.Mode, c.AppID != "", c.PAT != "", c.WebhookSecret != "")
}
