package notify_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/chris-pasquali/engineer-factory/internal/notify"
)

type memSender struct {
	on  bool
	got []string
}

func (m *memSender) Name() string  { return "mem" }
func (m *memSender) Enabled() bool { return m.on }
func (m *memSender) Send(_ context.Context, subject, body string) error {
	m.got = append(m.got, subject+"\n"+body)
	return nil
}

func TestRedactAndDedupe(t *testing.T) {
	email := &memSender{on: true}
	tg := &memSender{on: true}
	now := time.Date(2026, 11, 24, 8, 0, 0, 0, time.UTC)
	svc := notify.New(email, tg)
	svc.Now = func() time.Time { return now }
	svc.Operator = "chris@example.com"
	svc.BaseURL = "http://127.0.0.1:8080"
	body := "token AKIAIOSFODNN7EXAMPLE and sk-ant-secretvalue and ghp_abc123"
	d := svc.Dispatch(context.Background(), notify.Event{TaskID: "t1", Kind: "budget", Body: body, GateID: "g1"})
	if d.Email != "sent" || d.Telegram != "sent" {
		t.Fatalf("%+v", d)
	}
	if strings.Contains(email.got[0], "AKIA") || strings.Contains(email.got[0], "sk-ant") || strings.Contains(email.got[0], "ghp_") {
		t.Fatal(email.got[0])
	}
	if !strings.Contains(email.got[0], "[redacted]") || !strings.Contains(email.got[0], "task_id=t1") {
		t.Fatal(email.got[0])
	}
	again := svc.Dispatch(context.Background(), notify.Event{TaskID: "t1", Kind: "budget", Body: "again"})
	if !again.Deduped || len(email.got) != 1 {
		t.Fatalf("%+v %d", again, len(email.got))
	}
	svc.Ack("t1", "budget")
	now = now.Add(2 * time.Hour)
	acked := svc.Dispatch(context.Background(), notify.Event{TaskID: "t1", Kind: "budget", Body: "later"})
	if !acked.Deduped {
		t.Fatal("acked event was resent")
	}
}

func TestTelegramSkipsWhenUnset(t *testing.T) {
	email := &memSender{on: true}
	svc := notify.New(email, notify.TelegramConfig{})
	d := svc.Dispatch(context.Background(), notify.Event{TaskID: "t", Kind: "needs_human", Body: "stuck"})
	if d.Email != "sent" || d.Telegram != "skipped" {
		t.Fatalf("%+v", d)
	}
}

func TestRateLimit(t *testing.T) {
	email := &memSender{on: true}
	svc := notify.New(email, nil)
	svc.RateMax = 2
	svc.DedupeFor = 0
	for i := 0; i < 2; i++ {
		d := svc.Dispatch(context.Background(), notify.Event{TaskID: "t", Kind: string(rune('a' + i)), Body: "x"})
		if d.Limited {
			t.Fatal(i)
		}
	}
	d := svc.Dispatch(context.Background(), notify.Event{TaskID: "t", Kind: "c", Body: "x"})
	if !d.Limited {
		t.Fatal("expected limit")
	}
}

func TestTelegramMessageOmitsToken(t *testing.T) {
	var text string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/botsecret-token/sendMessage") {
			t.Fatalf("path %s", r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		text = string(b)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	cfg := notify.TelegramConfig{BotToken: "secret-token", ChatID: "1", BaseURL: srv.URL, Do: srv.Client().Do}
	svc := notify.New(nil, cfg)
	d := svc.Dispatch(context.Background(), notify.Event{TaskID: "t", Kind: "pr_ready", Body: "ready sk-live-secretvalue"})
	if d.Telegram != "sent" {
		t.Fatal(d.Telegram)
	}
	if strings.Contains(text, "secret-token") || strings.Contains(text, "sk-live") {
		t.Fatal(text)
	}
}

func TestSMTPRefusesPasswordInBody(t *testing.T) {
	cfg := notify.SMTPConfig{Host: "smtp.example", From: "a@b.c", To: "chris@example.com", Password: "s3cret"}
	err := cfg.Send(context.Background(), "sub", "password is s3cret")
	if err == nil {
		t.Fatal("expected refusal")
	}
}
