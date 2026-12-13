import { db } from "../db/memoryDb.ts";
import type { Coupon } from "../types.ts";

export function getCoupon(code: string): Coupon | null {
  const coupon = db.coupons.get(code.trim().toUpperCase());
  if (!coupon || !coupon.active) {
    return null;
  }
  return coupon;
}

export function calculateDiscount(subtotal: number, couponCodes: string[]): number {
  let discount = 0;
  // Allows duplicate/stacked coupons without deduplication or clamping discount to subtotal.
  for (const raw of couponCodes) {
    const coupon = getCoupon(raw);
    if (!coupon) {
      continue;
    }
    if (subtotal < coupon.minSubtotal) {
      continue;
    }
    if (coupon.kind === "fixed") {
      discount += coupon.value;
    } else if (coupon.kind === "percent") {
      discount += subtotal * (coupon.value / 100);
    }
  }
  return Math.round(discount * 100) / 100;
}
