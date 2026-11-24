package ops

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Review is one hardening finding. OK false means the repo does not meet the check.
type Review struct {
	Name   string
	OK     bool
	Detail string
}

type composeFile struct {
	Services map[string]composeService `yaml:"services"`
}

type composeService struct {
	Privileged  bool `yaml:"privileged"`
	Healthcheck *struct {
		Test any `yaml:"test"`
	} `yaml:"healthcheck"`
	Volumes []string `yaml:"volumes"`
	User    string   `yaml:"user"`
}

// ReviewTree checks Compose, the PITR settings file, container users, and the example env.
func ReviewTree(root string) ([]Review, error) {
	var out []Review
	composePath := filepath.Join(root, "docker-compose.yml")
	raw, err := os.ReadFile(composePath)
	if err != nil {
		return nil, err
	}
	var cf composeFile
	if err := yaml.Unmarshal(raw, &cf); err != nil {
		return nil, err
	}
	privileged := false
	for name, svc := range cf.Services {
		if svc.Privileged {
			privileged = true
			out = append(out, Review{Name: "privileged " + name, OK: false, Detail: "privileged is set"})
		}
	}
	if !privileged {
		out = append(out, Review{Name: "no privileged services", OK: true, Detail: "compose services are unprivileged"})
	}
	pg := cf.Services["postgres"]
	out = append(out, Review{
		Name:   "postgres healthcheck",
		OK:     pg.Healthcheck != nil,
		Detail: "postgres service has a healthcheck",
	})
	minio := cf.Services["minio"]
	out = append(out, Review{
		Name:   "minio healthcheck",
		OK:     minio.Healthcheck != nil,
		Detail: "minio service has a healthcheck",
	})
	litellm := cf.Services["litellm"]
	ro := false
	for _, v := range litellm.Volumes {
		if strings.HasSuffix(v, ":ro") {
			ro = true
		}
	}
	out = append(out, Review{Name: "litellm config read-only", OK: ro, Detail: "gateway config mount is :ro"})

	pitr, err := os.ReadFile(filepath.Join(root, "deploy", "postgres", "pitr.conf"))
	if err != nil {
		return nil, err
	}
	ok, detail := archiveTimeoutOK(string(pitr))
	out = append(out, Review{Name: "postgres archive_timeout", OK: ok, Detail: detail})

	apiUser, err := dockerfileUser(filepath.Join(root, "deploy", "Dockerfile.api"))
	if err != nil {
		return nil, err
	}
	out = append(out, Review{Name: "api non-root", OK: strings.Contains(apiUser, "nonroot"), Detail: "USER " + apiUser})
	workerUser, err := dockerfileUser(filepath.Join(root, "deploy", "Dockerfile.worker"))
	if err != nil {
		return nil, err
	}
	out = append(out, Review{Name: "worker non-root", OK: strings.Contains(workerUser, "nonroot"), Detail: "USER " + workerUser})
	sandboxUser, err := dockerfileUser(filepath.Join(root, "deploy", "sandbox", "Dockerfile"))
	if err != nil {
		return nil, err
	}
	out = append(out, Review{Name: "sandbox non-root", OK: strings.Contains(sandboxUser, "factory"), Detail: "USER " + sandboxUser})

	envRaw, err := os.ReadFile(filepath.Join(root, ".env.example"))
	if err != nil {
		return nil, err
	}
	secretHit := secretPattern.FindString(string(envRaw))
	out = append(out, Review{
		Name:   "example env has no live secret",
		OK:     secretHit == "",
		Detail: "sk-ant, ghp_, or AKIA absent from .env.example",
	})
	return out, nil
}

var secretPattern = regexp.MustCompile(`sk-ant-|ghp_|AKIA[0-9A-Z]{16}`)

func archiveTimeoutOK(conf string) (bool, string) {
	if !regexp.MustCompile(`(?m)^\s*archive_mode\s*=\s*on\s*$`).MatchString(conf) {
		return false, "archive_mode is not on"
	}
	m := regexp.MustCompile(`(?m)^\s*archive_timeout\s*=\s*(\d+)\s*$`).FindStringSubmatch(conf)
	if m == nil {
		return false, "archive_timeout missing"
	}
	secs, err := strconv.Atoi(m[1])
	if err != nil || secs <= 0 || time.Duration(secs)*time.Second > MaxRPO {
		return false, fmt.Sprintf("archive_timeout %ds exceeds RPO %s", secs, MaxRPO)
	}
	return true, fmt.Sprintf("archive_timeout %ds is within RPO %s", secs, MaxRPO)
}

func dockerfileUser(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	user := ""
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "USER ") {
			user = strings.TrimPrefix(line, "USER ")
		}
	}
	if user == "" {
		return "", fmt.Errorf("%s has no USER", path)
	}
	return user, nil
}
