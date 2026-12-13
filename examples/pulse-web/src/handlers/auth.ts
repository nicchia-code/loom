import { getSession, loginUser } from "../auth/session.ts";

export async function handleLogin(req: Request): Promise<Response> {
  const body = (await req.json().catch(() => null)) as { username?: string; password?: string } | null;
  if (!body?.username || !body?.password) {
    return Response.json({ error: "username and password required" }, { status: 400 });
  }
  const session = loginUser(body.username, body.password);
  if (!session) {
    return Response.json({ error: "invalid credentials" }, { status: 401 });
  }
  return Response.json(session);
}

export function handleMe(req: Request): Response {
  const session = getSession(req);
  if (!session) {
    return Response.json({ error: "unauthorized" }, { status: 401 });
  }
  return Response.json({ username: session.username, role: session.role });
}
