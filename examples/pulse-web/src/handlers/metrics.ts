import { readState } from "../store/jsonStore.ts";

// Duplicates domain definitions (open/breached SLA) directly from raw store state.
export async function handleMetrics(): Promise<Response> {
  const state = await readState();
  const now = Date.now();

  let openCount = 0;
  let breachedSla = 0;
  const bySeverity: Record<string, number> = { critical: 0, high: 0, medium: 0, low: 0 };

  for (const inc of state.incidents) {
    // Treats "mitigated" as still open here, whereas UI considers mitigated resolved.
    if (inc.status !== "closed") {
      openCount++;
      if (new Date(inc.slaDeadline).getTime() < now) {
        breachedSla++;
      }
    }
    bySeverity[inc.severity] = (bySeverity[inc.severity] || 0) + 1;
  }

  return Response.json({
    total: state.incidents.length,
    openCount,
    breachedSla,
    bySeverity,
    auditEvents: state.audit.length,
  });
}
