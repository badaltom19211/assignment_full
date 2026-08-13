package workflow

import (
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"deploycheck/backend/internal/domain"
	"deploycheck/backend/internal/store"
)

const testManifest = `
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
            httpGet:
              path: /ready
              port: 8080
`

func TestSubmitCompletesWorkflow(t *testing.T) {
	service := newTestService(t)

	created, err := service.Submit(SubmitInput{
		Name: "checkout release", Environment: "staging", Manifest: testManifest,
	})
	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}

	completed := waitForTerminalRun(t, service, created.ID)
	if completed.Status != domain.RunCompleted {
		t.Fatalf("status = %q, want completed; error = %q", completed.Status, completed.Error)
	}
	if completed.Summary == nil {
		t.Fatal("summary is nil after completed workflow")
	}
	for _, step := range completed.Steps {
		if step.Status != domain.StepCompleted {
			t.Fatalf("step %q status = %q, want completed", step.ID, step.Status)
		}
	}
}

func TestSubmitFailsMalformedManifest(t *testing.T) {
	service := newTestService(t)

	created, err := service.Submit(SubmitInput{
		Name: "broken release", Environment: "staging", Manifest: "metadata: [broken",
	})
	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}

	failed := waitForTerminalRun(t, service, created.ID)
	if failed.Status != domain.RunFailed {
		t.Fatalf("status = %q, want failed", failed.Status)
	}
	if !strings.Contains(failed.Error, "document 1") {
		t.Fatalf("error = %q, want document context", failed.Error)
	}
	if failed.Steps[0].Status != domain.StepFailed {
		t.Fatalf("parse step status = %q, want failed", failed.Steps[0].Status)
	}
}

func TestSubmitValidatesInput(t *testing.T) {
	service := newTestService(t)
	tests := []struct {
		name  string
		input SubmitInput
		want  string
	}{
		{name: "missing name", input: SubmitInput{Environment: "staging", Manifest: testManifest}, want: "name is required"},
		{name: "invalid environment", input: SubmitInput{Name: "release", Environment: "dev", Manifest: testManifest}, want: "environment must be staging or production"},
		{name: "missing manifest", input: SubmitInput{Name: "release", Environment: "staging"}, want: "manifest is required"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.Submit(test.input)
			if err == nil || err.Error() != test.want {
				t.Fatalf("Submit() error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestRetryCreatesNewRun(t *testing.T) {
	service := newTestService(t)
	original, err := service.Submit(SubmitInput{
		Name: "checkout release", Environment: "production", Manifest: testManifest,
	})
	if err != nil {
		t.Fatal(err)
	}
	waitForTerminalRun(t, service, original.ID)

	retry, err := service.Retry(original.ID)
	if err != nil {
		t.Fatalf("Retry() error = %v", err)
	}
	if retry.ID == original.ID {
		t.Fatal("Retry() reused the original run ID")
	}
	if retry.Name != "checkout release (retry)" {
		t.Fatalf("retry name = %q", retry.Name)
	}
	waitForTerminalRun(t, service, retry.ID)
}

func newTestService(t *testing.T) *Service {
	t.Helper()
	state, err := store.NewFileStore(filepath.Join(t.TempDir(), "runs.json"))
	if err != nil {
		t.Fatalf("NewFileStore() error = %v", err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewService(state, log)
}

func waitForTerminalRun(t *testing.T, service *Service, id string) domain.Run {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		run, err := service.Get(id)
		if err != nil {
			t.Fatalf("Get() error = %v", err)
		}
		if run.Status == domain.RunCompleted || run.Status == domain.RunFailed {
			return run
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("run %s did not reach a terminal status", id)
	return domain.Run{}
}
