import type { CreateRunInput, Run, RunListItem } from "./types";

class ApiError extends Error {
  constructor(
    message: string,
    public readonly status: number,
  ) {
    super(message);
  }
}

async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const response = await fetch(path, {
    ...options,
    headers: {
      "Content-Type": "application/json",
      ...options?.headers,
    },
  });

  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as { error?: string } | null;
    throw new ApiError(body?.error ?? `Request failed (${response.status})`, response.status);
  }
  return (await response.json()) as T;
}

export async function listRuns(signal?: AbortSignal): Promise<RunListItem[]> {
  const result = await request<{ runs: RunListItem[] }>("/api/runs?limit=30", { signal });
  return result.runs;
}

export function getRun(id: string, signal?: AbortSignal): Promise<Run> {
  return request<Run>(`/api/runs/${id}`, { signal });
}

export function createRun(input: CreateRunInput): Promise<Run> {
  return request<Run>("/api/runs", {
    method: "POST",
    body: JSON.stringify(input),
  });
}

export function retryRun(id: string): Promise<Run> {
  return request<Run>(`/api/runs/${id}/retry`, { method: "POST" });
}

