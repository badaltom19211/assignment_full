import type { RunListItem } from "../types";

interface RunListProps {
  runs: RunListItem[];
  selectedId: string | null;
  loading: boolean;
  onSelect: (id: string) => void;
}

export function RunList({ runs, selectedId, loading, onSelect }: RunListProps) {
  if (loading && runs.length === 0) {
    return <p className="sidebar-note">Loading recent checks…</p>;
  }
  if (runs.length === 0) {
    return <p className="sidebar-note">No checks yet. Start with a manifest you are preparing to deploy.</p>;
  }

  return (
    <div className="run-list">
      {runs.map((run) => (
        <button
          className={`run-list-item ${selectedId === run.id ? "selected" : ""}`}
          key={run.id}
          onClick={() => onSelect(run.id)}
          type="button"
        >
          <span className={`status-dot ${run.summary?.decision ?? run.status}`} aria-hidden="true" />
          <span className="run-list-copy">
            <strong>{run.name}</strong>
            <small>
              {run.environment} · {relativeTime(run.createdAt)}
            </small>
          </span>
          {run.summary ? <span className="run-score">{run.summary.score}</span> : <span className="run-live">{run.status}</span>}
        </button>
      ))}
    </div>
  );
}

function relativeTime(value: string) {
  const seconds = Math.max(0, Math.floor((Date.now() - new Date(value).getTime()) / 1000));
  if (seconds < 60) return "just now";
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m ago`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h ago`;
  return new Intl.DateTimeFormat(undefined, { month: "short", day: "numeric" }).format(new Date(value));
}

