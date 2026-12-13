# Checkout Bypasses Inventory Service Layer

- **App**: `examples/shopflow-web`
- **Type**: Architectural flaw
- **Files**: `src/orders/checkoutService.ts`, `src/inventory/inventoryService.ts`, `src/db/memoryDb.ts`

## Symptom
`inventoryService` exposes `reserveStock`, `commitReservedStock`, and `releaseStock`, yet `reserved` always stays `0` during checkout and inventory invariants can be violated.

## Root Cause
`memoryDb.ts` exports raw mutable maps, and `checkoutService.ts` mutates `db.inventory.get(item.productId).available` directly instead of going through `inventoryService`. This bypass also contributed directly to the stock-leak bug on payment failure.
