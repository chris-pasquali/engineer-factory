package router

import (
	"fmt"
	"sync"
)

// ErrHardLimit is returned when a virtual key's spend would pass its cap.
var ErrHardLimit = fmt.Errorf("budget hard limit")

// Price is one row of the price book. Self-hosted models cost $0; tokens are still counted.
type Price struct {
	Model            string
	InputPerMillion  float64
	OutputPerMillion float64
	SelfHosted       bool
}

// Cost returns USD and total tokens. Self-hosted spend is zero.
func Cost(p Price, inputTokens, outputTokens int64) (usd float64, tokens int64) {
	tokens = inputTokens + outputTokens
	if p.SelfHosted {
		return 0, tokens
	}
	usd = float64(inputTokens)/1_000_000*p.InputPerMillion + float64(outputTokens)/1_000_000*p.OutputPerMillion
	return usd, tokens
}

// VirtualKey is a per-run credential. It is not a provider key.
type VirtualKey struct {
	Token  string
	TaskID string
	RunID  string
	MaxUSD float64
	Spent  float64
	Tokens int64
}

// Ledger issues virtual keys and enforces hard caps in-process.
// A live LiteLLM proxy is used only by KeyAPI when a master key is configured.
type Ledger struct {
	mu   sync.Mutex
	keys map[string]*VirtualKey
	seq  int
}

func NewLedger() *Ledger {
	return &Ledger{keys: map[string]*VirtualKey{}}
}

var defaultLedger = NewLedger()

// DefaultLedger is the process-local key ledger used when LiteLLM is not configured.
func DefaultLedger() *Ledger { return defaultLedger }

// Issue creates a key. MaxUSD 0 means no per-task cap (there is no default cap).
func (l *Ledger) Issue(taskID, runID string, maxUSD float64) VirtualKey {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seq++
	k := &VirtualKey{
		Token:  fmt.Sprintf("sk-factory-%s-%s-%d", taskID, runID, l.seq),
		TaskID: taskID,
		RunID:  runID,
		MaxUSD: maxUSD,
	}
	l.keys[k.Token] = k
	return *k
}

// Charge applies a model call. A hard cap rejects the call and leaves spend unchanged.
func (l *Ledger) Charge(token string, usd float64, tokens int64) (VirtualKey, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	k, ok := l.keys[token]
	if !ok {
		return VirtualKey{}, fmt.Errorf("unknown virtual key")
	}
	if k.MaxUSD > 0 && k.Spent+usd > k.MaxUSD {
		return *k, ErrHardLimit
	}
	k.Spent += usd
	k.Tokens += tokens
	return *k, nil
}
