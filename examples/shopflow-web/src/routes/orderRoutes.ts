import { checkout } from "../orders/checkoutService.ts";
import { cancelOrder, getOrder, listOrders, markShipped } from "../orders/orderService.ts";

export async function handleOrderRoutes(req: Request, path: string): Promise<Response | null> {
  if (req.method === "GET" && path === "/api/orders") {
    return Response.json({ orders: listOrders() });
  }

  if (req.method === "POST" && path === "/api/checkout") {
    const body = (await req.json().catch(() => null)) as {
      cartId?: string;
      customerEmail?: string;
      cardLast4?: string;
    } | null;
    if (!body?.cartId || !body?.customerEmail || !body?.cardLast4) {
      return Response.json({ error: "cartId, customerEmail, and cardLast4 are required" }, { status: 400 });
    }
    try {
      const order = await checkout({
        cartId: body.cartId,
        customerEmail: body.customerEmail,
        cardLast4: body.cardLast4,
      });
      return Response.json(order, { status: 201 });
    } catch (err) {
      return Response.json({ error: (err as Error).message }, { status: 500 });
    }
  }

  const getMatch = path.match(/^\/api\/orders\/([^/]+)$/);
  if (req.method === "GET" && getMatch) {
    const order = getOrder(getMatch[1]);
    if (!order) {
      return Response.json({ error: "order not found" }, { status: 404 });
    }
    return Response.json(order);
  }

  const cancelMatch = path.match(/^\/api\/orders\/([^/]+)\/cancel$/);
  if (req.method === "POST" && cancelMatch) {
    try {
      const order = await cancelOrder(cancelMatch[1]);
      return Response.json(order);
    } catch (err) {
      return Response.json({ error: (err as Error).message }, { status: 400 });
    }
  }

  const shipMatch = path.match(/^\/api\/orders\/([^/]+)\/ship$/);
  if (req.method === "POST" && shipMatch) {
    try {
      const order = markShipped(shipMatch[1]);
      return Response.json(order);
    } catch (err) {
      return Response.json({ error: (err as Error).message }, { status: 400 });
    }
  }

  return null;
}
