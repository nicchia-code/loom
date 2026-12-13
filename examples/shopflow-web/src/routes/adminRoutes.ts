import { getRevenueSummary } from "../analytics/revenueReport.ts";
import { updateProductPrice } from "../catalog/catalogService.ts";
import { db } from "../db/memoryDb.ts";
import { adjustStock } from "../inventory/inventoryService.ts";

export async function handleAdminRoutes(req: Request, path: string): Promise<Response | null> {
  if (req.method === "GET" && path === "/api/admin/revenue") {
    return Response.json(getRevenueSummary());
  }

  if (req.method === "GET" && path === "/api/admin/notifications") {
    return Response.json({ notifications: db.notifications });
  }

  const priceMatch = path.match(/^\/api\/admin\/products\/([^/]+)\/price$/);
  if (req.method === "PATCH" && priceMatch) {
    const body = (await req.json().catch(() => null)) as { price?: number } | null;
    if (typeof body?.price !== "number") {
      return Response.json({ error: "numeric price is required" }, { status: 400 });
    }
    try {
      const updated = updateProductPrice(priceMatch[1], body.price);
      return Response.json(updated);
    } catch (err) {
      return Response.json({ error: (err as Error).message }, { status: 400 });
    }
  }

  const stockMatch = path.match(/^\/api\/admin\/inventory\/([^/]+)$/);
  if (req.method === "PATCH" && stockMatch) {
    const body = (await req.json().catch(() => null)) as { available?: number } | null;
    if (typeof body?.available !== "number") {
      return Response.json({ error: "numeric available is required" }, { status: 400 });
    }
    try {
      const rec = adjustStock(stockMatch[1], body.available);
      return Response.json(rec);
    } catch (err) {
      return Response.json({ error: (err as Error).message }, { status: 400 });
    }
  }

  return null;
}
