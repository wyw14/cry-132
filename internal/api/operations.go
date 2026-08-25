package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/wyw14/cry-132/internal/service"
)

func (s *Server) listOperations(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"operations": s.runtime.Operations()})
}

func (s *Server) getOperation(writer http.ResponseWriter, request *http.Request) {
	operationID := chi.URLParam(request, "operationID")
	operation, ok := s.runtime.Operation(operationID)
	if !ok {
		writeJSON(writer, http.StatusNotFound, map[string]any{"error": "operation not found"})
		return
	}
	writeJSON(writer, http.StatusOK, operation)
}

func (s *Server) createOperation(writer http.ResponseWriter, request *http.Request) {
	var payload service.OperationRequest
	if err := decodeJSON(request, &payload); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	operation, err := s.runtime.Execute(request.Context(), payload)
	if err != nil {
		writeJSON(writer, http.StatusConflict, operation)
		return
	}
	writeJSON(writer, http.StatusAccepted, operation)
}
