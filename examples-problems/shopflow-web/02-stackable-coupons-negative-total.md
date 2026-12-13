# Stackable / Duplicate Coupons Produce Negative Totals

- **App**: `examples/shopflow-web`
- **Type**: Functional bug
- **Files**: `src/cart/cartService.ts`, `src/pricing/couponService.ts`, `src/orders/checkoutService.ts`

## Symptom
A user can apply the same coupon code multiple times (or stack `VIP50` + `SAVE20` on a `$45` item), driving `subtotal - discount` and the final order total negative.

## Root Cause
- `applyCouponToCart` appends to `cart.couponCodes` without checking for duplicates or stacking limits.
- `calculateDiscount` sums all coupons without clamping the discount to `subtotal`.

## Reproduction
Add `p-2` ($45) to a cart, apply `VIP50` twice via `POST /api/carts/:id/coupons`, and inspect the cart preview or checkout: `discount` becomes `100` on a `$45` subtotal.
