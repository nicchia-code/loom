import type { Cart, Coupon, InventoryRecord, NotificationRecord, Order, Product } from "../types.ts";

export interface MemoryDatabase {
  products: Map<string, Product>;
  inventory: Map<string, InventoryRecord>;
  carts: Map<string, Cart>;
  coupons: Map<string, Coupon>;
  orders: Map<string, Order>;
  notifications: NotificationRecord[];
}

function seedProducts(): Map<string, Product> {
  const list: Product[] = [
    { id: "p-1", sku: "KB-MECH-01", name: "Mechanical Keyboard", category: "peripherals", price: 89.0, active: true },
    { id: "p-2", sku: "MS-ERGO-02", name: "Ergonomic Mouse", category: "peripherals", price: 45.0, active: true },
    { id: "p-3", sku: "HUB-USBC-03", name: "USB-C Dock 8-in-1", category: "accessories", price: 35.0, active: true },
    { id: "p-4", sku: "MON-27-04", name: "27-inch 4K Monitor", category: "displays", price: 320.0, active: true },
  ];
  return new Map(list.map((p) => [p.id, p]));
}

function seedInventory(): Map<string, InventoryRecord> {
  const list: InventoryRecord[] = [
    { productId: "p-1", available: 10, reserved: 0 },
    { productId: "p-2", available: 15, reserved: 0 },
    { productId: "p-3", available: 5, reserved: 0 },
    { productId: "p-4", available: 3, reserved: 0 },
  ];
  return new Map(list.map((r) => [r.productId, r]));
}

function seedCoupons(): Map<string, Coupon> {
  const list: Coupon[] = [
    { code: "SAVE20", kind: "fixed", value: 20, minSubtotal: 30, active: true },
    { code: "WELCOME15", kind: "percent", value: 15, minSubtotal: 0, active: true },
    { code: "VIP50", kind: "fixed", value: 50, minSubtotal: 40, active: true },
  ];
  return new Map(list.map((c) => [c.code, c]));
}

export const db: MemoryDatabase = {
  products: seedProducts(),
  inventory: seedInventory(),
  carts: new Map(),
  coupons: seedCoupons(),
  orders: new Map(),
  notifications: [],
};

export function resetDb(): void {
  db.products = seedProducts();
  db.inventory = seedInventory();
  db.carts = new Map();
  db.coupons = seedCoupons();
  db.orders = new Map();
  db.notifications = [];
}
