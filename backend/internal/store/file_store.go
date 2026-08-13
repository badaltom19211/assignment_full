package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"deploycheck/backend/internal/domain"
)

var ErrNotFound = errors.New("run not found")

type FileStore struct {
	mu   sync.RWMutex
	path string
	runs map[string]domain.Run
}

type persistedState struct {
	Runs []domain.Run `json:"runs"`
}

func NewFileStore(path string) (*FileStore, error) {
	s := &FileStore{path: path, runs: make(map[string]domain.Run)}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *FileStore) Create(run domain.Run) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.runs[run.ID]; exists {
		return fmt.Errorf("run %s already exists", run.ID)
	}
	s.runs[run.ID] = clone(run)
	return s.persistLocked()
}

func (s *FileStore) Update(run domain.Run) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.runs[run.ID]; !exists {
		return ErrNotFound
	}
	s.runs[run.ID] = clone(run)
	return s.persistLocked()
}

func (s *FileStore) Get(id string) (domain.Run, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	run, ok := s.runs[id]
	if !ok {
		return domain.Run{}, ErrNotFound
	}
	return clone(run), nil
}

func (s *FileStore) List(limit int) []domain.Run {
	s.mu.RLock()
	defer s.mu.RUnlock()
	runs := make([]domain.Run, 0, len(s.runs))
	for _, run := range s.runs {
		runs = append(runs, clone(run))
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].CreatedAt.After(runs[j].CreatedAt) })
	if limit > 0 && len(runs) > limit {
		runs = runs[:limit]
	}
	return runs
}

func (s *FileStore) MarkInterrupted(now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for id, run := range s.runs {
		if run.Status != domain.RunQueued && run.Status != domain.RunRunning {
			continue
		}
		run.Status = domain.RunFailed
		run.Error = "The server restarted before this check finished. Start a new check to try again."
		run.UpdatedAt = now
		for i := range run.Steps {
			if run.Steps[i].Status == domain.StepRunning {
				run.Steps[i].Status = domain.StepFailed
				run.Steps[i].FinishedAt = &now
			}
		}
		s.runs[id] = run
		changed = true
	}
	if changed {
		return s.persistLocked()
	}
	return nil
}

func (s *FileStore) load() error {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read state: %w", err)
	}
	if len(data) == 0 {
		return nil
	}
	var state persistedState
	if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("decode state: %w", err)
	}
	for _, run := range state.Runs {
		s.runs[run.ID] = run
	}
	return nil
}

func (s *FileStore) persistLocked() error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	state := persistedState{Runs: make([]domain.Run, 0, len(s.runs))}
	for _, run := range s.runs {
		state.Runs = append(state.Runs, run)
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".runs-*.json")
	if err != nil {
		return fmt.Errorf("create temporary state file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write state: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close state: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replace state: %w", err)
	}
	return nil
}

func clone(run domain.Run) domain.Run {
	copyRun := run
	copyRun.Steps = append([]domain.Step{}, run.Steps...)
	copyRun.Findings = append([]domain.Finding{}, run.Findings...)
	if run.Summary != nil {
		summary := *run.Summary
		copyRun.Summary = &summary
	}
	return copyRun
}
