package domain

import "time"

type RunStatus string

const (
	RunQueued    RunStatus = "queued"
	RunRunning   RunStatus = "running"
	RunCompleted RunStatus = "completed"
	RunFailed    RunStatus = "failed"
)

type StepStatus string

const (
	StepPending   StepStatus = "pending"
	StepRunning   StepStatus = "running"
	StepCompleted StepStatus = "completed"
	StepFailed    StepStatus = "failed"
)

type Step struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Status      StepStatus `json:"status"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	FinishedAt  *time.Time `json:"finishedAt,omitempty"`
}

type Severity string

const (
	SeverityInfo    Severity = "info"
	SeverityWarning Severity = "warning"
	SeverityError   Severity = "error"
)

type Finding struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Severity    Severity `json:"severity"`
	Resource    string   `json:"resource"`
	Message     string   `json:"message"`
	Remediation string   `json:"remediation,omitempty"`
}

type Summary struct {
	Decision      string `json:"decision"`
	Score         int    `json:"score"`
	Resources     int    `json:"resources"`
	Errors        int    `json:"errors"`
	Warnings      int    `json:"warnings"`
	Informational int    `json:"informational"`
}

type Run struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Environment string    `json:"environment"`
	Manifest    string    `json:"manifest,omitempty"`
	Status      RunStatus `json:"status"`
	Steps       []Step    `json:"steps"`
	Findings    []Finding `json:"findings"`
	Summary     *Summary  `json:"summary,omitempty"`
	Error       string    `json:"error,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func NewRun(id, name, environment, manifest string, now time.Time) Run {
	return Run{
		ID:          id,
		Name:        name,
		Environment: environment,
		Manifest:    manifest,
		Status:      RunQueued,
		CreatedAt:   now,
		UpdatedAt:   now,
		Findings:    []Finding{},
		Steps: []Step{
			{ID: "parse", Name: "Parse manifest", Description: "Read and normalize the Kubernetes resources.", Status: StepPending},
			{ID: "inventory", Name: "Build inventory", Description: "Identify workloads, services, and rollout settings.", Status: StepPending},
			{ID: "policy", Name: "Evaluate policies", Description: "Check reliability, security, and operability safeguards.", Status: StepPending},
			{ID: "decision", Name: "Calculate decision", Description: "Summarize findings into a release recommendation.", Status: StepPending},
		},
	}
}
