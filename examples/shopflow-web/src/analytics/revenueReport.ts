import { db } from "../db/memoryDb.ts";

export interface RevenueSummary {
  orderCount: number;
  grossRevenue: number;
  averageOrderValue: number;
  cancelledCount: number;
}

export function getRevenueSummary(): RevenueSummary {
  const orders = Array.from(db.orders.values());
  let grossRevenue = 0;
  let cancelledCount = 0;

  for (const order of orders) {
    if (order.status === "cancelled") {
      cancelledCount++;
    }
    // Includes cancelled orders in revenue and recomputes from raw line items (ignoring discounts/tax/shipping).
    const rawItemsTotal = order.items.reduce((sum, i) => sum + i.unitPrice * i.quantity, 0);
    grossRevenue += rawItemsTotal;
  }

  grossRevenue = Math.round(grossRevenue * 100) / 100;
  const averageOrderValue = orders.length > 0 ? Math.round((grossRevenue / orders.length) * 100) / 100 : 0;

  return {
    orderCount: orders.length,
    grossRevenue,
    averageOrderValue,
    cancelledCount,
  };
}
