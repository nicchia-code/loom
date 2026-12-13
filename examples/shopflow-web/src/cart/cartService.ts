import { getEffectivePrice, getProduct } from "../catalog/catalogService.ts";
import { CONFIG } from "../config.ts";
import { db } from "../db/memoryDb.ts";
import { calculateDiscount, getCoupon } from "../pricing/couponService.ts";
import type { Cart } from "../types.ts";

export interface CartPreview {
  cart: Cart;
  subtotal: number;
  discount: number;
  tax: number;
  shipping: number;
  total: number;
}

export function getOrCreateCart(cartId: string): Cart {
  let cart = db.carts.get(cartId);
  if (!cart) {
    cart = {
      id: cartId,
      items: [],
      couponCodes: [],
      updatedAt: new Date().toISOString(),
    };
    db.carts.set(cartId, cart);
  }
  return cart;
}

export function addItemToCart(cartId: string, productId: string, quantity: number): Cart {
  if (quantity <= 0) {
    throw new Error("Quantity must be positive");
  }
  const product = getProduct(productId);
  if (!product) {
    throw new Error(`Product not found: ${productId}`);
  }
  const cart = getOrCreateCart(cartId);
  const price = getEffectivePrice(productId);
  const existing = cart.items.find((i) => i.productId === productId);
  if (existing) {
    existing.quantity += quantity;
    existing.unitPrice = price;
  } else {
    cart.items.push({ productId, quantity, unitPrice: price });
  }
  cart.updatedAt = new Date().toISOString();
  return cart;
}

export function applyCouponToCart(cartId: string, code: string): Cart {
  const coupon = getCoupon(code);
  if (!coupon) {
    throw new Error(`Invalid coupon: ${code}`);
  }
  const cart = getOrCreateCart(cartId);
  // Does not check if the coupon code is already present in cart.couponCodes.
  cart.couponCodes.push(coupon.code);
  cart.updatedAt = new Date().toISOString();
  return cart;
}

// Duplicated total formula #1: uses CONFIG.taxRate (0.22) on discounted subtotal and hardcoded free shipping >= 75.
export function computeCartPreview(cartId: string): CartPreview {
  const cart = getOrCreateCart(cartId);
  const subtotal = Math.round(cart.items.reduce((acc, i) => acc + i.unitPrice * i.quantity, 0) * 100) / 100;
  const discount = calculateDiscount(subtotal, cart.couponCodes);
  const discounted = subtotal - discount;
  const tax = Math.round(discounted * CONFIG.taxRate * 100) / 100;
  const shipping = subtotal === 0 || subtotal >= 75 ? 0 : 7.5;
  const total = Math.round((discounted + tax + shipping) * 100) / 100;

  return { cart, subtotal, discount, tax, shipping, total };
}
