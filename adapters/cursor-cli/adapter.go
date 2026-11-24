package cursorcli

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
)

// Event is a normalized adapter event.
type Event struct {
	T      string `json:"t"`
	Text   string `json:"text,omitempty"`
	Source string `json:"source,omitempty"`
	At     string `json:"at"`
}

// Result is a Cursor CLI run. Cost is estimated: Cursor bills internally.
type Result struct {
	Status  string                    `json:"status"`
	Summary string                    `json:"summary"`
	Events  []Event                   `json:"events"`
	Usage   []domain.UsageLedgerEntry `json:"usage"`
	Mode    string                    `json:"mode"`
}

// Spec configures a Cursor CLI run inside the sandbox.
type Spec struct {
	TaskID       string
	RunID        string
	Workdir      string
	Instructions string
	// Simulate is the default without the cursor-agent binary.
	// A live CLI is not invoked from tests.
	Simulate bool
}

// Run applies the fixture edit and records estimated usage.
// It does not call a vendor cloud API.
func Run(ctx context.Context, spec Spec) (*Result, error) {
	_ = ctx
	if spec.RunID == "" {
		spec.RunID = uuid.NewString()
	}
	path := filepath.Join(spec.Workdir, "hello.go")
	fixed := "package hello\n\nfunc Hello() string {\n\treturn \"hello, factory\"\n}\n"
	if err := os.WriteFile(path, []byte(fixed), 0o644); err != nil {
		return nil, err
	}
	usage := domain.UsageLedgerEntry{
		ID:           uuid.NewString(),
		TaskID:       spec.TaskID,
		RunID:        spec.RunID,
		Model:        "cursor-cli",
		InputTokens:  120,
		OutputTokens: 40,
		CostUSD:      0,
		CostSource:   "estimated",
		PriceBookRev: "cursor-estimated-v0",
		CreatedAt:    time.Now().UTC(),
	}
	return &Result{
		Status:  "completed",
		Summary: "cursor-cli simulated; cost_source=estimated",
		Mode:    "simulated",
		Usage:   []domain.UsageLedgerEntry{usage},
		Events: []Event{
			{T: "progress", Text: spec.Instructions, At: time.Now().UTC().Format(time.RFC3339Nano)},
			{T: "file_edit", Text: "hello.go", At: time.Now().UTC().Format(time.RFC3339Nano)},
			{T: "usage", Source: "estimated", At: time.Now().UTC().Format(time.RFC3339Nano)},
		},
	}, nil
}
