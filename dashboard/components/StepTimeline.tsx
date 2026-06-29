import type { StepRun } from "@/lib/api";
import { StatusBadge } from "@/components/StatusBadge";

function duration(start?: string, end?: string): string {
  if (!start) return "—";
  const ms = new Date(end ?? Date.now()).getTime() - new Date(start).getTime();
  if (ms < 1000) return `${ms}ms`;
  return `${(ms / 1000).toFixed(1)}s`;
}

export function StepTimeline({ steps }: { steps: StepRun[] }) {
  if (!steps.length) return <p className="text-sm text-gray-400">No steps yet.</p>;
  return (
    <div className="divide-y divide-gray-100 rounded-lg border border-gray-200">
      {steps.map((s, i) => (
        <div key={i} className="flex items-start gap-4 px-4 py-3">
          <span className="mt-0.5 w-5 text-center text-sm font-mono text-gray-400">{i + 1}</span>
          <div className="flex-1 min-w-0">
            <div className="flex items-center gap-2 flex-wrap">
              <span className="font-medium text-sm text-gray-800">{s.name}</span>
              <StatusBadge status={s.status} />
              {s.attempt > 0 && (
                <span className="text-xs text-gray-400">attempt {s.attempt}</span>
              )}
              <span className="text-xs text-gray-400 ml-auto">{duration(s.startedAt, s.finishedAt)}</span>
            </div>
            {s.errorMessage && (
              <p className="mt-1 text-xs text-red-500 truncate">{s.errorMessage}</p>
            )}
            {s.output && (
              <pre className="mt-1 text-xs text-gray-500 truncate">{s.output.trim()}</pre>
            )}
          </div>
        </div>
      ))}
    </div>
  );
}
