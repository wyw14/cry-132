package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (s *Server) listEquipment(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"equipment": s.runtime.Equipment()})
}

func (s *Server) listInterlocks(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"interlocks": s.runtime.Interlocks()})
}

func (s *Server) listIncidents(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"incidents": s.runtime.Incidents()})
}

func (s *Server) resolveIncident(writer http.ResponseWriter, request *http.Request) {
	incident, err := s.runtime.ResolveIncident(chi.URLParam(request, "incidentID"))
	if err != nil {
		writeJSON(writer, http.StatusNotFound, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, incident)
}
