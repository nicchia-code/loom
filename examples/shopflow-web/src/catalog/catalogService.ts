import { db } from "../db/memoryDb.ts";
import type { Product } from "../types.ts";
import { getCachedPrice, setCachedPrice } from "./priceCache.ts";

export function listProducts(category?: string): Product[] {
  const all = Array.from(db.products.values()).filter((p) => p.active);
  if (!category) {
    return all;
  }
  return all.filter((p) => p.category.toLowerCase() === category.toLowerCase());
}

export function getProduct(productId: string): Product | null {
  return db.products.get(productId) || null;
}

export function getEffectivePrice(productId: string): number {
  const cached = getCachedPrice(productId);
  if (cached !== undefined) {
    return cached;
  }
  const product = db.products.get(productId);
  if (!product) {
    throw new Error(`Product not found: ${productId}`);
  }
  setCachedPrice(productId, product.price);
  return product.price;
}

export function updateProductPrice(productId: string, newPrice: number): Product {
  const product = db.products.get(productId);
  if (!product) {
    throw new Error(`Product not found: ${productId}`);
  }
  if (newPrice <= 0) {
    throw new Error("Price must be positive");
  }
  product.price = newPrice;
  // Updates db.products without invalidating or updating priceCache.
  return product;
}
