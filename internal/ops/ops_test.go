package ops

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestFileBookSurvivesReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kill.json")
	book, err := OpenFileBook(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := book.Put(context.Background(), Kill{Scope: "global", Reason: "stop spend", Actor: "test"}); err != nil {
		t.Fatal(err)
	}
	if err := book.Clear(context.Background(), "repo:acme/pilot", "test"); err != nil {
		t.Fatal(err)
	}
	again, err := OpenFileBook(path)
	if err != nil {
		t.Fatal(err)
	}
	kills, err := again.List(context.Background())
	if err != nil || len(kills) != 1 || kills[0].Reason != "stop spend" {
		t.Fatalf("kills %+v %v", kills, err)
	}
	audit, err := again.Audit(context.Background())
	if err != nil || len(audit) != 2 {
		t.Fatalf("audit %+v %v", audit, err)
	}
	SetActive(again)
	if !SpendStopped() {
		t.Fatal("expected spend to stop")
	}
	SetActive(NewMemoryBook())
}

func TestBackupDrillMeetsTargets(t *testing.T) {
	s := FakeSnapshot(time.Now())
	if err := ValidateSnapshot(s); err != nil {
		t.Fatal(err)
	}
	s.Components["postgres"] = Component{Name: "postgres", Present: true, WALAge: MaxRPO + time.Minute}
	if err := ValidateSnapshot(s); err == nil {
		t.Fatal("expected RPO failure")
	}
	if RestoreBudget() > MaxRTO {
		t.Fatalf("budget %s", RestoreBudget())
	}
	dir := t.TempDir()
	if _, err := WriteSnapshot(dir, FakeSnapshot(time.Now())); err != nil {
		t.Fatal(err)
	}
}

type memBucket struct{ items map[string]Object }

func (m memBucket) ListExpired(now time.Time) ([]Object, error) {
	var out []Object
	for _, o := range m.items {
		if !o.ExpiresAt.After(now) {
			out = append(out, o)
		}
	}
	return out, nil
}

func (m memBucket) Delete(key string) error {
	delete(m.items, key)
	return nil
}

func TestRetentionDeletesAt30Days(t *testing.T) {
	now := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	b := memBucket{items: map[string]Object{
		"fresh": {Key: "fresh", ExpiresAt: Expiry(now)},
		"due":   {Key: "due", ExpiresAt: now},
	}}
	n, err := RunRetention(b, now.Add(29*24*time.Hour))
	if err != nil || n != 1 || b.items["fresh"].Key != "fresh" || b.items["due"].Key != "" {
		t.Fatalf("n=%d items=%v err=%v", n, b.items, err)
	}
	n, err = RunRetention(b, now.Add(TranscriptRetention))
	if err != nil || n != 1 || len(b.items) != 0 {
		t.Fatalf("second n=%d items=%v err=%v", n, b.items, err)
	}
}

func TestMigrationsPaired(t *testing.T) {
	if err := CheckMigrations(filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
}

func TestHardeningReview(t *testing.T) {
	reviews, err := ReviewTree(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range reviews {
		if !r.OK {
			t.Fatalf("%s: %s", r.Name, r.Detail)
		}
	}
}
