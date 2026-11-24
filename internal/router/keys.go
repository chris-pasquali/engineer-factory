package router

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// KeyAPI calls LiteLLM POST /key/generate. It sends the master key only to the gateway,
// never a provider API key.
type KeyAPI struct {
	BaseURL   string
	MasterKey string
	Do        func(req *http.Request) (*http.Response, error)
}

// Issue asks the gateway for a virtual key capped at maxUSD.
// An empty master key refuses rather than inventing a live LiteLLM key.
func (k KeyAPI) Issue(ctx context.Context, taskID, runID string, maxUSD float64) (string, error) {
	if k.MasterKey == "" {
		return "", fmt.Errorf("litellm master key not configured")
	}
	base := strings.TrimRight(k.BaseURL, "/")
	body, _ := json.Marshal(map[string]any{
		"max_budget": maxUSD,
		"metadata":   map[string]string{"task_id": taskID, "run_id": runID},
		"key_alias":  "task-" + taskID + "-" + runID,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/key/generate", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+k.MasterKey)
	req.Header.Set("Content-Type", "application/json")
	do := k.Do
	if do == nil {
		do = http.DefaultClient.Do
	}
	res, err := do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return "", fmt.Errorf("litellm key generate: %s", res.Status)
	}
	var out struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	if out.Key == "" {
		return "", fmt.Errorf("litellm returned an empty virtual key")
	}
	return out.Key, nil
}
