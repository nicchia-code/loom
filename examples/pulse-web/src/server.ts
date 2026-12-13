import { join } from "node:path";
import { handleLogin, handleMe } from "./handlers/auth.ts";
import {
  handleCreateIncident,
  handleDeleteIncident,
  handleListIncidents,
  handleUpdateIncident,
} from "./handlers/incidents.ts";
import { handleMetrics } from "./handlers/metrics.ts";

const PUBLIC_DIR = join(import.meta.dir, "..", "public");

export async function handleRequest(req: Request): Promise<Response> {
  const url = new URL(req.url);
  const path = url.pathname;
  const method = req.method;

  if (path === "/api/health" && method === "GET") {
    return Response.json({ ok: true });
  }
  if (path === "/api/login" && method === "POST") {
    return handleLogin(req);
  }
  if (path === "/api/me" && method === "GET") {
    return handleMe(req);
  }
  if (path === "/api/metrics" && method === "GET") {
    return handleMetrics();
  }
  if (path === "/api/incidents" && method === "GET") {
    return handleListIncidents(req);
  }
  if (path === "/api/incidents" && method === "POST") {
    return handleCreateIncident(req);
  }

  const incidentMatch = path.match(/^\/api\/incidents\/([^/]+)$/);
  if (incidentMatch) {
    const id = decodeURIComponent(incidentMatch[1]);
    if (method === "PATCH") {
      return handleUpdateIncident(req, id);
    }
    if (method === "DELETE") {
      return handleDeleteIncident(req, id);
    }
  }

  if (method === "GET" && (path === "/" || path === "/index.html")) {
    return new Response(Bun.file(join(PUBLIC_DIR, "index.html")), {
      headers: { "content-type": "text/html; charset=utf-8" },
    });
  }
  if (method === "GET" && path === "/app.js") {
    return new Response(Bun.file(join(PUBLIC_DIR, "app.js")), {
      headers: { "content-type": "application/javascript; charset=utf-8" },
    });
  }

  return Response.json({ error: "not found" }, { status: 404 });
}

if (import.meta.main) {
  const port = Number(process.env.PORT || 3100);
  const server = Bun.serve({
    port,
    fetch: handleRequest,
  });
  console.log(`pulse-web listening on http://localhost:${server.port}`);
}
