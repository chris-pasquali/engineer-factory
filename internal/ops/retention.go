package ops

import (
	"fmt"
	"time"
)

// TranscriptRetention is the default lifetime of transcripts, diffs, and command logs.
const TranscriptRetention = 30 * 24 * time.Hour

// Object is one stored artifact the retention job may delete.
type Object struct {
	Key       string
	ExpiresAt time.Time
}

// Bucket is the artifact store the retention job talks to.
type Bucket interface {
	ListExpired(now time.Time) ([]Object, error)
	Delete(key string) error
}

// RunRetention deletes objects whose expiry is at or before now.
func RunRetention(b Bucket, now time.Time) (int, error) {
	if b == nil {
		return 0, fmt.Errorf("retention bucket is nil")
	}
	expired, err := b.ListExpired(now)
	if err != nil {
		return 0, err
	}
	for _, o := range expired {
		if err := b.Delete(o.Key); err != nil {
			return 0, err
		}
	}
	return len(expired), nil
}

// Expiry is the timestamp a new transcript should carry.
func Expiry(now time.Time) time.Time {
	return now.UTC().Add(TranscriptRetention)
}
