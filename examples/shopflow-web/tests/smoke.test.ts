import { beforeEach, describe, expect, test } from "bun:test";
import { clearPriceCache } from "../src/catalog/priceCache.ts";
import { resetDb } from "../src/db/memoryDb.ts";
import { handleRequest } from "../src/server.ts";

describe("shopflow-web smoke", () => {
  beforeEach(() => {
    resetDb();
    clearPriceCache();
  });

  test("GET /api/products lists seeded catalog", async () => {
    const res = await handleRequest(new Request("http://localhost/api/products"));
    expect(res.status).toBe(200);
    const body = (await res.json()) as { products: unknown[] };
    expect(body.products.length).toBe(4);
  });

  test("POST /api/carts/:id/items adds product to cart", async () => {
    const res = await handleRequest(
      new Request("http://localhost/api/carts/c1/items", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ productId: "p-1", quantity: 1 }),
      })
    );
    expect(res.status).toBe(200);
    const body = (await res.json()) as { subtotal: number };
    expect(body.subtotal).toBe(89);
  });
});
