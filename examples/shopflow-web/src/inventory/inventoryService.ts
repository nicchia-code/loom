import { db } from "../db/memoryDb.ts";
import type { InventoryRecord } from "../types.ts";

export function getStock(productId: string): InventoryRecord {
  const rec = db.inventory.get(productId);
  if (!rec) {
    throw new Error(`No inventory record for ${productId}`);
  }
  return { ...rec };
}

export function reserveStock(productId: string, quantity: number): void {
  const rec = db.inventory.get(productId);
  if (!rec) {
    throw new Error(`No inventory record for ${productId}`);
  }
  if (quantity <= 0) {
    throw new Error("Quantity must be positive");
  }
  if (rec.available < quantity) {
    throw new Error(`Insufficient stock for ${productId}: requested ${quantity}, available ${rec.available}`);
  }
  rec.available -= quantity;
  rec.reserved += quantity;
}

export function commitReservedStock(productId: string, quantity: number): void {
  const rec = db.inventory.get(productId);
  if (!rec) {
    throw new Error(`No inventory record for ${productId}`);
  }
  rec.reserved = Math.max(0, rec.reserved - quantity);
}

export function releaseStock(productId: string, quantity: number): void {
  const rec = db.inventory.get(productId);
  if (!rec) {
    throw new Error(`No inventory record for ${productId}`);
  }
  rec.available += quantity;
  rec.reserved = Math.max(0, rec.reserved - quantity);
}

export function adjustStock(productId: string, available: number): InventoryRecord {
  const rec = db.inventory.get(productId);
  if (!rec) {
    throw new Error(`No inventory record for ${productId}`);
  }
  if (available < 0) {
    throw new Error("Available stock cannot be negative");
  }
  rec.available = available;
  return { ...rec };
}
