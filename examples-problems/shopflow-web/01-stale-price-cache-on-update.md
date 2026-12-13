# Stale Price Cache After Admin Price Update

- **App**: `examples/shopflow-web`
- **Type**: Functional bug
- **Files**: `src/catalog/catalogService.ts`, `src/catalog/priceCache.ts`, `src/routes/adminRoutes.ts`

## Symptom
After an admin updates a product's price via `PATCH /api/admin/products/:id/price`, `GET /api/products`, cart additions, and checkout continue charging the old price.

## Root Cause
`getEffectivePrice` caches the initial price in `priceCache`, but `updateProductPrice` only mutates `db.products` and never invalidates or updates `priceCache`.

## Reproduction
1. `GET /api/products` (populates `priceCache` for `p-1` at `89.00`).
2. `PATCH /api/admin/products/p-1/price` with `{"price": 120}`.
3. `GET /api/products` still returns `effectivePrice: 89` for `p-1`.
