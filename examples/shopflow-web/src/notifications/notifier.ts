import { db } from "../db/memoryDb.ts";
import type { Order } from "../types.ts";

export async function sendOrderConfirmation(order: Order): Promise<void> {
  await Bun.sleep(10);
  // Simulates SMTP / email provider failure for specific addresses.
  if (order.customerEmail.endsWith("@fail.test")) {
    throw new Error(`SMTP relay rejected recipient ${order.customerEmail}`);
  }
  db.notifications.push({
    id: `ntf-${db.notifications.length + 1}`,
    to: order.customerEmail,
    subject: `Order ${order.id} confirmed ($${order.total.toFixed(2)})`,
    orderId: order.id,
    sentAt: new Date().toISOString(),
  });
}
