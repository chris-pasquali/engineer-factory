package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/chris-pasquali/engineer-factory/internal/auth"
	"github.com/chris-pasquali/engineer-factory/internal/domain"
	"github.com/chris-pasquali/engineer-factory/internal/orchestrator"
	"github.com/chris-pasquali/engineer-factory/internal/store"
)

// Server is the factory HTTP API.
type Server struct {
	Store      store.TaskRepository
	Starter    orchestrator.WorkflowStarter
	AdminToken string
	Mux        *http.ServeMux
}

func NewServer(st store.TaskRepository, starter orchestrator.WorkflowStarter, adminToken string) *Server {
	s := &Server{Store: st, Starter: starter, AdminToken: adminToken, Mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return auth.Middleware(s.AdminToken)(s.Mux)
}

func (s *Server) routes() {
	s.Mux.HandleFunc("/healthz", s.handleHealth)
	s.Mux.HandleFunc("/readyz", s.handleHealth)
	s.Mux.HandleFunc("/v1/tasks", s.handleTasks)
	s.Mux.HandleFunc("/v1/tasks/", s.handleTaskByID)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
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

func (s *Server) handleTaskByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/tasks/")
	id = strings.Trim(id, "/")
	if id == "" {
		http.Error(w, `{"error":"missing id"}`, http.StatusBadRequest)
		return
	}
	t, err := s.Store.GetTask(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}
		http.Error(w, `{"error":"internal"}`, http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, t)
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

	t, err := s.Store.CreateTask(r.Context(), req)
	if err != nil {
		http.Error(w, `{"error":"create failed"}`, http.StatusInternalServerError)
		return
	}

	if s.Starter != nil {
		wfID, err := s.Starter.StartTaskWorkflow(r.Context(), t.ID)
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
