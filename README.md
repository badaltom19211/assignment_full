# DeployCheck

DeployCheck is a local deployment preflight tool for Kubernetes manifests. It gives an operator a visible, stateful workflow instead of making them interpret a wall of linter output: submit a manifest, watch each stage run, and get a release decision with specific remediation.

The project was built as a platform-engineering take-home. The scope is intentionally narrow: it solves one real release-safety problem end to end rather than simulating a large internal developer platform.

## What it does

- Accepts multi-document Kubernetes YAML from a web UI.
- Runs an asynchronous parse, inventory, policy, and decision workflow.
- Persists every workflow transition so runs remain visible after a restart.
- Checks workload reliability, container security, rollout safety, and service selectors.
- Separates an execution failure (such as malformed YAML) from a completed but blocked preflight.
- Provides example healthy and unsafe manifests for a quick demo.

## Run locally

You need Go 1.23+ and Node.js 22+. The repository pins its pnpm version through Corepack.

```bash
corepack enable pnpm
make setup
make dev
```

If `pnpm` is not immediately available after enabling it, run `hash -r` or open a new terminal and retry. You can also invoke it directly with `corepack pnpm`.

Open [http://127.0.0.1:5173](http://127.0.0.1:5173). The frontend dev server proxies `/api` to the Go server on port 8080. Local run state is written to `data/runs.json` and is ignored by Git.

The form includes a **Load an example with issues** action. Submit it against production to see a blocked decision and the full policy report.

### Docker

The container build compiles the React client, builds a static Go binary, and serves both from one unprivileged container.

```bash
docker compose up --build
```

Then open [http://127.0.0.1:8080](http://127.0.0.1:8080). A named volume preserves run state.

## Test and build

```bash
make test
```

This runs the Go test suite and the frontend's TypeScript and production build. The backend tests cover safe and unsafe manifests, service selector matching, parse errors, persistence, and interrupted-run recovery.

To run the parts separately:

```bash
make backend-test
make frontend-build
```

## API example

Start the backend, then submit the included unsafe manifest:

```bash
jq -n --rawfile manifest examples/unsafe.yaml \
  '{name:"checkout release", environment:"production", manifest:$manifest}' |
  curl -sS http://127.0.0.1:8080/api/runs \
    -H 'Content-Type: application/json' \
    --data-binary @-
```

Use the returned ID with `GET /api/runs/{id}`. The full API surface and workflow state model are documented in [docs/architecture.md](docs/architecture.md).

## Repository layout

```text
backend/             Go API, workflow, policy evaluator, and file store
frontend/            React and TypeScript operator UI
examples/            Healthy and unsafe manifests for manual testing
data/                Local persisted run state (contents ignored)
docs/architecture.md System design, state model, and tradeoffs
docs/ai-interaction-log.md
scripts/dev.sh       Starts both development processes
```

## Design decisions

### A completed run can still be blocked

Policy violations are the product output, not workflow exceptions. Invalid YAML fails the workflow; a valid manifest with an unpinned image completes successfully and returns a blocked release decision. That distinction keeps operational status and policy status meaningful.

### The API owns workflow state

The browser does not infer progress. The server persists queued, running, completed, and failed states plus every individual step. The UI polls only while a run is active and can reconstruct the same view after a refresh.

### Safe local persistence without database setup

The file store serializes writes and atomically replaces the state file. It also marks interrupted work as failed at startup. This is enough for a single-process local tool and keeps the setup aligned with the timebox. A shared database would be the first change before running multiple instances.

### Deterministic checks before cluster access

DeployCheck performs static preflight checks and never changes a cluster. That makes it safe to run on a laptop and useful before a pull request is merged. Live context would improve decisions, but it should be added with explicit credentials, audit logging, and read-only access first.

## What I would build next

1. **Policy configuration:** load organization-specific rules and severity overrides from a versioned file, with rule IDs stable enough for exceptions.
2. **Rendered inputs:** support Kustomize and Helm so the evaluator sees the exact resources that will be applied.
3. **Cluster context:** use a read-only Kubernetes client to compare requested resources with live quotas, PodDisruptionBudgets, and existing selectors.
4. **Shared persistence:** move runs to PostgreSQL, lease workflow execution, and expose server-sent events for longer checks.
5. **Identity and audit:** add SSO, project-level authorization, redaction, retention controls, and a signed record of approvals and overrides.
6. **CI integration:** publish the same report as a pull-request check while keeping the web UI for investigation and reruns.

## Current boundaries

- Supported workload kinds are Deployment, StatefulSet, and DaemonSet; Service relationship checks are included.
- Helm templating, Kustomize rendering, custom resources, schema validation, and live admission policy are not implemented.
- The local API has no authentication and should not be exposed directly to an untrusted network.
- The readiness score is a prioritization aid. The gate decision is based on finding severity, so a blocking issue can never be averaged away.

The AI-assisted development record is in [docs/ai-interaction-log.md](docs/ai-interaction-log.md).
