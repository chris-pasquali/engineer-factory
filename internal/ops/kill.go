package ops

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// AuditEntry is one append-only record. Clearing a kill does not remove it.
type AuditEntry struct {
	At     time.Time `json:"at"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
	Target string    `json:"target"`
	Detail string    `json:"detail"`
}

// Kill is an active stop for a scope. Scope "global" stops every repo.
type Kill struct {
	Scope     string    `json:"scope"`
	Reason    string    `json:"reason"`
	Actor     string    `json:"actor"`
	UpdatedAt time.Time `json:"updated_at"`
}

// KillBook is the persistent kill switch and its audit trail.
type KillBook interface {
	Put(ctx context.Context, k Kill) error
	Clear(ctx context.Context, scope, actor string) error
	List(ctx context.Context) ([]Kill, error)
	Audit(ctx context.Context) ([]AuditEntry, error)
}

var (
	activeMu sync.Mutex
	active   KillBook = NewMemoryBook()
)

// SetActive installs the book the gateway and the orchestrator consult.
func SetActive(b KillBook) {
	activeMu.Lock()
	defer activeMu.Unlock()
	if b == nil {
		b = NewMemoryBook()
	}
	active = b
}

// Active returns the process kill book.
func Active() KillBook {
	activeMu.Lock()
	defer activeMu.Unlock()
	return active
}

// SpendStopped reports whether new model spend and new runs must stop.
func SpendStopped() bool {
	kills, err := Active().List(context.Background())
	if err != nil {
		return true
	}
	for _, k := range kills {
		if k.Scope == "global" || k.Scope == "team" {
			return true
		}
	}
	return false
}

// MemoryBook is an in-process book. It does not survive a restart.
type MemoryBook struct {
	mu    sync.Mutex
	kills map[string]Kill
	audit []AuditEntry
}

func NewMemoryBook() *MemoryBook {
	return &MemoryBook{kills: map[string]Kill{}}
}

func (m *MemoryBook) Put(_ context.Context, k Kill) error {
	if k.Scope == "" {
		k.Scope = "global"
	}
	if k.UpdatedAt.IsZero() {
		k.UpdatedAt = time.Now().UTC()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.kills[k.Scope] = k
	m.audit = append(m.audit, AuditEntry{At: k.UpdatedAt, Actor: k.Actor, Action: "kill", Target: k.Scope, Detail: k.Reason})
	return nil
}

func (m *MemoryBook) Clear(_ context.Context, scope, actor string) error {
	if scope == "" {
		scope = "global"
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.kills, scope)
	m.audit = append(m.audit, AuditEntry{At: time.Now().UTC(), Actor: actor, Action: "kill_clear", Target: scope})
	return nil
}

func (m *MemoryBook) List(_ context.Context) ([]Kill, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Kill, 0, len(m.kills))
	for _, k := range m.kills {
		out = append(out, k)
	}
	return out, nil
}

func (m *MemoryBook) Audit(_ context.Context) ([]AuditEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := append([]AuditEntry(nil), m.audit...)
	return out, nil
}

// FileBook persists the book as JSON so a process restart keeps the switch on.
type FileBook struct {
	Path string
	mem  *MemoryBook
}

func OpenFileBook(path string) (*FileBook, error) {
	b := &FileBook{Path: path, mem: NewMemoryBook()}
	if err := b.load(); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return b, nil
}

type fileState struct {
	Kills []Kill       `json:"kills"`
	Audit []AuditEntry `json:"audit"`
}

func (b *FileBook) load() error {
	raw, err := os.ReadFile(b.Path)
	if err != nil {
		return err
	}
	var st fileState
	if err := json.Unmarshal(raw, &st); err != nil {
		return err
	}
	b.mem = NewMemoryBook()
	for _, k := range st.Kills {
		b.mem.kills[k.Scope] = k
	}
	b.mem.audit = st.Audit
	return nil
}

func (b *FileBook) flush() error {
	kills, _ := b.mem.List(context.Background())
	audit, _ := b.mem.Audit(context.Background())
	raw, err := json.MarshalIndent(fileState{Kills: kills, Audit: audit}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(b.Path), 0o750); err != nil {
		return err
	}
	tmp := b.Path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, b.Path)
}

func (b *FileBook) Put(ctx context.Context, k Kill) error {
	if err := b.mem.Put(ctx, k); err != nil {
		return err
	}
	return b.flush()
}

func (b *FileBook) Clear(ctx context.Context, scope, actor string) error {
	if err := b.mem.Clear(ctx, scope, actor); err != nil {
		return err
	}
	return b.flush()
}

func (b *FileBook) List(ctx context.Context) ([]Kill, error) { return b.mem.List(ctx) }

func (b *FileBook) Audit(ctx context.Context) ([]AuditEntry, error) { return b.mem.Audit(ctx) }
