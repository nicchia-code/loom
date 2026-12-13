# Inventory Stock Leaked on Failed Payment

- **App**: `examples/shopflow-web`
- **Type**: Functional bug
- **Files**: `src/orders/checkoutService.ts`

## Symptom
When a checkout payment is declined (e.g. `cardLast4: "0000"`), the items' available stock remains permanently decremented even though no order was created.

## Root Cause
`checkout` decrements `inv.available -= item.quantity` before calling `chargeCard`, and throws immediately when `!payment.approved` without rolling back the decremented stock.

## Reproduction
1. Check stock of `p-4` (`available: 3`).
2. Add 2 units of `p-4` to a cart and call `POST /api/checkout` with `cardLast4: "0000"`.
3. Checkout returns an error, yet `p-4` stock is now `1` instead of `3`.
