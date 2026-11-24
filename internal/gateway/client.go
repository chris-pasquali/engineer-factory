package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
	"github.com/chris-pasquali/engineer-factory/internal/ops"
)

// Client talks to LiteLLM (or our mock) behind the factory gateway interface.
type Client struct {
	BaseURL    string
	VirtualKey string
	HTTP       *http.Client
	OnUsage    func(domain.UsageLedgerEntry)
	TaskID     string
	RunID      string
	// Blocked, when set, replaces the process kill switch. A nil Blocked
	// still refuses the call when the active kill book stops spend.
	Blocked func() bool
}

func NewClient(baseURL, virtualKey string) *Client {
	return &Client{
		BaseURL:    stringsTrimRightSlash(baseURL),
		VirtualKey: virtualKey,
		HTTP:       &http.Client{Timeout: 120 * time.Second},
	}
}

func stringsTrimRightSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatRequest struct {
	Model    string        `json:"model"`
	Messages []ChatMessage `json:"messages"`
}

type ChatResponse struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Choices []struct {
		Message ChatMessage `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int64 `json:"prompt_tokens"`
		CompletionTokens int64 `json:"completion_tokens"`
		TotalTokens      int64 `json:"total_tokens"`
	} `json:"usage"`
}

// ChatCompletion performs one OpenAI-compatible chat completion and records usage.
func (c *Client) ChatCompletion(ctx context.Context, model string, messages []ChatMessage) (*ChatResponse, error) {
	blocked := c.Blocked
	if blocked == nil {
		blocked = ops.SpendStopped
	}
	if blocked() {
		return nil, fmt.Errorf("gateway status 403: kill switch")
	}
	body, err := json.Marshal(ChatRequest{Model: model, Messages: messages})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.VirtualKey)

	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("gateway status %d: %s", res.StatusCode, string(raw))
	}
	var out ChatResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out.Model == "" {
		out.Model = model
	}
	c.recordUsage(out)
	return &out, nil
}

func (c *Client) recordUsage(out ChatResponse) {
	if c.OnUsage == nil {
		return
	}
	cost := estimateCostUSD(out.Model, out.Usage.PromptTokens, out.Usage.CompletionTokens)
	c.OnUsage(domain.UsageLedgerEntry{
		ID:           uuid.NewString(),
		TaskID:       c.TaskID,
		RunID:        c.RunID,
		Model:        out.Model,
		InputTokens:  out.Usage.PromptTokens,
		OutputTokens: out.Usage.CompletionTokens,
		CostUSD:      cost,
		CostSource:   "gateway",
		PriceBookRev: "spike-v0",
		CreatedAt:    time.Now().UTC(),
	})
}

func estimateCostUSD(model string, in, out int64) float64 {
	// Rough book for spike attribution; live LiteLLM may return cost separately later.
	_ = model
	return float64(in)*0.000003 + float64(out)*0.000015
}

// IssueVirtualKey returns a per-run key name. In mock mode the key is opaque;
// with LiteLLM master key, callers should create a key via admin API (documented for live).
func IssueVirtualKey(runID string) string {
	return "sk-factory-" + runID
}
