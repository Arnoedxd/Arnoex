export interface AuditEventFilterable {
  event_type?: string;
  tool_name?: string;
  actor?: string;
  status?: string;
  intent_id?: number | string;
  task_id?: number | string;
}

export function shortHash(value?: string | null): string {
  if (!value) return "-";
  return value.length > 16 ? `${value.slice(0, 10)}…${value.slice(-6)}` : value;
}

export function matchesAuditEvent(event: AuditEventFilterable, filter: string): boolean {
  const needle = filter.trim().toLowerCase();
  if (!needle) return true;
  return [
    event.event_type,
    event.tool_name,
    event.actor,
    event.status,
    event.intent_id === undefined ? "" : String(event.intent_id),
    event.task_id === undefined ? "" : String(event.task_id),
  ]
    .some((value) => (value ?? "").toLowerCase().includes(needle));
}
