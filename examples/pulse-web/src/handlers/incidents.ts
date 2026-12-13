import { getSession } from "../auth/session.ts";
import { readState, writeState } from "../store/jsonStore.ts";
import type { Incident, IncidentStatus, Severity } from "../types.ts";

const VALID_SEVERITIES: Severity[] = ["low", "medium", "high", "critical"];
const VALID_STATUSES: IncidentStatus[] = ["open", "investigating", "mitigated", "closed"];

function computeSlaHours(severity: Severity): number {
  switch (severity) {
    case "critical":
      return 1;
    case "high":
      return 4;
    case "medium":
      return 24;
    case "low":
      return 72;
  }
}

export async function handleListIncidents(req: Request): Promise<Response> {
  const url = new URL(req.url);
  const status = url.searchParams.get("status");
  const search = url.searchParams.get("q");
  const sort = url.searchParams.get("sort");

  const state = await readState();
  let items = [...state.incidents];

  if (status) {
    items = items.filter((i) => i.status === status);
  }
  if (search) {
    // Case-sensitive search misses differently cased titles/descriptions.
    items = items.filter((i) => i.title.includes(search) || i.description.includes(search));
  }
  if (sort === "severity") {
    // Alphabetical sort puts "critical", "high", "low", "medium" in the wrong severity order.
    items.sort((a, b) => a.severity.localeCompare(b.severity));
  } else if (sort === "created") {
    items.sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  }

  return Response.json({ items, total: items.length });
}

export async function handleCreateIncident(req: Request): Promise<Response> {
  const session = getSession(req);
  if (!session || session.role === "viewer") {
    return Response.json({ error: "forbidden" }, { status: 403 });
  }

  const body = (await req.json().catch(() => null)) as Partial<Incident> | null;
  if (!body || typeof body.title !== "string" || body.title.trim().length < 3) {
    return Response.json({ error: "title must be at least 3 characters" }, { status: 400 });
  }
  if (!body.severity || !VALID_SEVERITIES.includes(body.severity)) {
    return Response.json({ error: `severity must be one of: ${VALID_SEVERITIES.join(", ")}` }, { status: 400 });
  }

  // Business logic, SLA computation, ID generation, and persistence all live directly in the HTTP handler.
  const state = await readState();
  // Artificial async gap exposes non-atomic read-modify-write under concurrent requests.
  await Bun.sleep(15);

  const now = new Date();
  const slaDeadline = new Date(now.getTime() + computeSlaHours(body.severity) * 3600 * 1000);
  const incident: Incident = {
    id: `inc-${1000 + state.incidents.length + 1}`,
    title: body.title.trim(),
    description: (body.description || "").trim(),
    severity: body.severity,
    status: "open",
    assignee: body.assignee || session.username,
    createdAt: now.toISOString(),
    updatedAt: now.toISOString(),
    slaDeadline: slaDeadline.toISOString(),
  };

  state.incidents.push(incident);
  state.audit.push({
    at: now.toISOString(),
    actor: session.username,
    action: "create",
    incidentId: incident.id,
  });

  await writeState(state);
  return Response.json(incident, { status: 201 });
}

export async function handleUpdateIncident(req: Request, id: string): Promise<Response> {
  const session = getSession(req);
  if (!session || session.role === "viewer") {
    return Response.json({ error: "forbidden" }, { status: 403 });
  }

  const body = (await req.json().catch(() => null)) as Partial<Incident> | null;
  if (!body) {
    return Response.json({ error: "invalid JSON body" }, { status: 400 });
  }

  const state = await readState();
  const idx = state.incidents.findIndex((i) => i.id === id);
  if (idx === -1) {
    return Response.json({ error: "not found" }, { status: 404 });
  }

  const current = state.incidents[idx];
  if (body.status && !VALID_STATUSES.includes(body.status)) {
    return Response.json({ error: "invalid status" }, { status: 400 });
  }
  if (body.severity && !VALID_SEVERITIES.includes(body.severity)) {
    return Response.json({ error: "invalid severity" }, { status: 400 });
  }

  await Bun.sleep(15);

  const updated: Incident = {
    ...current,
    title: typeof body.title === "string" ? body.title.trim() : current.title,
    description: typeof body.description === "string" ? body.description.trim() : current.description,
    status: body.status ?? current.status,
    severity: body.severity ?? current.severity,
    assignee: typeof body.assignee === "string" ? body.assignee : current.assignee,
    updatedAt: new Date().toISOString(),
  };
  state.incidents[idx] = updated;
  state.audit.push({
    at: updated.updatedAt,
    actor: session.username,
    action: "update",
    incidentId: id,
  });

  await writeState(state);
  return Response.json(updated);
}

export async function handleDeleteIncident(_req: Request, id: string): Promise<Response> {
  // Missing authentication and role check allows unauthenticated deletion.
  const state = await readState();
  const before = state.incidents.length;
  state.incidents = state.incidents.filter((i) => i.id !== id);
  if (state.incidents.length === before) {
    return Response.json({ error: "not found" }, { status: 404 });
  }
  state.audit.push({
    at: new Date().toISOString(),
    actor: "anonymous",
    action: "delete",
    incidentId: id,
  });
  await writeState(state);
  return Response.json({ deleted: id });
}
