"use client";

import { useEffect, useState, useCallback } from "react";
import { listRuns, type RunSummary } from "@/lib/api";
import { StatusBadge } from "@/components/StatusBadge";
import Link from "next/link";

const TERMINAL = new Set(["success", "failed", "canceled"]);

function duration(start?: string, end?: string): string {
  if (!start) return "—";
  const ms = new Date(end ?? Date.now()).getTime() - new Date(start).getTime();
  return `${(ms / 1000).toFixed(1)}s`;
}

export default function RunsPage() {
  const [runs, setRuns] = useState<RunSummary[]>([]);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const data = await listRuns();
      setRuns(data ?? []);
    } catch (e) {
      setError(String(e));
    }
  }, []);

  useEffect(() => {
    load();
    const hasActive = runs.some((r) => !TERMINAL.has(r.status));
    if (!hasActive) return;
    const t = setInterval(load, 2000);
    return () => clearInterval(t);
  }, [load, runs]);

  if (error) return <p className="text-red-500 text-sm">{error}</p>;

  return (
    <div>
      <h1 className="text-2xl font-semibold mb-6">Runs</h1>
      {runs.length === 0 ? (
        <p className="text-gray-400 text-sm">No runs yet.</p>
      ) : (
        <div className="divide-y divide-gray-100 rounded-xl border border-gray-200 bg-white">
          {runs.map((run) => (
            <Link
              key={run.id}
              href={`/runs/${run.id}`}
              className="flex items-center justify-between px-5 py-4 hover:bg-gray-50"
            >
              <div>
                <p className="font-mono text-sm text-gray-700">{run.id.slice(0, 8)}…</p>
                <p className="text-xs text-gray-400 mt-0.5">workflow: {run.workflowId.slice(0, 8)}…</p>
              </div>
              <div className="flex items-center gap-4">
                <StatusBadge status={run.status} />
                <span className="text-xs text-gray-400 w-14 text-right">
                  {duration(run.startedAt, run.finishedAt)}
                </span>
              </div>
            </Link>
          ))}
        </div>
      )}
    </div>
  );
}
