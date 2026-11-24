package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// TelegramConfig is optional. An empty token skips the channel.
type TelegramConfig struct {
	BotToken string
	ChatID   string
	BaseURL  string
	Do       func(req *http.Request) (*http.Response, error)
}

func (t TelegramConfig) Enabled() bool {
	return t.BotToken != "" && t.ChatID != ""
}

func (t TelegramConfig) Name() string { return "telegram" }

// Send posts sendMessage. The bot token stays in the request URL, never in the text.
func (t TelegramConfig) Send(ctx context.Context, subject, body string) error {
	if !t.Enabled() {
		return fmt.Errorf("telegram not configured")
	}
	text := subject + "\n" + body
	if strings.Contains(text, t.BotToken) {
		return fmt.Errorf("refusing to put the bot token in the message")
	}
	base := strings.TrimRight(t.BaseURL, "/")
	if base == "" {
		base = "https://api.telegram.org"
	}
	payload, _ := json.Marshal(map[string]string{"chat_id": t.ChatID, "text": text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/bot"+t.BotToken+"/sendMessage", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	do := t.Do
	if do == nil {
		do = http.DefaultClient.Do
	}
	res, err := do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, res.Body)
	if res.StatusCode >= 300 {
		return fmt.Errorf("telegram: %s", res.Status)
	}
	return nil
}
