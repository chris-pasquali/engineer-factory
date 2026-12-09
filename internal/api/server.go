package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/chris-pasquali/engineer-factory/internal/auth"
	"github.com/chris-pasquali/engineer-factory/internal/domain"
	githubintake "github.com/chris-pasquali/engineer-factory/internal/intake/github"
	"github.com/chris-pasquali/engineer-factory/internal/notify"
	"github.com/chris-pasquali/engineer-factory/internal/ops"
	"github.com/chris-pasquali/engineer-factory/internal/orchestrator"
	"github.com/chris-pasquali/engineer-factory/internal/pipeline"
	"github.com/chris-pasquali/engineer-factory/internal/store"
)

// Server is the factory HTTP API.
type Server struct {
	Store         store.TaskRepository
	Starter       orchestrator.WorkflowStarter
	AdminToken    string
	WebhookSecret string
	Notifier      *notify.Service
	Kills         ops.KillBook
	Ready         func(context.Context) error
	Mux           *http.ServeMux
	GitHubHandler http.Handler
}

func NewServer(st store.TaskRepository, starter orchestrator.WorkflowStarter, adminToken, webhookSecret string) *Server {
	s := &Server{
		Store:         st,
		Starter:       starter,
		AdminToken:    adminToken,
		WebhookSecret: webhookSecret,
		Mux:           http.NewServeMux(),
	}
	s.GitHubHandler = &githubintake.Handler{
		Store:         st,
		Starter:       starter,
		WebhookSecret: webhookSecret,
	}
	s.Kills = ops.NewMemoryBook()
	ops.SetActive(s.Kills)
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return auth.Middleware(s.AdminToken)(s.Mux)
}

func (s *Server) routes() {
	s.Mux.HandleFunc("/healthz", s.handleLive)
	s.Mux.HandleFunc("/readyz", s.handleReady)
	s.Mux.Handle("/hooks/github", s.GitHubHandler)
	s.Mux.HandleFunc("/v1/tasks", s.handleTasks)
	s.Mux.HandleFunc("/v1/tasks/", s.handleTaskSubroutes)
	s.Mux.HandleFunc("/v1/pipeline", s.handlePipeline)
	s.Mux.HandleFunc("/v1/inbox", s.handleInbox)
	s.Mux.HandleFunc("/v1/gates/", s.handleGates)
	s.Mux.HandleFunc("/v1/controls/kill", s.handleKill)
}

func (s *Server) book() ops.KillBook {
	if s.Kills == nil {
		s.Kills = ops.NewMemoryBook()
	}
	return s.Kills
}

func (s *Server) handleKill(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		kills, err := s.book().List(r.Context())
		if err != nil {
			http.Error(w, `{"error":"kill book"}`, http.StatusServiceUnavailable)
			return
		}
		out := map[string]string{}
		for _, k := range kills {
			out[k.Scope] = k.Reason
		}
		writeJSON(w, http.StatusOK, map[string]any{"kills": out})
	case http.MethodPost:
		var body struct {
			Scope  string `json:"scope"`
			Reason string `json:"reason"`
			Clear  bool   `json:"clear"`
			Actor  string `json:"actor"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
			return
		}
		if body.Scope == "" {
			body.Scope = "global"
		}
		if body.Actor == "" {
			body.Actor = "api"
		}
		if body.Clear {
			if err := s.book().Clear(r.Context(), body.Scope, body.Actor); err != nil {
				http.Error(w, `{"error":"kill book"}`, http.StatusServiceUnavailable)
				return
			}
			ops.SetActive(s.book())
			writeJSON(w, http.StatusOK, map[string]string{"scope": body.Scope, "status": "cleared"})
			return
		}
		if strings.TrimSpace(body.Reason) == "" {
			http.Error(w, `{"error":"reason required"}`, http.StatusBadRequest)
			return
		}
		if err := s.book().Put(r.Context(), ops.Kill{Scope: body.Scope, Reason: strings.TrimSpace(body.Reason), Actor: body.Actor}); err != nil {
			http.Error(w, `{"error":"kill book"}`, http.StatusServiceUnavailable)
			return
		}
		ops.SetActive(s.book())
		writeJSON(w, http.StatusOK, map[string]string{"scope": body.Scope, "status": "stopped"})
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleLive(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	err := ops.Ready(r.Context(), s.Ready)
	if err != nil {
		ops.AlertUnready(r.Context(), s.Notifier, err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not ready", "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		s.createTask(w, r)
	case http.MethodGet:
		s.listTasks(w, r)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleTaskSubroutes(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/v1/tasks/")
	path = strings.Trim(path, "/")
	parts := strings.Split(path, "/")
	if len(parts) == 0 || parts[0] == "" {
		http.Error(w, `{"error":"missing id"}`, http.StatusBadRequest)
		return
	}
	id := parts[0]
	if len(parts) == 1 {
		if r.Method != http.MethodGet {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		t, err := s.Store.GetTask(r.Context(), id)
		if err != nil {
			writeStoreErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, t)
		return
	}
	switch parts[1] {
	case "cancel":
		if r.Method != http.MethodPost {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		t, err := s.Store.CancelTask(r.Context(), id, "api")
		if err != nil {
			writeStoreErr(w, err)
			return
		}
		if sig, ok := s.Starter.(orchestrator.WorkflowSignals); ok {
			_ = sig.SignalCancel(r.Context(), id, "api")
		}
		writeJSON(w, http.StatusOK, t)
	case "events":
		if r.Method != http.MethodGet {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		events, err := s.Store.ListEvents(r.Context(), id, 100)
		if err != nil {
			http.Error(w, `{"error":"list events failed"}`, http.StatusInternalServerError)
			return
		}
		if events == nil {
			events = []domain.TaskEvent{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"events": events})
	case "pipeline":
		if r.Method != http.MethodGet {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		view, err := s.projectTask(r.Context(), id)
		if err != nil {
			writeStoreErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, view)
	default:
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
	}
}

func (s *Server) handlePipeline(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	tasks, err := s.Store.ListTasks(r.Context(), 50)
	if err != nil {
		http.Error(w, `{"error":"list failed"}`, http.StatusInternalServerError)
		return
	}
	views := make([]pipeline.View, 0, len(tasks))
	for _, task := range tasks {
		view, err := s.projectTask(r.Context(), task.ID)
		if err != nil {
			http.Error(w, `{"error":"pipeline failed"}`, http.StatusInternalServerError)
			return
		}
		views = append(views, view)
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": views})
}

func (s *Server) projectTask(ctx context.Context, id string) (pipeline.View, error) {
	task, err := s.Store.GetTask(ctx, id)
	if err != nil {
		return pipeline.View{}, err
	}
	events, err := s.Store.ListEvents(ctx, id, 200)
	if err != nil {
		return pipeline.View{}, err
	}
	gates, err := s.Store.ListGatesByTask(ctx, id)
	if err != nil {
		return pipeline.View{}, err
	}
	runs, err := s.Store.ListRuns(ctx, id)
	if err != nil {
		return pipeline.View{}, err
	}
	usage, err := s.Store.ListUsageByTask(ctx, id)
	if err != nil {
		return pipeline.View{}, err
	}
	return pipeline.Project(*task, events, gates, runs, usage), nil
}

func (s *Server) handleInbox(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	items, err := s.Store.ListInbox(r.Context())
	if err != nil {
		http.Error(w, `{"error":"inbox failed"}`, http.StatusInternalServerError)
		return
	}
	if items == nil {
		items = []domain.InboxItem{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleGates(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/v1/gates/")
	path = strings.Trim(path, "/")
	parts := strings.Split(path, "/")
	if len(parts) < 2 || parts[1] != "answer" {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req domain.AnswerGateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Decision) == "" {
		http.Error(w, `{"error":"decision required"}`, http.StatusBadRequest)
		return
	}
	g, err := s.Store.AnswerGate(r.Context(), parts[0], req)
	if err != nil {
		writeStoreErr(w, err)
		return
	}
	if sig, ok := s.Starter.(orchestrator.WorkflowSignals); ok {
		_ = sig.SignalGate(r.Context(), g.TaskID, g.Type, req.Decision)
	}
	if s.Notifier != nil {
		s.Notifier.Ack(g.TaskID, g.Type)
	}
	writeJSON(w, http.StatusOK, g)
}

func (s *Server) createTask(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		http.Error(w, `{"error":"title required"}`, http.StatusBadRequest)
		return
	}
	if req.Source == "" {
		req.Source = "api"
	}

	t, err := s.Store.CreateTask(r.Context(), req)
	if err != nil {
		http.Error(w, `{"error":"create failed"}`, http.StatusInternalServerError)
		return
	}

	// Only start workflow if this was a fresh create (status still received and no prior workflow event race).
	if s.Starter != nil && t.Status == domain.TaskReceived {
		wfID, err := orchestrator.StartForTask(r.Context(), s.Starter, *t)
		if err != nil {
			_ = s.Store.AppendEvent(r.Context(), t.ID, "workflow_start_failed", "api", map[string]any{"error": err.Error()})
		} else {
			_ = s.Store.SetTemporalWorkflowID(r.Context(), t.ID, wfID)
			_ = s.Store.AppendEvent(r.Context(), t.ID, "workflow_started", "api", map[string]any{"workflow_id": wfID})
		}
	}

	if refreshed, err := s.Store.GetTask(r.Context(), t.ID); err == nil {
		t = refreshed
	}
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	tasks, err := s.Store.ListTasks(r.Context(), 50)
	if err != nil {
		http.Error(w, `{"error":"list failed"}`, http.StatusInternalServerError)
		return
	}
	if tasks == nil {
		tasks = []domain.Task{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": tasks})
}

func writeStoreErr(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		return
	}
	http.Error(w, `{"error":"internal"}`, http.StatusInternalServerError)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// ListenAndServe starts the HTTP server.
func (s *Server) ListenAndServe(addr string) error {
	srv := &http.Server{Addr: addr, Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	return srv.ListenAndServe()
}
