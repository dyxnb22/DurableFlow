import type { Event } from "@/lib/api";

const eventColors: Record<string, string> = {
  WORKFLOW_STARTED:            "text-blue-600",
  WORKFLOW_SUCCEEDED:          "text-green-600",
  WORKFLOW_FAILED:             "text-red-600",
  STEP_STARTED:                "text-gray-700",
  STEP_SUCCEEDED:              "text-green-600",
  STEP_FAILED:                 "text-red-500",
  STEP_RETRY_SCHEDULED:        "text-yellow-600",
  STEP_TIMEOUT:                "text-orange-500",
  STEP_RECOVERED_AS_TIMEOUT:   "text-orange-400",
};

function fmt(iso: string) {
  return new Date(iso).toLocaleTimeString([], { hour12: false, hour: "2-digit", minute: "2-digit", second: "2-digit", fractionalSecondDigits: 3 });
}

export function EventLog({ events }: { events: Event[] }) {
  if (!events.length) return <p className="text-sm text-gray-400">No events yet.</p>;
  return (
    <div className="rounded-lg border border-gray-200 overflow-auto max-h-96">
      <table className="w-full text-xs font-mono">
        <thead className="bg-gray-50 sticky top-0">
          <tr>
            <th className="px-3 py-2 text-left text-gray-500 font-medium w-28">Time</th>
            <th className="px-3 py-2 text-left text-gray-500 font-medium w-52">Event</th>
            <th className="px-3 py-2 text-left text-gray-500 font-medium">Message</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-gray-100">
          {events.map((ev, i) => (
            <tr key={i} className="hover:bg-gray-50">
              <td className="px-3 py-1.5 text-gray-400 whitespace-nowrap">{fmt(ev.createdAt)}</td>
              <td className={`px-3 py-1.5 whitespace-nowrap font-semibold ${eventColors[ev.eventType] ?? "text-gray-600"}`}>
                {ev.eventType}
              </td>
              <td className="px-3 py-1.5 text-gray-500 truncate max-w-xs">{ev.message}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
