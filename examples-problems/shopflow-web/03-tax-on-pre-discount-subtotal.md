# Tax Computed on Pre-Discount Subtotal with Wrong Rate

- **App**: `examples/shopflow-web`
- **Type**: Functional bug
- **Files**: `src/pricing/taxCalculator.ts`, `src/orders/checkoutService.ts`

## Symptom
At checkout, tax is charged on the full pre-discount subtotal (ignoring applied coupons), and uses a hardcoded `20%` rate instead of `CONFIG.taxRate` (`22%`).

## Root Cause
`calculateTax(preDiscountSubtotal, _discount)` ignores the `_discount` parameter and uses a module-local `CHECKOUT_TAX_RATE = 0.2`.
