package workflow

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"deploycheck/backend/internal/checker"
	"deploycheck/backend/internal/domain"
	"deploycheck/backend/internal/store"
)

type Service struct {
	store *store.FileStore
	log   *slog.Logger
	now   func() time.Time
}

type SubmitInput struct {
	Name        string
	Environment string
	Manifest    string
}

func NewService(store *store.FileStore, log *slog.Logger) *Service {
	return &Service{store: store, log: log, now: time.Now}
}

func (s *Service) Submit(input SubmitInput) (domain.Run, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Environment = strings.ToLower(strings.TrimSpace(input.Environment))
	input.Manifest = strings.TrimSpace(input.Manifest)
	if input.Name == "" {
		return domain.Run{}, errors.New("name is required")
	}
	if len(input.Name) > 80 {
		return domain.Run{}, errors.New("name must be 80 characters or fewer")
	}
	if input.Environment != "staging" && input.Environment != "production" {
		return domain.Run{}, errors.New("environment must be staging or production")
	}
	if input.Manifest == "" {
		return domain.Run{}, errors.New("manifest is required")
	}
	id, err := newID()
	if err != nil {
		return domain.Run{}, fmt.Errorf("create run ID: %w", err)
	}
	run := domain.NewRun(id, input.Name, input.Environment, input.Manifest, s.now().UTC())
	if err := s.store.Create(run); err != nil {
		return domain.Run{}, err
	}
	go s.execute(run.ID)
	return run, nil
}

func (s *Service) Retry(id string) (domain.Run, error) {
	previous, err := s.store.Get(id)
	if err != nil {
		return domain.Run{}, err
	}
	return s.Submit(SubmitInput{
		Name: previous.Name + " (retry)", Environment: previous.Environment, Manifest: previous.Manifest,
	})
}

func (s *Service) Get(id string) (domain.Run, error) { return s.store.Get(id) }

func (s *Service) List(limit int) []domain.Run { return s.store.List(limit) }

func (s *Service) execute(id string) {
	run, err := s.store.Get(id)
	if err != nil {
		s.log.Error("load submitted run", "run_id", id, "error", err)
		return
	}
	run.Status = domain.RunRunning
	run.UpdatedAt = s.now().UTC()
	if err := s.store.Update(run); err != nil {
		s.log.Error("mark run started", "run_id", id, "error", err)
		return
	}

	var resources []checker.Resource
	var inventory checker.Inventory
	steps := []func() error{
		func() error {
			var parseErr error
			resources, parseErr = checker.Parse(run.Manifest)
			return parseErr
		},
		func() error {
			inventory = checker.BuildInventory(resources)
			return nil
		},
		func() error {
			run.Findings = checker.Evaluate(inventory, run.Environment)
			return nil
		},
		func() error {
			summary := checker.Summarize(len(inventory.Resources), run.Findings)
			run.Summary = &summary
			return nil
		},
	}

	for index, executeStep := range steps {
		now := s.now().UTC()
		run.Steps[index].Status = domain.StepRunning
		run.Steps[index].StartedAt = &now
		run.UpdatedAt = now
		if err := s.store.Update(run); err != nil {
			s.log.Error("persist running step", "run_id", id, "step", run.Steps[index].ID, "error", err)
			return
		}

		if err := executeStep(); err != nil {
			finished := s.now().UTC()
			run.Steps[index].Status = domain.StepFailed
			run.Steps[index].FinishedAt = &finished
			run.Status = domain.RunFailed
			run.Error = err.Error()
			run.UpdatedAt = finished
			if persistErr := s.store.Update(run); persistErr != nil {
				s.log.Error("persist failed run", "run_id", id, "error", persistErr)
			}
			return
		}

		finished := s.now().UTC()
		run.Steps[index].Status = domain.StepCompleted
		run.Steps[index].FinishedAt = &finished
		run.UpdatedAt = finished
		if err := s.store.Update(run); err != nil {
			s.log.Error("persist completed step", "run_id", id, "step", run.Steps[index].ID, "error", err)
			return
		}
	}

	run.Status = domain.RunCompleted
	run.UpdatedAt = s.now().UTC()
	if err := s.store.Update(run); err != nil {
		s.log.Error("persist completed run", "run_id", id, "error", err)
	}
}

func newID() (string, error) {
	bytes := make([]byte, 6)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
