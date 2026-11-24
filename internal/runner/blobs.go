package runner

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

const TranscriptRetention = 30 * 24 * time.Hour

// Artifact is one stored run output.
type Artifact struct {
	ID        string
	RunID     string
	Kind      string
	ObjectKey string
	ExpiresAt time.Time
	Body      []byte
}

// Blobs stores transcripts, diffs, and command logs.
type Blobs interface {
	Put(ctx context.Context, a Artifact) error
	ListExpired(ctx context.Context, now time.Time) ([]Artifact, error)
	Delete(ctx context.Context, objectKey string) error
}

// MemoryBlobs is the test double for MinIO.
type MemoryBlobs struct {
	Items map[string]Artifact
}

func NewMemoryBlobs() *MemoryBlobs {
	return &MemoryBlobs{Items: map[string]Artifact{}}
}

func (m *MemoryBlobs) Put(ctx context.Context, a Artifact) error {
	_ = ctx
	if a.ObjectKey == "" {
		return fmt.Errorf("empty object key")
	}
	if a.ExpiresAt.IsZero() {
		a.ExpiresAt = time.Now().UTC().Add(TranscriptRetention)
	}
	cp := a
	cp.Body = append([]byte(nil), a.Body...)
	m.Items[a.ObjectKey] = cp
	return nil
}

func (m *MemoryBlobs) ListExpired(ctx context.Context, now time.Time) ([]Artifact, error) {
	_ = ctx
	var out []Artifact
	for _, a := range m.Items {
		if !a.ExpiresAt.After(now) {
			out = append(out, a)
		}
	}
	return out, nil
}

func (m *MemoryBlobs) Delete(ctx context.Context, objectKey string) error {
	_ = ctx
	delete(m.Items, objectKey)
	return nil
}

// MinIOBlobs writes to an S3-compatible bucket. Credentials stay on the host.
type MinIOBlobs struct {
	Client *minio.Client
	Bucket string
}

func NewMinIOBlobs(endpoint, access, secret, bucket string, secure bool) (*MinIOBlobs, error) {
	cl, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(access, secret, ""),
		Secure: secure,
	})
	if err != nil {
		return nil, err
	}
	return &MinIOBlobs{Client: cl, Bucket: bucket}, nil
}

func (m *MinIOBlobs) Put(ctx context.Context, a Artifact) error {
	_, err := m.Client.PutObject(ctx, m.Bucket, a.ObjectKey, bytes.NewReader(a.Body), int64(len(a.Body)), minio.PutObjectOptions{})
	return err
}

func (m *MinIOBlobs) ListExpired(ctx context.Context, now time.Time) ([]Artifact, error) {
	var out []Artifact
	for obj := range m.Client.ListObjects(ctx, m.Bucket, minio.ListObjectsOptions{Recursive: true}) {
		if obj.Err != nil {
			return nil, obj.Err
		}
		// Object mtime is not the retention clock. Callers should pass keys
		// already expired in Postgres. This lists objects whose LastModified
		// is older than the retention window as a backstop.
		if obj.LastModified.Add(TranscriptRetention).Before(now) || obj.LastModified.Equal(now) {
			out = append(out, Artifact{ObjectKey: obj.Key, ExpiresAt: obj.LastModified.Add(TranscriptRetention)})
		}
	}
	return out, nil
}

func (m *MinIOBlobs) Delete(ctx context.Context, objectKey string) error {
	return m.Client.RemoveObject(ctx, m.Bucket, objectKey, minio.RemoveObjectOptions{})
}

// Retain deletes artifacts whose expiry is at or before now.
func Retain(ctx context.Context, blobs Blobs, now time.Time) (int, error) {
	expired, err := blobs.ListExpired(ctx, now)
	if err != nil {
		return 0, err
	}
	for _, a := range expired {
		if err := blobs.Delete(ctx, a.ObjectKey); err != nil {
			return 0, err
		}
	}
	return len(expired), nil
}
