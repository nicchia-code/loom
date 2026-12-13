import { getEffectivePrice, getProduct } from "../catalog/catalogService.ts";
import { CONFIG } from "../config.ts";
import { db } from "../db/memoryDb.ts";
import { sendOrderConfirmation } from "../notifications/notifier.ts";
import { chargeCard } from "../payments/paymentGateway.ts";
import { calculateDiscount } from "../pricing/couponService.ts";
import { calculateTax } from "../pricing/taxCalculator.ts";
import type { Order, OrderItem } from "../types.ts";

export interface CheckoutInput {
  cartId: string;
  customerEmail: string;
  cardLast4: string;
}

export async function checkout(input: CheckoutInput): Promise<Order> {
  const cart = db.carts.get(input.cartId);
  if (!cart || cart.items.length === 0) {
    throw new Error("Cart is empty");
  }
  if (!input.customerEmail || !input.customerEmail.includes("@")) {
    throw new Error("Valid customerEmail is required");
  }

  const orderItems: OrderItem[] = [];
  for (const item of cart.items) {
    const product = getProduct(item.productId);
    if (!product) {
      throw new Error(`Product not found: ${item.productId}`);
    }
    // Bypasses inventoryService.reserveStock and mutates db.inventory directly.
    const inv = db.inventory.get(item.productId);
    if (!inv || inv.available < item.quantity) {
      throw new Error(`Out of stock: ${product.name}`);
    }
    inv.available -= item.quantity;

    orderItems.push({
      productId: product.id,
      name: product.name,
      quantity: item.quantity,
      unitPrice: getEffectivePrice(product.id),
    });
  }

  // Duplicated total formula #2: diverges from cartService (different tax base, tax rate, shipping threshold).
  const subtotal = Math.round(orderItems.reduce((acc, i) => acc + i.unitPrice * i.quantity, 0) * 100) / 100;
  const discount = calculateDiscount(subtotal, cart.couponCodes);
  const tax = calculateTax(subtotal, discount);
  const shipping = subtotal >= CONFIG.freeShippingThreshold ? 0 : CONFIG.defaultShippingFee;
  const total = Math.round((subtotal - discount + tax + shipping) * 100) / 100;

  const payment = await chargeCard(total, input.cardLast4);
  if (!payment.approved) {
    // Stock was already decremented above and is never restored on payment failure.
    throw new Error(`Payment declined: ${payment.reason || "unknown"}`);
  }

  const order: Order = {
    id: `ord-${1000 + db.orders.size + 1}`,
    cartId: cart.id,
    customerEmail: input.customerEmail,
    items: orderItems,
    couponsApplied: [...cart.couponCodes],
    subtotal,
    discount,
    tax,
    shipping,
    total,
    status: "paid",
    paymentRef: payment.reference,
    refundCount: 0,
    createdAt: new Date().toISOString(),
  };

  db.orders.set(order.id, order);
  db.carts.delete(cart.id);

  // Tightly coupled synchronous notification: an email failure fails the entire checkout after payment succeeded.
  await sendOrderConfirmation(order);

  return order;
}
