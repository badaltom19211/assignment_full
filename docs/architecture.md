# Architecture

DeployCheck is deliberately a single deployable application with a separate browser client and API boundary. The repository keeps those parts independent in development, then packages the compiled frontend with the Go server for a small production footprint.

```mermaid
flowchart LR
    O[Operator] -->|submit manifest| UI[React UI]
    UI -->|JSON over HTTP| API[Go API]
    API --> WF[Workflow service]
    WF --> PARSE[YAML parser]
    WF --> POLICY[Policy evaluator]
    WF --> STORE[File store]
    STORE --> FILE[(runs.json)]
    UI -->|poll run state| API
```

## Components

### React client

The client starts checks, polls only while a check is active, and renders the stored workflow steps even after completion. It treats the API as the source of truth. No workflow rules are duplicated in the browser.

### HTTP API

The API uses Go's standard `net/http` router. Request bodies are capped at 1 MB, unknown JSON fields are rejected, and list responses omit the manifest body. The service exposes a small resource-oriented surface:

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/health` | Liveness check |
| `POST` | `/api/runs` | Start a preflight check |
| `GET` | `/api/runs` | List recent checks |
| `GET` | `/api/runs/{id}` | Read a check, its progress, and result |
| `POST` | `/api/runs/{id}/retry` | Start a new check from the same input |

### Workflow service

Submission writes a queued run before starting asynchronous work. The workflow then persists every transition:

```mermaid
stateDiagram-v2
    [*] --> Queued
    Queued --> Running
    Running --> Completed
    Running --> Failed
    Queued --> Failed: process restart
    Running --> Failed: parse error or process restart
```

Each run contains four explicit steps: parse, inventory, policy evaluation, and decision. A malformed manifest fails the parse step. A valid but unsafe manifest completes normally with a blocked decision; policy violations are expected results, not execution failures.

### File store

The store serializes access with a mutex and replaces `runs.json` atomically through a temporary file. It is intentionally simple for local use while still preserving state between process restarts. Any run left queued or running when the server starts is marked failed with a retryable explanation; silently resuming a partially executed check would make the state misleading.

## Policy model

The evaluator currently understands `Deployment`, `StatefulSet`, `DaemonSet`, and `Service` resources. Checks cover:

- immutable image references;
- resource requests and limits;
- readiness and liveness probes;
- non-root execution, privileged mode, and privilege escalation;
- replica count and rollout strategy for production;
- explicit production namespaces;
- service-to-workload selector matching; and
- review of production `LoadBalancer` exposure.

Blocking findings subtract 20 points, warnings subtract 6, and informational findings do not reduce the score. The decision is `blocked` when any blocking finding exists, `review` when only warnings remain, and `ready` when no issues are found. The score helps compare runs; the decision remains rule-based so a serious issue cannot be averaged away.

## Failure and concurrency behavior

- Parse failures stop the workflow and preserve the failed step and error message.
- Policy failures do not crash the workflow; they produce a completed report.
- Multiple checks can execute concurrently. Store writes remain serialized and atomic.
- The API process has bounded read, write, header, and idle timeouts.
- Graceful shutdown allows in-flight HTTP requests to finish; unfinished workflows are reconciled on the next startup.

## Tradeoffs

The tool does not query a live cluster, render Helm charts, or evaluate admission policies. That keeps local setup safe and deterministic. It also uses polling instead of WebSockets or server-sent events because workflows are short and the simpler failure model is easier to operate within the timebox.

The file store is appropriate for a single local process, but not for horizontally scaled instances. Authentication is also out of scope for a loopback development tool. Both are called out as next steps instead of being hidden behind placeholder abstractions.

