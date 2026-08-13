export type RunStatus = "queued" | "running" | "completed" | "failed";
export type StepStatus = "pending" | "running" | "completed" | "failed";
export type Severity = "info" | "warning" | "error";
export type Environment = "staging" | "production";

export interface Step {
  id: string;
  name: string;
  description: string;
  status: StepStatus;
  startedAt?: string;
  finishedAt?: string;
}

export interface Finding {
  id: string;
  title: string;
  severity: Severity;
  resource: string;
  message: string;
  remediation?: string;
}

export interface Summary {
  decision: "ready" | "review" | "blocked";
  score: number;
  resources: number;
  errors: number;
  warnings: number;
  informational: number;
}

export interface RunListItem {
  id: string;
  name: string;
  environment: Environment;
  status: RunStatus;
  summary?: Summary;
  createdAt: string;
  updatedAt: string;
}

export interface Run extends RunListItem {
  manifest: string;
  steps: Step[];
  findings: Finding[] | null;
  error?: string;
}

export interface CreateRunInput {
  name: string;
  environment: Environment;
  manifest: string;
}
