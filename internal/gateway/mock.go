package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
)

// MockServer is an OpenAI-compatible stub used when SPIKE_MODE=mock.
type MockServer struct {
	Server   *httptest.Server
	Calls    atomic.Int64
	mu       sync.Mutex
	LastAuth string
}

func StartMockServer() *MockServer {
	m := &MockServer{}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", m.handleChat)
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	m.Server = httptest.NewServer(mux)
	return m
}

func (m *MockServer) URL() string { return m.Server.URL }

func (m *MockServer) Close() { m.Server.Close() }

func (m *MockServer) handleChat(w http.ResponseWriter, r *http.Request) {
	m.Calls.Add(1)
	m.mu.Lock()
	m.LastAuth = r.Header.Get("Authorization")
	m.mu.Unlock()

	var req ChatRequest
	_ = json.NewDecoder(r.Body).Decode(&req)

	user := ""
	for _, msg := range req.Messages {
		if msg.Role == "user" {
			user = msg.Content
		}
	}

	content := mockReply(user)
	resp := ChatResponse{
		ID:    "mock-1",
		Model: req.Model,
		Choices: []struct {
			Message ChatMessage `json:"message"`
		}{{Message: ChatMessage{Role: "assistant", Content: content}}},
	}
	resp.Usage.PromptTokens = int64(len(user)/4 + 10)
	resp.Usage.CompletionTokens = int64(len(content)/4 + 5)
	resp.Usage.TotalTokens = resp.Usage.PromptTokens + resp.Usage.CompletionTokens

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func mockReply(user string) string {
	lower := strings.ToLower(user)
	switch {
	case strings.Contains(lower, "edit") || strings.Contains(lower, "fix") || strings.Contains(lower, "bug"):
		return `TOOL: edit path=hello.go
--- old
func Hello() string {
        return "hello"
}
--- new
func Hello() string {
        return "hello, factory"
}
---`
	case strings.Contains(lower, "read"):
		return "TOOL: read path=hello.go"
	default:
		return "OK: mock model completed the request."
	}
}
