package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/wyw14/cry-132/internal/service"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	config := service.DefaultConfig(t.TempDir())
	config.LoaderTravelTime = 0
	runtime, err := service.Open(config)
	if err != nil {
		t.Fatal(err)
	}
	server, err := NewServer(runtime)
	if err != nil {
		t.Fatal(err)
	}
	return server
}

func requestJSON(t *testing.T, handler http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var encoded []byte
	if body != nil {
		var err error
		encoded, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(method, path, bytes.NewReader(encoded))
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestHTTPRoutesExposeLiveRuntime(t *testing.T) {
	server := newTestServer(t)
	handler := server.Handler()
	for _, path := range []string{
		"/healthz",
		"/api/operations",
		"/api/equipment",
		"/api/interlocks",
		"/api/incidents",
	} {
		response := requestJSON(t, handler, http.MethodGet, path, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("%s returned %d: %s", path, response.Code, response.Body.String())
		}
		if response.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("%s returned wrong content type", path)
		}
	}
	response := requestJSON(t, handler, http.MethodPost, "/api/operations", service.OperationRequest{
		Kind:       "start_run",
		LineID:     "line-1",
		PreformID:  "preform-1",
		Generation: 1,
	})
	if response.Code != http.StatusAccepted {
		t.Fatalf("start run returned %d: %s", response.Code, response.Body.String())
	}
	var operation map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &operation); err != nil {
		t.Fatal(err)
	}
	if operation["status"] != "succeeded" || operation["run_id"] == "" {
		t.Fatalf("unexpected operation response: %#v", operation)
	}
	operationID, _ := operation["id"].(string)
	response = requestJSON(t, handler, http.MethodGet, "/api/operations/"+operationID, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("operation lookup returned %d: %s", response.Code, response.Body.String())
	}
}

func TestHTTPRejectsUnknownOperationAndRecordsIncident(t *testing.T) {
	server := newTestServer(t)
	handler := server.Handler()
	response := requestJSON(t, handler, http.MethodPost, "/api/operations", service.OperationRequest{
		Kind:  "unknown",
		RunID: "run-missing",
	})
	if response.Code != http.StatusConflict {
		t.Fatalf("unknown operation returned %d: %s", response.Code, response.Body.String())
	}
	response = requestJSON(t, handler, http.MethodGet, "/api/incidents", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("incident list returned %d", response.Code)
	}
	var payload struct {
		Incidents []struct {
			ID         string    `json:"id"`
			OccurredAt time.Time `json:"occurred_at"`
		} `json:"incidents"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Incidents) != 1 || payload.Incidents[0].ID == "" || payload.Incidents[0].OccurredAt.IsZero() {
		t.Fatalf("unexpected incidents: %#v", payload.Incidents)
	}
	response = requestJSON(t, handler, http.MethodPost, "/api/incidents/"+payload.Incidents[0].ID+"/resolve", nil)
	if response.Code != http.StatusOK {
		t.Fatalf("resolve incident returned %d: %s", response.Code, response.Body.String())
	}
}
