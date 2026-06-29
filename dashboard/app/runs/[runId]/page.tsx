"use client";

import { useEffect, useState, useCallback, use } from "react";
import { getRun, getEvents, retryRun, type Run, type Event } from "@/lib/api";
import { StatusBadge } from "@/components/StatusBadge";
import { StepTimeline } from "@/components/StepTimeline";
import { EventLog } from "@/components/EventLog";
import { useRouter } from "next/navigation";

const TERMINAL = new Set(["success", "failed", "canceled"]);

export default function RunDetailPage({ params }: { params: Promise<{ runId: string }> }) {
  const { runId } = use(params);
  const [run, setRun] = useState<Run | null>(null);
  const [events, setEvents] = useState<Event[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [retrying, setRetrying] = useState(false);
  const router = useRouter();

  const load = useCallback(async () => {
    try {
      const [r, evs] = await Promise.all([getRun(runId), getEvents(runId)]);
      setRun(r);
      setEvents(evs ?? []);
    } catch (e) {
      setError(String(e));
    }
  }, [runId]);

  useEffect(() => {
    load();
  }, [load]);

  useEffect(() => {
    if (!run || TERMINAL.has(run.status)) return;
    const t = setInterval(load, 2000);
    return () => clearInterval(t);
  }, [run, load]);

  async function handleRetry() {
    if (!run) return;
    setRetrying(true);
    try {
      const newRun = await retryRun(run.id);
      router.push(`/runs/${newRun.id}`);
    } catch (e) {
      setError(String(e));
      setRetrying(false);
    }
  }

  if (error) return <p className="text-red-500 text-sm">{error}</p>;
  if (!run) return <p className="text-gray-400 text-sm">Loading…</p>;

  const durationMs = run.startedAt
    ? new Date(run.finishedAt ?? Date.now()).getTime() - new Date(run.startedAt).getTime()
    : null;

  return (
    <div className="space-y-8">
      {/* Header */}
      <div className="flex items-start justify-between">
        <div>
          <div className="flex items-center gap-3 mb-1">
            <h1 className="text-xl font-semibold font-mono">{run.id.slice(0, 16)}…</h1>
            <StatusBadge status={run.status} />
          </div>
          <p className="text-sm text-gray-400">workflow: {run.workflowId}</p>
          {durationMs !== null && (
            <p className="text-sm text-gray-400 mt-0.5">duration: {(durationMs / 1000).toFixed(2)}s</p>
          )}
          {run.errorMessage && (
            <p className="mt-2 text-sm text-red-500">{run.errorMessage}</p>
          )}
        </div>
        {run.status === "failed" && (
          <button
            onClick={handleRetry}
            disabled={retrying}
            className="rounded-lg bg-red-600 px-4 py-2 text-sm font-medium text-white hover:bg-red-700 disabled:opacity-50"
          >
            {retrying ? "Retrying…" : "Retry"}
          </button>
        )}
      </div>

      {/* Steps */}
      <section>
        <h2 className="text-base font-semibold mb-3 text-gray-700">Steps</h2>
        <StepTimeline steps={run.steps ?? []} />
      </section>

      {/* Events */}
      <section>
        <h2 className="text-base font-semibold mb-3 text-gray-700">
          Execution Events <span className="text-gray-400 font-normal text-sm">({events.length})</span>
        </h2>
        <EventLog events={events} />
      </section>
    </div>
  );
}
