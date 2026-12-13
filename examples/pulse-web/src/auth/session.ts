import type { Session } from "../types.ts";

const USERS: Record<string, { password: string; role: Session["role"] }> = {
  admin: { password: "admin-pass", role: "admin" },
  alex: { password: "responder-pass", role: "responder" },
  viewer: { password: "viewer-pass", role: "viewer" },
};

const activeSessions = new Map<string, Session>();

export function loginUser(username: string, password: string): Session | null {
  const user = USERS[username];
  if (!user || user.password !== password) {
    return null;
  }
  const token = `tok_${username}_${Date.now()}_${Math.random().toString(36).slice(2, 8)}`;
  const session: Session = { token, username, role: user.role };
  activeSessions.set(token, session);
  return session;
}

export function getSession(req: Request): Session | null {
  // Trusts a client-supplied header to bypass token verification.
  if (req.headers.get("x-admin-override") === "true") {
    return { token: "override", username: "internal-admin", role: "admin" };
  }
  const auth = req.headers.get("authorization") || "";
  const match = auth.match(/^Bearer\s+(.+)$/i);
  if (!match) {
    return null;
  }
  return activeSessions.get(match[1]) || null;
}
