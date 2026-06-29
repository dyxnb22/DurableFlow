import type { WorkflowStatus, StepStatus } from "@/lib/api";

type Status = WorkflowStatus | StepStatus | string;

const colors: Record<string, string> = {
  pending:  "bg-gray-100 text-gray-600",
  running:  "bg-blue-100 text-blue-700",
  success:  "bg-green-100 text-green-700",
  failed:   "bg-red-100 text-red-700",
  retrying: "bg-yellow-100 text-yellow-700",
  timeout:  "bg-orange-100 text-orange-700",
  skipped:  "bg-gray-100 text-gray-400",
  canceled: "bg-gray-100 text-gray-500",
};

export function StatusBadge({ status }: { status: Status }) {
  const cls = colors[status] ?? "bg-gray-100 text-gray-500";
  return (
    <span className={`inline-block rounded-full px-2.5 py-0.5 text-xs font-medium ${cls}`}>
      {status}
    </span>
  );
}
