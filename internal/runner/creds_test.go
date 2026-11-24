package runner

import (
	"strings"
	"testing"
)

func TestSandboxEnvStripsHostSecrets(t *testing.T) {
	host := []string{
		"PATH=/usr/bin",
		"HOME=/tmp",
		"ANTHROPIC_API_KEY=sk-ant-real-provider",
		"OPENAI_API_KEY=sk-openai-real",
		"GITHUB_PAT=github_pat_real",
		"GITHUB_TOKEN=ghp_real",
		"GITHUB_APP_PRIVATE_KEY=-----BEGIN PRIVATE KEY-----",
		"LITELLM_MASTER_KEY=sk-litellm-master",
		"FACTORY_DATABASE_URL=postgres://factory:factory@localhost/factory",
		"FACTORY_ADMIN_TOKEN=dev-admin-token",
		"MINIO_ROOT_PASSWORD=factoryminio",
	}
	creds := SandboxCreds{
		GitToken:   "ghs_scoped_short_lived",
		VirtualKey: "sk-factory-virtual-only",
		GatewayURL: "http://litellm:4000",
		ProxyURL:   "http://egress:3128",
	}
	env := SandboxEnv(creds, host)
	joined := strings.Join(env, "\n")
	for _, secret := range []string{
		"sk-ant-real-provider",
		"sk-openai-real",
		"github_pat_real",
		"ghp_real",
		"BEGIN PRIVATE KEY",
		"sk-litellm-master",
		"postgres://factory:factory",
		"dev-admin-token",
		"factoryminio",
	} {
		if strings.Contains(joined, secret) {
			t.Fatalf("sandbox env leaked %q\n%s", secret, joined)
		}
	}
	m := EnvMap(env)
	if m["GIT_TOKEN"] != creds.GitToken {
		t.Fatalf("git token: %q", m["GIT_TOKEN"])
	}
	if m["FACTORY_VIRTUAL_KEY"] != creds.VirtualKey || m["ANTHROPIC_API_KEY"] != creds.VirtualKey {
		t.Fatalf("virtual key not injected: %#v", m)
	}
	if m["ANTHROPIC_BASE_URL"] != creds.GatewayURL {
		t.Fatalf("gateway url: %q", m["ANTHROPIC_BASE_URL"])
	}
	if m["PATH"] != "/usr/bin" {
		t.Fatalf("benign env dropped: %#v", m)
	}
	if _, ok := m["GITHUB_APP_PRIVATE_KEY"]; ok {
		t.Fatal("private key key present")
	}
}
