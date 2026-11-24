package runner

import (
	"context"
	"testing"
	"time"
)

func TestRetentionDeletesExpiredOnly(t *testing.T) {
	b := NewMemoryBlobs()
	now := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	_ = b.Put(context.Background(), Artifact{ObjectKey: "old", ExpiresAt: now.Add(-time.Hour), Body: []byte("x")})
	_ = b.Put(context.Background(), Artifact{ObjectKey: "fresh", ExpiresAt: now.Add(24 * time.Hour), Body: []byte("y")})
	n, err := Retain(context.Background(), b, now)
	if err != nil || n != 1 {
		t.Fatalf("deleted %d err %v", n, err)
	}
	if _, ok := b.Items["old"]; ok {
		t.Fatal("old remains")
	}
	if _, ok := b.Items["fresh"]; !ok {
		t.Fatal("fresh deleted")
	}
}

func TestDefaultExpiryIs30Days(t *testing.T) {
	b := NewMemoryBlobs()
	before := time.Now().UTC()
	if err := b.Put(context.Background(), Artifact{ObjectKey: "t", Body: []byte("hi")}); err != nil {
		t.Fatal(err)
	}
	got := b.Items["t"].ExpiresAt
	if got.Before(before.Add(29*24*time.Hour)) || got.After(before.Add(31*24*time.Hour)) {
		t.Fatalf("expiry %s", got)
	}
}
