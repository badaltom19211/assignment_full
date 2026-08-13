package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"deploycheck/backend/internal/domain"
	"deploycheck/backend/internal/store"
	"deploycheck/backend/internal/workflow"
)

const apiTestManifest = `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: checkout
spec:
  template:
    spec:
      containers:
        - name: api
          image: checkout:v1
          readinessProbe:
            httpGet: {path: /ready, port: 8080}
`

func TestHealth(t *testing.T) {
	handler, _ := newTestHandler(t)
	response := serve(handler, http.MethodGet, "/api/health", "")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if response.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("security headers were not applied")
	}
}

func TestCreateGetAndListRun(t *testing.T) {
	handler, service := newTestHandler(t)
	payload := `{"name":"checkout release","environment":"staging","manifest":` + quoted(apiTestManifest) + `}`

	createdResponse := serve(handler, http.MethodPost, "/api/runs", payload)
	if createdResponse.Code != http.StatusAccepted {
		t.Fatalf("create status = %d, want %d; body = %s", createdResponse.Code, http.StatusAccepted, createdResponse.Body.String())
	}
	var created domain.Run
	decodeResponse(t, createdResponse, &created)
	waitForRun(t, service, created.ID)

	getResponse := serve(handler, http.MethodGet, "/api/runs/"+created.ID, "")
	if getResponse.Code != http.StatusOK {
		t.Fatalf("get status = %d, want %d", getResponse.Code, http.StatusOK)
	}
	var fetched domain.Run
	decodeResponse(t, getResponse, &fetched)
	if fetched.Status != domain.RunCompleted || fetched.Summary == nil {
		t.Fatalf("fetched run = %#v, want completed run with summary", fetched)
	}

	listResponse := serve(handler, http.MethodGet, "/api/runs?limit=10", "")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d", listResponse.Code, http.StatusOK)
	}
	if strings.Contains(listResponse.Body.String(), apiTestManifest) {
		t.Fatal("list response exposed the full manifest")
	}
	var listed struct {
		Runs []runListItem `json:"runs"`
	}
	decodeResponse(t, listResponse, &listed)
	if len(listed.Runs) != 1 || listed.Runs[0].ID != created.ID {
		t.Fatalf("listed runs = %#v", listed.Runs)
	}
}

func TestCreateRunRejectsBadRequests(t *testing.T) {
	handler, _ := newTestHandler(t)
	tests := []struct {
		name       string
		body       string
		wantStatus int
	}{
		{name: "invalid JSON", body: `{`, wantStatus: http.StatusBadRequest},
		{name: "unknown field", body: `{"name":"release","environment":"staging","manifest":"kind: Deployment","extra":true}`, wantStatus: http.StatusBadRequest},
		{name: "invalid input", body: `{"name":"release","environment":"dev","manifest":"kind: Deployment"}`, wantStatus: http.StatusUnprocessableEntity},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := serve(handler, http.MethodPost, "/api/runs", test.body)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestUnknownRunReturnsNotFound(t *testing.T) {
	handler, _ := newTestHandler(t)
	response := serve(handler, http.MethodGet, "/api/runs/missing", "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
	}
}

func newTestHandler(t *testing.T) (http.Handler, *workflow.Service) {
	t.Helper()
	state, err := store.NewFileStore(filepath.Join(t.TempDir(), "runs.json"))
	if err != nil {
		t.Fatalf("NewFileStore() error = %v", err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	service := workflow.NewService(state, log)
	return New(service, log, ""), service
}

func serve(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func decodeResponse(t *testing.T, response *httptest.ResponseRecorder, destination any) {
	t.Helper()
	if err := json.NewDecoder(bytes.NewReader(response.Body.Bytes())).Decode(destination); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}

func quoted(value string) string {
	data, _ := json.Marshal(value)
	return string(data)
}

func waitForRun(t *testing.T, service *workflow.Service, id string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		run, err := service.Get(id)
		if err != nil {
			t.Fatalf("Get() error = %v", err)
		}
		if run.Status == domain.RunCompleted || run.Status == domain.RunFailed {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("run %s did not reach a terminal status", id)
}
