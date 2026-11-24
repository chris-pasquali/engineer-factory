package main

import (
	"context"
	"log"
	"os"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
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

	tc, err := client.Dial(client.Options{HostPort: temporalHost})
	if err != nil {
		log.Fatalf("temporal dial: %v", err)
	}
	defer tc.Close()

	acts := &orchestrator.Activities{
		TransitionFn: func(ctx context.Context, taskID, status string) error {
			return st.UpdateTaskStatus(ctx, taskID, domain.TaskStatus(status))
		},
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
