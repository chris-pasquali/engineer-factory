package setup

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

var (
	// ErrMergeToken means the GitHub token's scopes can merge or administer.
	ErrMergeToken = errors.New("token can merge or administer")
	// ErrBadToken means GitHub rejected the token.
	ErrBadToken = errors.New("github rejected the token")
	// ErrGitHubUnreachable means the permission check could not be completed.
	ErrGitHubUnreachable = errors.New("github could not be checked")
)

// AllowsMerge reports whether GitHub headers show a classic scope or a
// fine-grained permission that can merge or administer a repository.
func AllowsMerge(oauthScopes, acceptedPermissions string) bool {
	for _, scope := range splitList(oauthScopes) {
		switch scope {
		case "repo", "public_repo", "admin:org", "admin:enterprise", "delete_repo":
			return true
		}
	}
	for _, perm := range splitList(acceptedPermissions) {
		name, _, _ := strings.Cut(perm, "=")
		if name == "administration" {
			return true
		}
	}
	return false
}

func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		part = strings.ToLower(strings.TrimSpace(part))
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// CheckGitHubToken calls GitHub and refuses a token that can merge or administer.
// A network failure returns ErrGitHubUnreachable and does not accept the token.
func CheckGitHubToken(token string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user", nil)
	if err != nil {
		return ErrGitHubUnreachable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "engineer-factory-setup")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return ErrGitHubUnreachable
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	if res.StatusCode == http.StatusUnauthorized {
		return ErrBadToken
	}
	if res.StatusCode >= 300 {
		return ErrGitHubUnreachable
	}
	if AllowsMerge(res.Header.Get("X-OAuth-Scopes"), res.Header.Get("X-Accepted-Github-Permissions")) {
		return ErrMergeToken
	}
	return nil
}

// Config is one wizard run. A nil Check is treated as an unreachable GitHub check.
// ReadPassword, when set, reads a secret without echoing it. Tests leave it nil.
type Config struct {
	In           io.Reader
	Out          io.Writer
	EnvPath      string
	ExamplePath  string
	Check        func(token string) error
	ReadPassword func() (string, error)
}

// Run prompts for the required secrets and writes EnvPath. Secret values are
// written to the file and are not written to Out.
func Run(cfg Config) error {
	if cfg.In == nil {
		cfg.In = os.Stdin
	}
	if cfg.Out == nil {
		cfg.Out = os.Stdout
	}
	if cfg.EnvPath == "" {
		cfg.EnvPath = ".env"
	}
	if cfg.ExamplePath == "" {
		cfg.ExamplePath = ".env.example"
	}
	in := bufio.NewReader(cfg.In)

	if _, err := os.Stat(cfg.EnvPath); err == nil {
		ok, err := askYes(cfg.Out, in, ".env already exists. Replace it? [y/N]: ")
		if err != nil {
			return err
		}
		if !ok {
			fmt.Fprintln(cfg.Out, "Left .env unchanged.")
			return nil
		}
	}

	example, err := os.ReadFile(cfg.ExamplePath)
	if err != nil {
		return fmt.Errorf("read env example: %w", err)
	}

	provider, err := askChoice(cfg.Out, in, "Provider [anthropic/openai]: ", "anthropic", "openai")
	if err != nil {
		return err
	}
	keyName := "ANTHROPIC_API_KEY"
	if provider == "openai" {
		keyName = "OPENAI_API_KEY"
	}
	providerKey, err := askSecret(cfg, in, provider+" API key: ")
	if err != nil {
		return err
	}

	var githubToken string
	for {
		githubToken, err = askSecret(cfg, in, "GitHub token (no merge or administration permission): ")
		if err != nil {
			return err
		}
		check := cfg.Check
		if check == nil {
			check = func(string) error { return ErrGitHubUnreachable }
		}
		switch err := check(githubToken); {
		case err == nil:
		case errors.Is(err, ErrMergeToken):
			fmt.Fprintln(cfg.Out, "That token can merge or administer. Create one without those permissions and try again.")
			continue
		case errors.Is(err, ErrBadToken):
			fmt.Fprintln(cfg.Out, "GitHub rejected that token. Try again.")
			continue
		default:
			fmt.Fprintln(cfg.Out, "GitHub could not be checked from this machine.")
		}
		ok, err := askYes(cfg.Out, in, "Confirm this token has no merge or administration permission [yes/no]: ")
		if err != nil {
			return err
		}
		if ok {
			break
		}
		fmt.Fprintln(cfg.Out, "Token not saved. Paste a different one.")
	}

	admin, err := askSecret(cfg, in, "Factory admin token: ")
	if err != nil {
		return err
	}
	webhook, err := askSecret(cfg, in, "GitHub webhook secret: ")
	if err != nil {
		return err
	}

	values := map[string]string{
		keyName:                 providerKey,
		"GITHUB_PAT":            githubToken,
		"GITHUB_TOKEN":          githubToken,
		"FACTORY_ADMIN_TOKEN":   admin,
		"FACTORY_TOKEN":         admin,
		"GITHUB_WEBHOOK_SECRET": webhook,
	}
	set := []string{keyName, "GITHUB_PAT", "GITHUB_TOKEN", "FACTORY_ADMIN_TOKEN", "FACTORY_TOKEN", "GITHUB_WEBHOOK_SECRET"}
	var skipped []string

	email, err := askYes(cfg.Out, in, "Configure email (SMTP)? [y/N]: ")
	if err != nil {
		return err
	}
	if email {
		host, err := askRequired(cfg.Out, in, "SMTP host: ")
		if err != nil {
			return err
		}
		from, err := askRequired(cfg.Out, in, "SMTP from: ")
		if err != nil {
			return err
		}
		to, err := askRequired(cfg.Out, in, "SMTP to: ")
		if err != nil {
			return err
		}
		values["FACTORY_SMTP_HOST"] = host
		values["FACTORY_SMTP_FROM"] = from
		values["FACTORY_SMTP_TO"] = to
		set = append(set, "FACTORY_SMTP_HOST", "FACTORY_SMTP_FROM", "FACTORY_SMTP_TO")
	} else {
		skipped = append(skipped, "SMTP")
	}

	telegram, err := askYes(cfg.Out, in, "Configure Telegram? [y/N]: ")
	if err != nil {
		return err
	}
	if telegram {
		bot, err := askSecret(cfg, in, "Telegram bot token: ")
		if err != nil {
			return err
		}
		chat, err := askSecret(cfg, in, "Telegram chat id: ")
		if err != nil {
			return err
		}
		values["FACTORY_TELEGRAM_BOT_TOKEN"] = bot
		values["FACTORY_TELEGRAM_CHAT_ID"] = chat
		set = append(set, "FACTORY_TELEGRAM_BOT_TOKEN", "FACTORY_TELEGRAM_CHAT_ID")
	} else {
		skipped = append(skipped, "Telegram")
	}

	updated := upsertEnv(string(example), values)
	if err := os.WriteFile(cfg.EnvPath, []byte(updated), 0o600); err != nil {
		return fmt.Errorf("write env file")
	}
	fmt.Fprintf(cfg.Out, "Wrote %s\n", cfg.EnvPath)
	fmt.Fprintf(cfg.Out, "Set: %s\n", strings.Join(set, ", "))
	if len(skipped) > 0 {
		fmt.Fprintf(cfg.Out, "Skipped: %s\n", strings.Join(skipped, ", "))
	}
	return nil
}

func askChoice(out io.Writer, in *bufio.Reader, prompt string, allowed ...string) (string, error) {
	for {
		fmt.Fprint(out, prompt)
		line, err := readLine(in)
		if err != nil {
			return "", err
		}
		line = strings.ToLower(strings.TrimSpace(line))
		for _, ok := range allowed {
			if line == ok {
				return line, nil
			}
		}
		fmt.Fprintln(out, "Enter anthropic or openai.")
	}
}

func askRequired(out io.Writer, in *bufio.Reader, prompt string) (string, error) {
	for {
		fmt.Fprint(out, prompt)
		line, err := readLine(in)
		if err != nil {
			return "", err
		}
		line = strings.TrimSpace(line)
		if line == "" {
			fmt.Fprintln(out, "A value is required.")
			continue
		}
		if strings.Contains(line, "\n") {
			fmt.Fprintln(out, "The value cannot contain a newline.")
			continue
		}
		return line, nil
	}
}

func askSecret(cfg Config, in *bufio.Reader, prompt string) (string, error) {
	for {
		fmt.Fprint(cfg.Out, prompt)
		var line string
		var err error
		if cfg.ReadPassword != nil {
			line, err = cfg.ReadPassword()
			fmt.Fprintln(cfg.Out)
			if err != nil {
				return "", err
			}
		} else {
			line, err = readLine(in)
			if err != nil {
				return "", err
			}
		}
		line = strings.TrimSpace(line)
		if line == "" {
			fmt.Fprintln(cfg.Out, "A value is required.")
			continue
		}
		if strings.ContainsAny(line, "\r\n") {
			fmt.Fprintln(cfg.Out, "The value cannot contain a newline.")
			continue
		}
		return line, nil
	}
}

func askYes(out io.Writer, in *bufio.Reader, prompt string) (bool, error) {
	for {
		fmt.Fprint(out, prompt)
		line, err := readLine(in)
		if err != nil {
			return false, err
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "y", "yes":
			return true, nil
		case "", "n", "no":
			return false, nil
		default:
			fmt.Fprintln(out, "Enter yes or no.")
		}
	}
}

func readLine(in *bufio.Reader) (string, error) {
	line, err := in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if errors.Is(err, io.EOF) && line == "" {
		return "", io.EOF
	}
	return line, nil
}

func formatValue(v string) string {
	if strings.ContainsAny(v, " \t#\"'\\") {
		escaped := strings.ReplaceAll(v, `\`, `\\`)
		escaped = strings.ReplaceAll(escaped, `"`, `\"`)
		return `"` + escaped + `"`
	}
	return v
}

func upsertEnv(example string, values map[string]string) string {
	lines := strings.Split(example, "\n")
	seen := map[string]bool{}
	for i, line := range lines {
		name, _, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(strings.TrimSpace(name), "#") {
			continue
		}
		name = strings.TrimSpace(name)
		if value, exists := values[name]; exists {
			lines[i] = name + "=" + formatValue(value)
			seen[name] = true
		}
	}
	var names []string
	for name := range values {
		if !seen[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	var extra []string
	for _, name := range names {
		extra = append(extra, name+"="+formatValue(values[name]))
	}
	if len(extra) > 0 {
		if len(lines) > 0 && lines[len(lines)-1] != "" {
			lines = append(lines, "")
		}
		lines = append(lines, extra...)
	}
	text := strings.Join(lines, "\n")
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return text
}
