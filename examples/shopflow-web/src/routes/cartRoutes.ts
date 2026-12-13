import { addItemToCart, applyCouponToCart, computeCartPreview } from "../cart/cartService.ts";

export async function handleCartRoutes(req: Request, path: string): Promise<Response | null> {
  const cartMatch = path.match(/^\/api\/carts\/([^/]+)$/);
  if (req.method === "GET" && cartMatch) {
    return Response.json(computeCartPreview(cartMatch[1]));
  }

  const itemsMatch = path.match(/^\/api\/carts\/([^/]+)\/items$/);
  if (req.method === "POST" && itemsMatch) {
    const body = (await req.json().catch(() => null)) as { productId?: string; quantity?: number } | null;
    if (!body?.productId || typeof body.quantity !== "number") {
      return Response.json({ error: "productId and quantity are required" }, { status: 400 });
    }
    try {
      addItemToCart(itemsMatch[1], body.productId, body.quantity);
      return Response.json(computeCartPreview(itemsMatch[1]));
    } catch (err) {
      return Response.json({ error: (err as Error).message }, { status: 400 });
    }
  }

  const couponMatch = path.match(/^\/api\/carts\/([^/]+)\/coupons$/);
  if (req.method === "POST" && couponMatch) {
    const body = (await req.json().catch(() => null)) as { code?: string } | null;
    if (!body?.code) {
      return Response.json({ error: "coupon code is required" }, { status: 400 });
    }
    try {
      applyCouponToCart(couponMatch[1], body.code);
      return Response.json(computeCartPreview(couponMatch[1]));
    } catch (err) {
      return Response.json({ error: (err as Error).message }, { status: 400 });
    }
  }

  return null;
}
