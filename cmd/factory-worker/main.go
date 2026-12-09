package main

import (
	"context"
	"log"
	"os"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
	"github.com/chris-pasquali/engineer-factory/internal/notify"
	"github.com/chris-pasquali/engineer-factory/internal/ops"
	"github.com/chris-pasquali/engineer-factory/internal/orchestrator"
	"github.com/chris-pasquali/engineer-factory/internal/store"
)

func main() {
	databaseURL := envOr("FACTORY_DATABASE_URL", "postgres://factory:factory@localhost:5432/factory?sslmode=disable")
	temporalHost := envOr("FACTORY_TEMPORAL_HOST", "localhost:7233")
	taskQueue := envOr("FACTORY_TASK_QUEUE", orchestrator.TaskQueue)

	ctx := context.Background()
	st, err := store.New(ctx, databaseURL)
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	defer st.Close()

	ops.SetActive(&ops.SQLBook{Pool: st.Pool()})

	tc, err := client.Dial(client.Options{HostPort: temporalHost})
	if err != nil {
		log.Fatalf("temporal dial: %v", err)
	}
	defer tc.Close()

	var host orchestrator.CodeHost = orchestrator.UnconfiguredCodeHost{}
	if tok := envOr("GITHUB_TOKEN", os.Getenv("GITHUB_PAT")); tok != "" {
		host = orchestrator.GitHubCodeHost{Token: tok, BaseURL: os.Getenv("GITHUB_API_URL")}
	}
	acts := &orchestrator.Activities{
		TransitionFn: func(ctx context.Context, taskID string, status domain.TaskStatus) error {
			return st.UpdateTaskStatus(ctx, taskID, status)
		},
		GateFn: func(ctx context.Context, in orchestrator.GateRecord) error {
			_, err := st.CreateGate(ctx, in.TaskID, in.Type)
			return err
		},
		PRFn: func(ctx context.Context, taskID, url string) error {
			return st.SetPullRequest(ctx, taskID, url)
		},
		StageFn: func(ctx context.Context, note orchestrator.StageNote) error {
			return st.AppendEvent(ctx, note.TaskID, "stage", "worker", map[string]any{
				"stage": note.Stage, "state": note.State, "model": note.Model, "tier": note.Tier,
				"reason": note.Reason, "output": note.Output, "duration_sec": note.DurationSec, "cost_usd": note.CostUSD,
			})
		},
		Host:     host,
		Notifier: notifierFromEnv(),
	}

	w := worker.New(tc, taskQueue, worker.Options{})
	w.RegisterWorkflow(orchestrator.TaskWorkflow)
	w.RegisterActivity(acts)

	log.Printf("factory-worker listening on queue %s @ %s", taskQueue, temporalHost)
	if err := w.Run(worker.InterruptCh()); err != nil {
		log.Fatal(err)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func notifierFromEnv() *notify.Service {
	email := notify.SMTPConfig{
		Host: os.Getenv("FACTORY_SMTP_HOST"), Port: envOr("FACTORY_SMTP_PORT", "587"),
		Username: os.Getenv("FACTORY_SMTP_USER"), Password: os.Getenv("FACTORY_SMTP_PASSWORD"),
		From: os.Getenv("FACTORY_SMTP_FROM"), To: os.Getenv("FACTORY_SMTP_TO"),
	}
	tg := notify.TelegramConfig{BotToken: os.Getenv("FACTORY_TELEGRAM_BOT_TOKEN"), ChatID: os.Getenv("FACTORY_TELEGRAM_CHAT_ID")}
	svc := notify.New(email, tg)
	svc.Operator = os.Getenv("FACTORY_OPERATOR_EMAIL")
	svc.BaseURL = os.Getenv("FACTORY_URL")
	if email.Enabled() {
		log.Printf("notifications: email on, telegram=%t", tg.Enabled())
	} else {
		log.Printf("notifications: smtp not configured; email skipped, telegram=%t", tg.Enabled())
	}
	return svc
}
