package checker

import (
	"testing"

	"deploycheck/backend/internal/domain"
)

const healthyManifest = `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: payments
  namespace: production
spec:
  replicas: 3
  selector:
    matchLabels:
      app: payments
  template:
    metadata:
      labels:
        app: payments
    spec:
      securityContext:
        runAsNonRoot: true
      containers:
        - name: api
          image: registry.example.com/payments@sha256:98ea
          resources:
            requests: { cpu: 100m, memory: 128Mi }
            limits: { cpu: 500m, memory: 512Mi }
          readinessProbe:
            httpGet: { path: /ready, port: 8080 }
          livenessProbe:
            httpGet: { path: /health, port: 8080 }
          securityContext:
            allowPrivilegeEscalation: false
---
apiVersion: v1
kind: Service
metadata:
  name: payments
  namespace: production
spec:
  selector:
    app: payments
  ports:
    - port: 80
      targetPort: 8080
`

func TestHealthyManifestIsReady(t *testing.T) {
	resources, err := Parse(healthyManifest)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	findings := Evaluate(BuildInventory(resources), "production")
	summary := Summarize(len(resources), findings)
	if summary.Decision != "ready" {
		t.Fatalf("decision = %q, want ready; findings = %#v", summary.Decision, findings)
	}
	if summary.Score != 100 {
		t.Fatalf("score = %d, want 100", summary.Score)
	}
}

func TestMutableImageAndMissingReadinessBlockProduction(t *testing.T) {
	manifest := `
apiVersion: apps/v1
kind: Deployment
metadata: { name: checkout }
spec:
  replicas: 1
  template:
    spec:
      containers:
        - name: api
          image: checkout:latest
`
	resources, err := Parse(manifest)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	findings := Evaluate(BuildInventory(resources), "production")
	summary := Summarize(len(resources), findings)
	if summary.Decision != "blocked" {
		t.Fatalf("decision = %q, want blocked", summary.Decision)
	}
	assertFinding(t, findings, "image-pin", domain.SeverityError)
	assertFinding(t, findings, "readiness-probe", domain.SeverityError)
}

func TestServiceSelectorMustMatchAWorkload(t *testing.T) {
	manifest := `
apiVersion: apps/v1
kind: Deployment
metadata: { name: api }
spec:
  template:
    metadata:
      labels: { app: api }
    spec:
      containers:
        - name: api
          image: api:v1
          readinessProbe: { httpGet: { path: /ready, port: 80 } }
---
apiVersion: v1
kind: Service
metadata: { name: web }
spec:
  selector: { app: web }
`
	resources, err := Parse(manifest)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	findings := Evaluate(BuildInventory(resources), "staging")
	assertFinding(t, findings, "selector-match", domain.SeverityError)
}

func TestParseReportsDocumentNumber(t *testing.T) {
	_, err := Parse("kind: Deployment\n---\nmetadata: [broken")
	if err == nil || err.Error()[:10] != "document 2" {
		t.Fatalf("Parse() error = %v, want document 2 context", err)
	}
}

func assertFinding(t *testing.T, findings []domain.Finding, id string, severity domain.Severity) {
	t.Helper()
	for _, item := range findings {
		if item.ID == id && item.Severity == severity {
			return
		}
	}
	t.Fatalf("finding %q with severity %q not found in %#v", id, severity, findings)
}
