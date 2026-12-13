import { getEffectivePrice, getProduct, listProducts } from "../catalog/catalogService.ts";
import { getStock } from "../inventory/inventoryService.ts";

export function handleCatalogRoutes(req: Request, path: string): Response | null {
  const url = new URL(req.url);
  if (req.method === "GET" && path === "/api/products") {
    const category = url.searchParams.get("category") || undefined;
    const products = listProducts(category).map((p) => ({
      ...p,
      effectivePrice: getEffectivePrice(p.id),
      stock: getStock(p.id).available,
    }));
    return Response.json({ products });
  }

  const match = path.match(/^\/api\/products\/([^/]+)$/);
  if (req.method === "GET" && match) {
    const p = getProduct(match[1]);
    if (!p) {
      return Response.json({ error: "product not found" }, { status: 404 });
    }
    return Response.json({
      ...p,
      effectivePrice: getEffectivePrice(p.id),
      stock: getStock(p.id).available,
    });
  }

  return null;
}
