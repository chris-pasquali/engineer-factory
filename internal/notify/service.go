package notify

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Event is one human-facing signal. Bodies are redacted before they leave the process.
type Event struct {
	TaskID string
	GateID string
	Kind   string
	Body   string
	PRURL  string
	Link   string
}

// Delivery is what one dispatch did. Unconfigured channels are skipped, not failed.
type Delivery struct {
	Email    string
	Telegram string
	Deduped  bool
	Limited  bool
	ID       string
}

// Sender delivers one already-redacted message.
type Sender interface {
	Name() string
	Enabled() bool
	Send(ctx context.Context, subject, body string) error
}

// Service routes events to email (always, when configured) and Telegram (when configured).
type Service struct {
	Email     Sender
	Telegram  Sender
	Operator  string
	BaseURL   string
	DedupeFor time.Duration
	RateEvery time.Duration
	RateMax   int
	Now       func() time.Time

	mu    sync.Mutex
	seen  map[string]time.Time
	sent  []time.Time
	acked map[string]bool
	inbox []Event
}

func New(email, telegram Sender) *Service {
	return &Service{
		Email:     email,
		Telegram:  telegram,
		DedupeFor: time.Hour,
		RateEvery: time.Minute,
		RateMax:   10,
		Now:       time.Now,
		seen:      map[string]time.Time{},
		acked:     map[string]bool{},
	}
}

// Disabled returns a service with no channels. Dispatch records the inbox item and sends nothing.
func Disabled() *Service { return New(nil, nil) }

func (s *Service) Dispatch(ctx context.Context, ev Event) Delivery {
	if s == nil {
		return Delivery{}
	}
	ev.Body = Redact(ev.Body)
	if ev.Link == "" && s.BaseURL != "" {
		ev.Link = strings.TrimRight(s.BaseURL, "/") + "/inbox?task=" + ev.TaskID
		if ev.GateID != "" {
			ev.Link += "&gate=" + ev.GateID
		}
	}
	key := ev.TaskID + ":" + ev.Kind
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.acked[key] {
		return Delivery{Deduped: true, ID: key}
	}
	if t, ok := s.seen[key]; ok && now.Sub(t) < s.DedupeFor {
		return Delivery{Deduped: true, ID: key}
	}
	if s.rateLimited(now) {
		return Delivery{Limited: true, ID: key}
	}
	s.seen[key] = now
	s.sent = append(s.sent, now)
	s.inbox = append(s.inbox, ev)
	subject := fmt.Sprintf("[factory] %s %s", ev.Kind, ev.TaskID)
	body := s.render(ev)
	d := Delivery{ID: key, Email: "skipped", Telegram: "skipped"}
	if s.Email != nil && s.Email.Enabled() {
		if err := s.Email.Send(ctx, subject, body); err != nil {
			d.Email = "unsent"
		} else {
			d.Email = "sent"
		}
	}
	if s.Telegram != nil && s.Telegram.Enabled() {
		if err := s.Telegram.Send(ctx, subject, body); err != nil {
			d.Telegram = "unsent"
		} else {
			d.Telegram = "sent"
		}
	}
	return d
}

// Ack marks a task signal acknowledged so a later SLA does not send it again.
func (s *Service) Ack(taskID, kind string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.acked[taskID+":"+kind] = true
}

func (s *Service) Inbox() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Event, len(s.inbox))
	copy(out, s.inbox)
	return out
}

func (s *Service) render(ev Event) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Task %s\nSignal %s\n", ev.TaskID, ev.Kind)
	if ev.Body != "" {
		b.WriteString(ev.Body)
		b.WriteString("\n")
	}
	if ev.PRURL != "" {
		b.WriteString("PR " + ev.PRURL + "\n")
	}
	if ev.Link != "" {
		b.WriteString("Open " + ev.Link + "\n")
	}
	b.WriteString("MCP task_id=" + ev.TaskID + "\n")
	if s.Operator != "" {
		b.WriteString("Operator " + s.Operator + "\n")
	}
	return Redact(b.String())
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) rateLimited(now time.Time) bool {
	if s.RateMax <= 0 {
		return false
	}
	cutoff := now.Add(-s.RateEvery)
	n := 0
	fresh := s.sent[:0]
	for _, t := range s.sent {
		if t.After(cutoff) {
			fresh = append(fresh, t)
			n++
		}
	}
	s.sent = fresh
	return n >= s.RateMax
}

var secretRes = []*regexp.Regexp{
	regexp.MustCompile(`AKIA[0-9A-Z]{16}`),
	regexp.MustCompile(`ghp_[A-Za-z0-9]+`),
	regexp.MustCompile(`sk-[A-Za-z0-9_-]{8,}`),
	regexp.MustCompile(`(?i)bearer [A-Za-z0-9._\-]+`),
	regexp.MustCompile(`(?is)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`),
}

// Redact removes credentials from a notification body.
func Redact(s string) string {
	for _, re := range secretRes {
		s = re.ReplaceAllString(s, "[redacted]")
	}
	return s
}
