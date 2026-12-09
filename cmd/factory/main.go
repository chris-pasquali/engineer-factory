package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
)

func main() {
	root := &cobra.Command{
		Use:   "factory",
		Short: "Engineering Factory CLI",
	}
	root.PersistentFlags().String("url", envOr("FACTORY_URL", "http://localhost:8080"), "factory API base URL")
	root.PersistentFlags().String("token", envOr("FACTORY_TOKEN", envOr("FACTORY_ADMIN_TOKEN", "dev-admin-token-change-me")), "API bearer token")

	taskCmd := &cobra.Command{Use: "task", Short: "Task operations"}
	taskCmd.AddCommand(taskCreateCmd(), taskStatusCmd(), taskListCmd(), taskCancelCmd(), taskInboxCmd())
	root.AddCommand(taskCmd)
	root.AddCommand(killCmd())
	root.AddCommand(setupCmd())

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}

func taskCreateCmd() *cobra.Command {
	var title, body, typ, repo string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a task",
		RunE: func(cmd *cobra.Command, args []string) error {
			if title == "" {
				return fmt.Errorf("--title is required")
			}
			req := domain.CreateTaskRequest{Title: title, Body: body, Type: typ, RepoFullName: repo, Source: "cli"}
			var out domain.Task
			if err := apiJSON(cmd, http.MethodPost, "/v1/tasks", req, &out); err != nil {
				return err
			}
			fmt.Printf("%s\t%s\t%s\n", out.ID, out.Status, out.Title)
			return nil
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "task title")
	cmd.Flags().StringVar(&body, "body", "", "task body")
	cmd.Flags().StringVar(&typ, "type", "chore", "task type")
	cmd.Flags().StringVar(&repo, "repo", "", "GitHub repo full name (owner/name)")
	return cmd
}

func taskStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status [task-id]",
		Short: "Get task status",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var out domain.Task
			if err := apiJSON(cmd, http.MethodGet, "/v1/tasks/"+args[0], nil, &out); err != nil {
				return err
			}
			b, _ := json.MarshalIndent(out, "", "  ")
			fmt.Println(string(b))
			return nil
		},
	}
}

func taskListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List tasks",
		RunE: func(cmd *cobra.Command, args []string) error {
			var out struct {
				Tasks []domain.Task `json:"tasks"`
			}
			if err := apiJSON(cmd, http.MethodGet, "/v1/tasks", nil, &out); err != nil {
				return err
			}
			for _, t := range out.Tasks {
				fmt.Printf("%s\t%s\t%s\n", t.ID, t.Status, t.Title)
			}
			return nil
		},
	}
}

func taskCancelCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "cancel [task-id]",
		Short: "Cancel a task",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var out domain.Task
			if err := apiJSON(cmd, http.MethodPost, "/v1/tasks/"+args[0]+"/cancel", map[string]any{}, &out); err != nil {
				return err
			}
			fmt.Printf("%s\t%s\t%s\n", out.ID, out.Status, out.Title)
			return nil
		},
	}
}

func killCmd() *cobra.Command {
	var reason string
	cmd := &cobra.Command{
		Use:   "kill [global|repo] [on|off]",
		Short: "Turn the persistent kill switch on or off",
		Args:  cobra.RangeArgs(2, 3),
		RunE: func(cmd *cobra.Command, args []string) error {
			scope := "global"
			action := args[len(args)-1]
			if args[0] == "repo" {
				if len(args) != 3 {
					return fmt.Errorf("usage: factory kill repo owner/name on|off")
				}
				scope = args[1]
			} else if args[0] != "global" || len(args) != 2 {
				return fmt.Errorf("usage: factory kill global on|off")
			}
			if action != "on" && action != "off" {
				return fmt.Errorf("expected on or off")
			}
			body := map[string]any{"scope": scope, "clear": action == "off", "reason": reason, "actor": "cli"}
			if action == "on" && stringsTrim(reason) == "" {
				return fmt.Errorf("--reason is required to turn a kill switch on")
			}
			var out map[string]string
			if err := apiJSON(cmd, http.MethodPost, "/v1/controls/kill", body, &out); err != nil {
				return err
			}
			fmt.Printf("%s\t%s\n", out["scope"], out["status"])
			return nil
		},
	}
	cmd.Flags().StringVar(&reason, "reason", "", "why spend should stop")
	return cmd
}

func stringsTrim(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}

func taskInboxCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "inbox",
		Short: "List gates and NeedsHuman tasks waiting on you",
		RunE: func(cmd *cobra.Command, args []string) error {
			var out struct {
				Items []domain.InboxItem `json:"items"`
			}
			if err := apiJSON(cmd, http.MethodGet, "/v1/inbox", nil, &out); err != nil {
				return err
			}
			if len(out.Items) == 0 {
				fmt.Println("(empty)")
				return nil
			}
			for _, it := range out.Items {
				fmt.Printf("%s\t%s\t%s\t%s\t%s\n", it.Kind, it.TaskID, it.GateID, it.Type, it.Title)
			}
			return nil
		},
	}
}

func apiJSON(cmd *cobra.Command, method, path string, body any, dest any) error {
	token, _ := cmd.Root().PersistentFlags().GetString("token")
	base, _ := cmd.Root().PersistentFlags().GetString("url")

	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, stringsTrimRight(base, "/")+path, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return fmt.Errorf("api %s: %s", res.Status, string(raw))
	}
	if dest == nil {
		return nil
	}
	return json.Unmarshal(raw, dest)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func stringsTrimRight(s, cut string) string {
	for len(s) > 0 && len(cut) > 0 && s[len(s)-1:] == cut {
		s = s[:len(s)-1]
	}
	return s
}
