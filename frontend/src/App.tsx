import { useCallback, useEffect, useState } from "react";
import { createRun, getRun, listRuns, retryRun } from "./api";
import { NewRunForm } from "./components/NewRunForm";
import { RunDetail } from "./components/RunDetail";
import { RunList } from "./components/RunList";
import type { CreateRunInput, Run, RunListItem } from "./types";

export default function App() {
  const [runs, setRuns] = useState<RunListItem[]>([]);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [selectedRun, setSelectedRun] = useState<Run | null>(null);
  const [listLoading, setListLoading] = useState(true);
  const [detailLoading, setDetailLoading] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [retrying, setRetrying] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [detailError, setDetailError] = useState<string | null>(null);

  const refreshRuns = useCallback(async (signal?: AbortSignal) => {
    try {
      const nextRuns = await listRuns(signal);
      setRuns(nextRuns);
    } catch (error) {
      if (!signal?.aborted) setDetailError(messageFrom(error));
    } finally {
      if (!signal?.aborted) setListLoading(false);
    }
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    void refreshRuns(controller.signal);
    return () => controller.abort();
  }, [refreshRuns]);

  useEffect(() => {
    if (!selectedId) {
      setSelectedRun(null);
      setDetailError(null);
      return;
    }

    let active = true;
    let timeout: number | undefined;
    const load = async () => {
      setDetailLoading((current) => current || selectedRun?.id !== selectedId);
      try {
        const run = await getRun(selectedId);
        if (!active) return;
        setSelectedRun(run);
        setDetailError(null);
        setDetailLoading(false);
        if (run.status === "queued" || run.status === "running") {
          timeout = window.setTimeout(load, 600);
        } else {
          void refreshRuns();
        }
      } catch (error) {
        if (!active) return;
        setDetailError(messageFrom(error));
        setDetailLoading(false);
      }
    };
    void load();
    return () => {
      active = false;
      if (timeout) window.clearTimeout(timeout);
    };
    // selectedRun is intentionally omitted: including every poll result would restart the effect.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedId, refreshRuns]);

  async function submit(input: CreateRunInput) {
    setSubmitting(true);
    setFormError(null);
    try {
      const run = await createRun(input);
      setSelectedRun(run);
      setSelectedId(run.id);
      await refreshRuns();
    } catch (error) {
      setFormError(messageFrom(error));
    } finally {
      setSubmitting(false);
    }
  }

  async function retry() {
    if (!selectedId) return;
    setRetrying(true);
    setDetailError(null);
    try {
      const run = await retryRun(selectedId);
      setSelectedRun(run);
      setSelectedId(run.id);
      await refreshRuns();
    } catch (error) {
      setDetailError(messageFrom(error));
    } finally {
      setRetrying(false);
    }
  }

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="brand">
          <span className="brand-mark" aria-hidden="true">D</span>
          <div>
            <strong>DeployCheck</strong>
            <small>Kubernetes preflight</small>
          </div>
        </div>
        <button className="new-check-button" type="button" onClick={() => setSelectedId(null)}>
          <span aria-hidden="true">+</span> New check
        </button>
        <div className="sidebar-heading">
          <span>Recent checks</span>
          <button aria-label="Refresh recent checks" onClick={() => void refreshRuns()} type="button">↻</button>
        </div>
        <RunList loading={listLoading} onSelect={setSelectedId} runs={runs} selectedId={selectedId} />
        <div className="sidebar-footer">
          <span className="local-indicator" aria-hidden="true" />
          Local workspace
        </div>
      </aside>

      {selectedId ? (
        <RunDetail
          error={detailError}
          loading={detailLoading}
          onRetry={retry}
          retrying={retrying}
          run={selectedRun?.id === selectedId ? selectedRun : null}
        />
      ) : (
        <NewRunForm error={formError} onSubmit={submit} submitting={submitting} />
      )}
    </div>
  );
}

function messageFrom(error: unknown) {
  return error instanceof Error ? error.message : "Something went wrong. Please try again.";
}

