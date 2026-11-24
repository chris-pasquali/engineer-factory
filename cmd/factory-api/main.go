package main

import (
	"context"
	"flag"
	"log"
	"os"
	"path/filepath"

	"go.temporal.io/sdk/client"

	"github.com/chris-pasquali/engineer-factory/internal/api"
	"github.com/chris-pasquali/engineer-factory/internal/auth"
	"github.com/chris-pasquali/engineer-factory/internal/ops"
	"github.com/chris-pasquali/engineer-factory/internal/orchestrator"
	"github.com/chris-pasquali/engineer-factory/internal/store"
)

func main() {
	migrateOnly := flag.Bool("migrate-only", false, "apply migrations and exit")
	flag.Parse()

	databaseURL := envOr("FACTORY_DATABASE_URL", "postgres://factory:factory@localhost:5432/factory?sslmode=disable")
	migrationsDir := envOr("FACTORY_MIGRATIONS_DIR", findMigrations())

	ctx := context.Background()
	if err := store.Migrate(ctx, databaseURL, migrationsDir); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	log.Printf("migrations applied from %s", migrationsDir)
	if *migrateOnly {
		return
	}

	st, err := store.New(ctx, databaseURL)
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	defer st.Close()

	adminToken := envOr("FACTORY_ADMIN_TOKEN", "dev-admin-token-change-me")
	if err := st.SetAdminTokenHash(ctx, auth.HashToken(adminToken)); err != nil {
		log.Fatalf("set admin token: %v", err)
	}

	var starter orchestrator.WorkflowStarter = &orchestrator.MemoryStarter{}
	temporalHost := envOr("FACTORY_TEMPORAL_HOST", "localhost:7233")
	tc, err := client.Dial(client.Options{HostPort: temporalHost})
	if err != nil {
		log.Printf("temporal unavailable (%v); using in-memory workflow starter", err)
	} else {
		defer tc.Close()
		starter = &orchestrator.ClientStarter{
			Client:    tc,
			TaskQueue: envOr("FACTORY_TASK_QUEUE", orchestrator.TaskQueue),
		}
		log.Printf("temporal connected at %s", temporalHost)
	}

	webhookSecret := envOr("GITHUB_WEBHOOK_SECRET", "dev-webhook-secret-change-me")
	addr := envOr("FACTORY_API_ADDR", ":8080")
	srv := api.NewServer(st, starter, adminToken, webhookSecret)
	book := &ops.SQLBook{Pool: st.Pool()}
	ops.SetActive(book)
	srv.Kills = book
	srv.Ready = func(ctx context.Context) error { return st.Pool().Ping(ctx) }
	log.Printf("factory-api listening on %s (github webhook secret configured=%t)", addr, webhookSecret != "")
	if err := srv.ListenAndServe(addr); err != nil {
		log.Fatal(err)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func findMigrations() string {
	candidates := []string{"migrations", "../migrations", "../../migrations"}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			abs, _ := filepath.Abs(c)
			return abs
		}
	}
	return "migrations"
}
