import type { Run, Severity } from "../types";

interface RunDetailProps {
  run: Run | null;
  loading: boolean;
  error: string | null;
  retrying: boolean;
  onRetry: () => Promise<void>;
}

export function RunDetail({ run, loading, error, retrying, onRetry }: RunDetailProps) {
  if (loading && !run) {
    return <main className="content centered-state">Loading check…</main>;
  }
  if (error && !run) {
    return <main className="content centered-state error-state">{error}</main>;
  }
  if (!run) return null;

  const outcome = run.summary?.decision ?? run.status;
  const findings = run.findings ?? [];
  const findingsBySeverity = groupFindings(findings);

  return (
    <main className="content detail-page">
      <header className="detail-header">
        <div>
          <div className="header-meta">
            <span className={`outcome-badge ${outcome}`}>{label(outcome)}</span>
            <span>{run.environment}</span>
            <span>{formatDate(run.createdAt)}</span>
          </div>
          <h1>{run.name}</h1>
          <p className="run-id">Run {run.id}</p>
        </div>
        {run.status === "failed" ? (
          <button className="secondary-button" disabled={retrying} onClick={onRetry} type="button">
            {retrying ? "Starting…" : "Retry check"}
          </button>
        ) : null}
      </header>

      {run.status === "failed" ? (
        <section className="failure-callout" role="alert">
          <strong>The workflow could not finish.</strong>
          <p>{run.error ?? "An unexpected error stopped this check."}</p>
        </section>
      ) : null}

      {run.summary ? (
        <section className="summary-grid" aria-label="Preflight summary">
          <div className={`score-card ${run.summary.decision}`}>
            <span>Readiness score</span>
            <strong>{run.summary.score}</strong>
            <small>out of 100</small>
          </div>
          <Metric label="Resources" value={run.summary.resources} />
          <Metric label="Blocking" value={run.summary.errors} tone={run.summary.errors > 0 ? "error" : undefined} />
          <Metric label="Needs review" value={run.summary.warnings} tone={run.summary.warnings > 0 ? "warning" : undefined} />
        </section>
      ) : run.status === "queued" || run.status === "running" ? (
        <section className="running-callout">
          <span className="spinner" aria-hidden="true" />
          <div>
            <strong>Preflight is running</strong>
            <p>This page updates automatically as each stage finishes.</p>
          </div>
        </section>
      ) : null}

      <section className="section-block">
        <div className="section-heading">
          <div>
            <p className="eyebrow">Workflow</p>
            <h2>Execution</h2>
          </div>
          <span className="section-meta">{run.steps.filter((step) => step.status === "completed").length} of {run.steps.length} complete</span>
        </div>
        <ol className="step-list">
          {run.steps.map((step) => (
            <li className={step.status} key={step.id}>
              <span className="step-marker" aria-hidden="true">{step.status === "completed" ? "✓" : ""}</span>
              <div>
                <strong>{step.name}</strong>
                <p>{step.description}</p>
              </div>
              <span className="step-status">{step.status}</span>
            </li>
          ))}
        </ol>
      </section>

      {run.status === "completed" ? (
        <section className="section-block findings-section">
          <div className="section-heading">
            <div>
              <p className="eyebrow">Policy report</p>
              <h2>Findings</h2>
            </div>
            <span className="section-meta">{findings.length} total</span>
          </div>
          {findings.length === 0 ? (
            <div className="empty-findings">
              <strong>No policy issues found.</strong>
              <p>The submitted resources passed the checks currently implemented by DeployCheck.</p>
            </div>
          ) : (
            <div className="finding-groups">
              {(["error", "warning", "info"] as Severity[]).map((severity) =>
                findingsBySeverity[severity].length > 0 ? (
                  <div className="finding-group" key={severity}>
                    <h3>{severityHeading(severity)} <span>{findingsBySeverity[severity].length}</span></h3>
                    {findingsBySeverity[severity].map((finding, index) => (
                      <article className={`finding ${severity}`} key={`${finding.id}-${finding.resource}-${index}`}>
                        <div className="finding-topline">
                          <strong>{finding.title}</strong>
                          <code>{finding.resource}</code>
                        </div>
                        <p>{finding.message}</p>
                        {finding.remediation ? <p className="remediation"><b>Suggested fix:</b> {finding.remediation}</p> : null}
                      </article>
                    ))}
                  </div>
                ) : null,
              )}
            </div>
          )}
        </section>
      ) : null}

      <details className="manifest-details">
        <summary>Submitted manifest</summary>
        <pre>{run.manifest}</pre>
      </details>
    </main>
  );
}

function Metric({ label: metricLabel, value, tone }: { label: string; value: number; tone?: Severity }) {
  return (
    <div className={`metric ${tone ?? ""}`}>
      <span>{metricLabel}</span>
      <strong>{value}</strong>
    </div>
  );
}

function groupFindings(findings: NonNullable<Run["findings"]>): Record<Severity, NonNullable<Run["findings"]>> {
  return findings.reduce<Record<Severity, NonNullable<Run["findings"]>>>(
    (groups, finding) => {
      groups[finding.severity].push(finding);
      return groups;
    },
    { error: [], warning: [], info: [] },
  );
}

function label(value: string) {
  const labels: Record<string, string> = {
    queued: "Queued",
    running: "Running",
    completed: "Completed",
    failed: "Failed",
    ready: "Ready",
    review: "Review",
    blocked: "Blocked",
  };
  return labels[value] ?? value;
}

function severityHeading(severity: Severity) {
  return severity === "error" ? "Blocking" : severity === "warning" ? "Needs review" : "Information";
}

function formatDate(value: string) {
  return new Intl.DateTimeFormat(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  }).format(new Date(value));
}
