package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/wyw14/cry-132/internal/service"
)

type Server struct {
	runtime *service.Runtime
	router  chi.Router
	started time.Time
}

func NewServer(runtime *service.Runtime) (*Server, error) {
	if runtime == nil {
		return nil, errors.New("API runtime is nil")
	}
	server := &Server{runtime: runtime, router: chi.NewRouter(), started: time.Now().UTC()}
	server.routes()
	return server, nil
}

func (s *Server) routes() {
	s.router.Use(middleware.RequestID)
	s.router.Use(middleware.RealIP)
	s.router.Use(middleware.Recoverer)
	s.router.Get("/healthz", s.health)
	s.router.Route("/api", func(router chi.Router) {
		router.Get("/operations", s.listOperations)
		router.Post("/operations", s.createOperation)
		router.Get("/operations/{operationID}", s.getOperation)
		router.Get("/equipment", s.listEquipment)
		router.Get("/interlocks", s.listInterlocks)
		router.Get("/incidents", s.listIncidents)
		router.Post("/incidents/{incidentID}/resolve", s.resolveIncident)
	})
}

func (s *Server) Handler() http.Handler {
	return s.router
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}

func decodeJSON(request *http.Request, destination any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(nil, request.Body, 1024*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if decoder.More() {
		return errors.New("request contains more than one JSON value")
	}
	return nil
}

func (s *Server) health(writer http.ResponseWriter, request *http.Request) {
	health, err := s.runtime.Store().Health()
	if err != nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"status": "unavailable", "error": err.Error()})
		return
	}
	status := "ready"
	code := http.StatusOK
	if !health.Ready() {
		status = "degraded"
		code = http.StatusServiceUnavailable
	}
	plan, err := s.runtime.RecoveryPlan()
	if err != nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"status": "unavailable", "error": err.Error()})
		return
	}
	writeJSON(writer, code, map[string]any{
		"status":            status,
		"uptime_seconds":    int64(time.Since(s.started).Seconds()),
		"journal":           health,
		"recovery_revision": plan.Revision,
	})
}
