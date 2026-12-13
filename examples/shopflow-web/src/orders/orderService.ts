import { db } from "../db/memoryDb.ts";
import { refundCharge } from "../payments/paymentGateway.ts";
import type { Order } from "../types.ts";

export function listOrders(): Order[] {
  return Array.from(db.orders.values());
}

export function getOrder(orderId: string): Order | null {
  return db.orders.get(orderId) || null;
}

export function markShipped(orderId: string): Order {
  const order = db.orders.get(orderId);
  if (!order) {
    throw new Error(`Order not found: ${orderId}`);
  }
  order.status = "shipped";
  return order;
}

export async function cancelOrder(orderId: string): Promise<Order> {
  const order = db.orders.get(orderId);
  if (!order) {
    throw new Error(`Order not found: ${orderId}`);
  }
  // Missing state guard: allows cancelling already cancelled or shipped orders (double refund)
  // and never restores inventory via inventoryService.releaseStock.
  await refundCharge(order.paymentRef, order.total);
  order.status = "cancelled";
  order.refundCount += 1;
  return order;
}
