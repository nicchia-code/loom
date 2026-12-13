import { join } from "node:path";
import { CONFIG } from "./config.ts";
import { handleAdminRoutes } from "./routes/adminRoutes.ts";
import { handleCartRoutes } from "./routes/cartRoutes.ts";
import { handleCatalogRoutes } from "./routes/catalogRoutes.ts";
import { handleOrderRoutes } from "./routes/orderRoutes.ts";

const PUBLIC_DIR = join(import.meta.dir, "..", "public");

export async function handleRequest(req: Request): Promise<Response> {
  const url = new URL(req.url);
  const path = url.pathname;

  if (req.method === "GET" && path === "/api/health") {
    return Response.json({ ok: true, currency: CONFIG.currency });
  }

  const catalogRes = handleCatalogRoutes(req, path);
  if (catalogRes) return catalogRes;

  const cartRes = await handleCartRoutes(req, path);
  if (cartRes) return cartRes;

  const orderRes = await handleOrderRoutes(req, path);
  if (orderRes) return orderRes;

  const adminRes = await handleAdminRoutes(req, path);
  if (adminRes) return adminRes;

  if (req.method === "GET" && (path === "/" || path === "/index.html")) {
    return new Response(Bun.file(join(PUBLIC_DIR, "index.html")), {
      headers: { "content-type": "text/html; charset=utf-8" },
    });
  }
  if (req.method === "GET" && path === "/app.js") {
    return new Response(Bun.file(join(PUBLIC_DIR, "app.js")), {
      headers: { "content-type": "application/javascript; charset=utf-8" },
    });
  }

  return Response.json({ error: "not found" }, { status: 404 });
}

if (import.meta.main) {
  const server = Bun.serve({
    port: CONFIG.port,
    fetch: handleRequest,
  });
  console.log(`shopflow-web listening on http://localhost:${server.port}`);
}
