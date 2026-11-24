package runner

import (
	"strings"
	"testing"
)

func TestDockerRunDoesNotPassHostEnv(t *testing.T) {
	args := DockerRunArgs("factory-sandbox:dev", "run-1", "")
	joined := strings.Join(args, " ")
	if strings.Contains(joined, "ANTHROPIC_API_KEY") || strings.Contains(joined, "--env-file") {
		t.Fatalf("docker run must not import host secrets: %s", joined)
	}
	if !strings.Contains(joined, "--network none") {
		t.Fatalf("expected isolated network: %s", joined)
	}
	env := SandboxEnv(SandboxCreds{GitToken: "ghs_x", VirtualKey: "sk-v", GatewayURL: "http://gw"}, []string{"ANTHROPIC_API_KEY=sk-real"})
	execArgs := strings.Join(DockerExecArgs("cid", env, "true"), " ")
	if strings.Contains(execArgs, "sk-real") {
		t.Fatal("exec args leaked provider key")
	}
	if !strings.Contains(execArgs, "GIT_TOKEN=ghs_x") || !strings.Contains(execArgs, "sk-v") {
		t.Fatal(execArgs)
	}
}
