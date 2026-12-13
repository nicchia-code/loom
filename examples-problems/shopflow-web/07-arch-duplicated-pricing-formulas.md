# Duplicated and Divergent Pricing Formulas Across Three Modules

- **App**: `examples/shopflow-web`
- **Type**: Architectural flaw
- **Files**: `src/cart/cartService.ts`, `src/orders/checkoutService.ts`, `src/pricing/taxCalculator.ts`, `src/analytics/revenueReport.ts`, `src/config.ts`

## Symptom
The customer sees one total in the cart preview, gets charged a different total at checkout, and admins see a third number in revenue analytics.

## Root Cause
Order/cart total calculation is duplicated in three places with different hardcoded rules:
1. `cartService.computeCartPreview`: `22%` tax on discounted subtotal, free shipping at `$75`, `$7.50` shipping fee.
2. `checkoutService.checkout` + `taxCalculator`: `20%` tax on pre-discount subtotal, free shipping at `$100` (`CONFIG.freeShippingThreshold`), `$9.99` shipping fee.
3. `analytics/revenueReport.getRevenueSummary`: raw sum of `unitPrice * quantity` ignoring discounts, tax, and shipping.

Pricing should be owned by a single shared pricing service using one configuration source.
