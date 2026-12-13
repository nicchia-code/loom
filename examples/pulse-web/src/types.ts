export type Severity = "low" | "medium" | "high" | "critical";
export type IncidentStatus = "open" | "investigating" | "mitigated" | "closed";

export interface Incident {
  id: string;
  title: string;
  description: string;
  severity: Severity;
  status: IncidentStatus;
  assignee: string;
  createdAt: string;
  updatedAt: string;
  slaDeadline: string;
}

export interface AuditEntry {
  at: string;
  actor: string;
  action: string;
  incidentId: string;
}

export interface BoardState {
  incidents: Incident[];
  audit: AuditEntry[];
}

export interface Session {
  token: string;
  username: string;
  role: "viewer" | "responder" | "admin";
}
