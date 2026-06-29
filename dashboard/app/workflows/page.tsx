"use client";

import { useEffect, useState, useCallback } from "react";
import { listWorkflows, startRun, type Workflow } from "@/lib/api";
import { useRouter } from "next/navigation";

export default function WorkflowsPage() {
  const [workflows, setWorkflows] = useState<Workflow[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [starting, setStarting] = useState<string | null>(null);
  const router = useRouter();

  const load = useCallback(async () => {
    try {
      setWorkflows(await listWorkflows());
    } catch (e) {
      setError(String(e));
    }
  }, []);

  useEffect(() => { load(); }, [load]);

  async function handleStart(wfId: string) {
    setStarting(wfId);
    try {
      const run = await startRun(wfId);
      router.push(`/runs/${run.id}`);
    } catch (e) {
      setError(String(e));
      setStarting(null);
    }
  }

  if (error) return <p className="text-red-500 text-sm">{error}</p>;

  return (
    <div>
      <h1 className="text-2xl font-semibold mb-6">Workflows</h1>
      {workflows.length === 0 ? (
        <p className="text-gray-400 text-sm">No workflows yet. Create one via the API.</p>
      ) : (
        <div className="divide-y divide-gray-100 rounded-xl border border-gray-200 bg-white">
          {workflows.map((wf) => (
            <div key={wf.id} className="flex items-center justify-between px-5 py-4 hover:bg-gray-50">
              <div>
                <p className="font-medium text-gray-900">{wf.name}</p>
                {wf.description && (
                  <p className="text-sm text-gray-400 mt-0.5">{wf.description}</p>
                )}
                <p className="text-xs text-gray-300 mt-1">{wf.steps.length} step(s)</p>
              </div>
              <button
                onClick={() => handleStart(wf.id)}
                disabled={starting === wf.id}
                className="rounded-lg bg-blue-600 px-4 py-1.5 text-sm font-medium text-white hover:bg-blue-700 disabled:opacity-50"
              >
                {starting === wf.id ? "Starting…" : "Start Run"}
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
