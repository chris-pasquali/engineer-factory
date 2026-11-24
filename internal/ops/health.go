package ops

import (
	"context"
	"fmt"

	"github.com/chris-pasquali/engineer-factory/internal/notify"
)

// Check is one readiness dependency.
type Check func(context.Context) error

// Ready runs every check. The first error fails readiness.
func Ready(ctx context.Context, checks ...Check) error {
	for _, c := range checks {
		if c == nil {
			continue
		}
		if err := c(ctx); err != nil {
			return err
		}
	}
	return nil
}

// AlertUnready tells the operator once. notify.Service dedupes the health kind for an hour.
func AlertUnready(ctx context.Context, n *notify.Service, err error) {
	if n == nil || err == nil {
		return
	}
	n.Dispatch(ctx, notify.Event{
		TaskID: "ops",
		Kind:   "health",
		Body:   fmt.Sprintf("factory readiness failed: %s", err.Error()),
	})
}
