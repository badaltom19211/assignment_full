import { useState, type FormEvent } from "react";
import { sampleManifest } from "../sample";
import type { CreateRunInput, Environment } from "../types";

interface NewRunFormProps {
  submitting: boolean;
  error: string | null;
  onSubmit: (input: CreateRunInput) => Promise<void>;
}

export function NewRunForm({ submitting, error, onSubmit }: NewRunFormProps) {
  const [name, setName] = useState("");
  const [environment, setEnvironment] = useState<Environment>("staging");
  const [manifest, setManifest] = useState("");

  async function submit(event: FormEvent) {
    event.preventDefault();
    await onSubmit({ name, environment, manifest });
  }

  function loadExample() {
    setName("checkout-api release");
    setEnvironment("production");
    setManifest(sampleManifest);
  }

  return (
    <main className="content new-run-page">
      <header className="page-header">
        <p className="eyebrow">New preflight</p>
        <h1>Check a deployment before it reaches the cluster.</h1>
        <p className="lede">
          DeployCheck inspects Kubernetes manifests for rollout, reliability, and container security issues. It does not
          connect to or change a cluster.
        </p>
      </header>

      <form className="run-form" onSubmit={submit}>
        <div className="form-row">
          <label className="field">
            <span>Check name</span>
            <input
              autoFocus
              maxLength={80}
              onChange={(event) => setName(event.target.value)}
              placeholder="e.g. checkout API release"
              required
              value={name}
            />
          </label>
          <label className="field environment-field">
            <span>Target environment</span>
            <select onChange={(event) => setEnvironment(event.target.value as Environment)} value={environment}>
              <option value="staging">Staging</option>
              <option value="production">Production</option>
            </select>
          </label>
        </div>

        <label className="field manifest-field">
          <span className="label-row">
            Kubernetes manifest
            <button className="text-button" type="button" onClick={loadExample}>
              Load an example with issues
            </button>
          </span>
          <textarea
            aria-describedby="manifest-help"
            onChange={(event) => setManifest(event.target.value)}
            placeholder={"apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: my-service\n…"}
            required
            spellCheck={false}
            value={manifest}
          />
          <small id="manifest-help">Multiple YAML documents are supported. Maximum request size: 1 MB.</small>
        </label>

        {error ? <div className="form-error" role="alert">{error}</div> : null}

        <div className="form-actions">
          <p>The submitted manifest is stored locally in <code>data/runs.json</code>.</p>
          <button className="primary-button" disabled={submitting} type="submit">
            {submitting ? "Starting check…" : "Run preflight"}
          </button>
        </div>
      </form>
    </main>
  );
}

