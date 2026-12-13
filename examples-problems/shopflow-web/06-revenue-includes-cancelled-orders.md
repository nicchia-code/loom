# Revenue Report Includes Cancelled Orders and Ignores Discounts

- **App**: `examples/shopflow-web`
- **Type**: Functional bug
- **Files**: `src/analytics/revenueReport.ts`

## Symptom
`GET /api/admin/revenue` overstates `grossRevenue` and `averageOrderValue`: cancelled/refunded orders are still counted in revenue, and discounts/tax/shipping are ignored.

## Root Cause
`getRevenueSummary` iterates over all orders without skipping `order.status === "cancelled"`, and sums raw `unitPrice * quantity` instead of using actual net/paid order totals.
