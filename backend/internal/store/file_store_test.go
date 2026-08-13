package store

import (
	"path/filepath"
	"testing"
	"time"

	"deploycheck/backend/internal/domain"
)

func TestFileStorePersistsRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "runs.json")
	first, err := NewFileStore(path)
	if err != nil {
		t.Fatalf("NewFileStore() error = %v", err)
	}
	run := domain.NewRun("run-1", "payments", "staging", "kind: Deployment", time.Now().UTC())
	if err := first.Create(run); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	second, err := NewFileStore(path)
	if err != nil {
		t.Fatalf("reload NewFileStore() error = %v", err)
	}
	loaded, err := second.Get(run.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if loaded.Name != run.Name || loaded.Manifest != run.Manifest {
		t.Fatalf("loaded run = %#v, want %#v", loaded, run)
	}
}

func TestMarkInterruptedFailsRunningStep(t *testing.T) {
	state, err := NewFileStore(filepath.Join(t.TempDir(), "runs.json"))
	if err != nil {
		t.Fatal(err)
	}
	run := domain.NewRun("run-2", "checkout", "production", "kind: Deployment", time.Now().UTC())
	run.Status = domain.RunRunning
	run.Steps[0].Status = domain.StepRunning
	if err := state.Create(run); err != nil {
		t.Fatal(err)
	}
	if err := state.MarkInterrupted(time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	loaded, err := state.Get(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Status != domain.RunFailed || loaded.Steps[0].Status != domain.StepFailed {
		t.Fatalf("run not recovered as failed: %#v", loaded)
	}
}
