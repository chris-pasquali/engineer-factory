package runner

import (
	"strings"
)

// SandboxCreds are the only secrets a sandbox may receive.
type SandboxCreds struct {
	GitToken   string
	VirtualKey string
	GatewayURL string
	ProxyURL   string
}

// ForbiddenEnvKeys must never be copied from the host into a sandbox.
var ForbiddenEnvKeys = []string{
	"ANTHROPIC_API_KEY",
	"OPENAI_API_KEY",
	"GITHUB_PAT",
	"GITHUB_TOKEN",
	"GH_TOKEN",
	"GITHUB_APP_PRIVATE_KEY",
	"GITHUB_APP_ID",
	"GITHUB_APP_INSTALLATION_ID",
	"GITHUB_WEBHOOK_SECRET",
	"LITELLM_MASTER_KEY",
	"FACTORY_DATABASE_URL",
	"FACTORY_ADMIN_TOKEN",
	"FACTORY_TOKEN",
	"MINIO_ROOT_PASSWORD",
	"MINIO_ROOT_USER",
	"POSTGRES_PASSWORD",
	"AWS_SECRET_ACCESS_KEY",
	"AWS_ACCESS_KEY_ID",
}

// SandboxEnv builds the environment for one run.
// Host env is filtered: forbidden keys are dropped. The virtual key is
// injected as ANTHROPIC_API_KEY / OPENAI_API_KEY so harnesses talk to the
// gateway, never with the real provider key.
func SandboxEnv(creds SandboxCreds, host []string) []string {
	blocked := map[string]bool{}
	for _, k := range ForbiddenEnvKeys {
		blocked[k] = true
	}
	var out []string
	for _, e := range host {
		k, _, ok := strings.Cut(e, "=")
		if !ok || blocked[k] || k == "GIT_TOKEN" || k == "FACTORY_VIRTUAL_KEY" {
			continue
		}
		out = append(out, e)
	}
	out = append(out,
		"GIT_TOKEN="+creds.GitToken,
		"FACTORY_VIRTUAL_KEY="+creds.VirtualKey,
		"ANTHROPIC_API_KEY="+creds.VirtualKey,
		"OPENAI_API_KEY="+creds.VirtualKey,
		"ANTHROPIC_BASE_URL="+creds.GatewayURL,
		"OPENAI_BASE_URL="+strings.TrimRight(creds.GatewayURL, "/")+"/v1",
	)
	if creds.ProxyURL != "" {
		out = append(out,
			"HTTP_PROXY="+creds.ProxyURL,
			"HTTPS_PROXY="+creds.ProxyURL,
			"NO_PROXY=localhost,127.0.0.1",
		)
	}
	return out
}

// EnvMap parses KEY=VALUE lines. Later keys win.
func EnvMap(env []string) map[string]string {
	m := map[string]string{}
	for _, e := range env {
		k, v, ok := strings.Cut(e, "=")
		if ok {
			m[k] = v
		}
	}
	return m
}
