export interface Product {
  id: string;
  sku: string;
  name: string;
  category: string;
  price: number;
  active: boolean;
}

export interface InventoryRecord {
  productId: string;
  available: number;
  reserved: number;
}

export interface CartItem {
  productId: string;
  quantity: number;
  unitPrice: number;
}

export interface Cart {
  id: string;
  items: CartItem[];
  couponCodes: string[];
  updatedAt: string;
}

export interface Coupon {
  code: string;
  kind: "percent" | "fixed";
  value: number;
  minSubtotal: number;
  active: boolean;
}

export type OrderStatus = "paid" | "shipped" | "cancelled";

export interface OrderItem {
  productId: string;
  name: string;
  quantity: number;
  unitPrice: number;
}

export interface Order {
  id: string;
  cartId: string;
  customerEmail: string;
  items: OrderItem[];
  couponsApplied: string[];
  subtotal: number;
  discount: number;
  tax: number;
  shipping: number;
  total: number;
  status: OrderStatus;
  paymentRef: string;
  refundCount: number;
  createdAt: string;
}

export interface PaymentResult {
  approved: boolean;
  reference: string;
  reason?: string;
}

export interface NotificationRecord {
  id: string;
  to: string;
  subject: string;
  orderId: string;
  sentAt: string;
}
