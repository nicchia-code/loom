# Cancelling an Order Does Not Restock and Allows Double Refunds

- **App**: `examples/shopflow-web`
- **Type**: Functional bug
- **Files**: `src/orders/orderService.ts`

## Symptom
1. Calling `POST /api/orders/:id/cancel` never restores the order's items back into inventory.
2. Calling `POST /api/orders/:id/cancel` on an already `cancelled` or `shipped` order succeeds again, issuing duplicate refunds (`refundCount` increments repeatedly).

## Root Cause
`cancelOrder` lacks a status transition guard (`order.status !== "paid"`) and never calls `inventoryService.releaseStock` (or `adjustStock`) for `order.items`.
