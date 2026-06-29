const BASE = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${BASE}${path}`, {
    headers: { "Content-Type": "application/json" },
    ...init,
  });
  if (!res.ok) {
    const body = await res.text();
    throw new Error(`${res.status} ${path}: ${body}`);
  }
  return res.json() as Promise<T>;
}

// ---- Types ----

export type WorkflowStatus = "pending" | "running" | "success" | "failed" | "canceled";
export type StepStatus = "pending" | "running" | "success" | "failed" | "retrying" | "timeout" | "skipped";

export interface StepDef {
  name: string;
  type: string;
  timeoutSeconds: number;
  maxAttempts: number;
  backoffSeconds: number;
}

export interface Workflow {
  id: string;
  name: string;
  description: string;
  steps: StepDef[];
  createdAt: string;
}

export interface RunSummary {
  id: string;
  workflowId: string;
  status: WorkflowStatus;
  startedAt?: string;
  finishedAt?: string;
  createdAt: string;
}

export interface StepRun {
  name: string;
  status: StepStatus;
  attempt: number;
  startedAt?: string;
  finishedAt?: string;
  errorMessage?: string;
  output?: string;
}

export interface Run extends RunSummary {
  errorMessage?: string;
  steps: StepRun[];
}

export interface Event {
  eventType: string;
  message: string;
  createdAt: string;
}

// ---- API calls ----

export const listWorkflows = () => request<Workflow[]>("/api/workflows");

export const getWorkflow = (id: string) => request<Workflow>(`/api/workflows/${id}`);

export const listRuns = (workflowId?: string) => {
  const qs = workflowId ? `?workflowId=${workflowId}` : "";
  return request<RunSummary[]>(`/api/runs${qs}`);
};

export const getRun = (id: string) => request<Run>(`/api/runs/${id}`);

export const getEvents = (runId: string) => request<Event[]>(`/api/runs/${runId}/events`);

export const startRun = (workflowId: string) =>
  request<{ id: string; status: string }>(`/api/workflows/${workflowId}/runs`, { method: "POST" });

export const retryRun = (runId: string) =>
  request<{ id: string; status: string }>(`/api/runs/${runId}/retry`, { method: "POST" });
