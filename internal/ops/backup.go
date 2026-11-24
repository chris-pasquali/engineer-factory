package ops

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	// MaxRPO is the longest acceptable gap between a committed change and a restorable copy.
	MaxRPO = 15 * time.Minute
	// MaxRTO is the longest acceptable time from incident declaration to a serving control plane.
	MaxRTO = 4 * time.Hour
	// ArchiveTimeout is the Postgres archive_timeout that keeps WAL age inside MaxRPO.
	ArchiveTimeout = 5 * time.Minute
)

// Component is one piece of the backup set.
type Component struct {
	Name       string        `json:"name"`
	Present    bool          `json:"present"`
	WALAge     time.Duration `json:"wal_age,omitempty"`
	Versioning bool          `json:"versioning,omitempty"`
	Note       string        `json:"note,omitempty"`
}

// Snapshot is a backup manifest. Mode "fake" means no database or object store was contacted.
type Snapshot struct {
	At         time.Time            `json:"at"`
	Mode       string               `json:"mode"`
	RPO        time.Duration        `json:"rpo"`
	RTO        time.Duration        `json:"rto"`
	Components map[string]Component `json:"components"`
}

// RestoreStep is one budgeted action in the restore drill.
type RestoreStep struct {
	Name   string
	Budget time.Duration
}

// RestorePlan is the dry-run procedure. The sum of budgets is the RTO claim.
func RestorePlan() []RestoreStep {
	return []RestoreStep{
		{"declare incident and enable the kill switch", 5 * time.Minute},
		{"provision a replacement host", 30 * time.Minute},
		{"restore the Postgres base backup and WAL", 90 * time.Minute},
		{"confirm Temporal uses that same Postgres set", 15 * time.Minute},
		{"restore MinIO object versions", 30 * time.Minute},
		{"clone the config git mirror", 10 * time.Minute},
		{"run migrations and start API and worker", 20 * time.Minute},
		{"move in-flight tasks to NeedsHuman", 30 * time.Minute},
	}
}

// RestoreBudget is the sum of the drill steps.
func RestoreBudget() time.Duration {
	var d time.Duration
	for _, s := range RestorePlan() {
		d += s.Budget
	}
	return d
}

// FakeSnapshot is a complete backup set with WAL younger than MaxRPO.
// It does not read Postgres, MinIO, or git.
func FakeSnapshot(now time.Time) Snapshot {
	return Snapshot{
		At:   now.UTC(),
		Mode: "fake",
		RPO:  MaxRPO,
		RTO:  MaxRTO,
		Components: map[string]Component{
			"postgres": {Name: "postgres", Present: true, WALAge: ArchiveTimeout, Note: "WAL archive_timeout 5m"},
			"temporal": {Name: "temporal", Present: true, Note: "same backup set as factory Postgres"},
			"minio":    {Name: "minio", Present: true, Versioning: true, Note: "versioning on factory-artifacts and factory-backups"},
			"config":   {Name: "config", Present: true, Note: "git mirror of workflows, routing, and factory.yaml"},
		},
	}
}

// ValidateSnapshot checks the backup set against the RPO target.
func ValidateSnapshot(s Snapshot) error {
	need := []string{"postgres", "temporal", "minio", "config"}
	for _, name := range need {
		c, ok := s.Components[name]
		if !ok || !c.Present {
			return fmt.Errorf("backup set missing %s", name)
		}
	}
	pg := s.Components["postgres"]
	if pg.WALAge > MaxRPO {
		return fmt.Errorf("postgres WAL age %s exceeds RPO %s", pg.WALAge, MaxRPO)
	}
	if !s.Components["minio"].Versioning {
		return fmt.Errorf("minio versioning is off")
	}
	if RestoreBudget() > MaxRTO {
		return fmt.Errorf("restore budget %s exceeds RTO %s", RestoreBudget(), MaxRTO)
	}
	return nil
}

// WriteSnapshot stores a manifest. Callers pass a fake snapshot when the services are down.
func WriteSnapshot(dir string, s Snapshot) (string, error) {
	if err := ValidateSnapshot(s); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "backup-manifest.json")
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, raw, 0o640); err != nil {
		return "", err
	}
	return path, nil
}
