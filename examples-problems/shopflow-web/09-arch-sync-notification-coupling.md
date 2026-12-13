# Synchronous Notification Coupling in Checkout Flow

- **App**: `examples/shopflow-web`
- **Type**: Architectural flaw
- **Files**: `src/orders/checkoutService.ts`, `src/notifications/notifier.ts`

## Symptom
If the email notification provider fails (e.g. recipient ending with `@fail.test`), `POST /api/checkout` returns HTTP `500` to the customer even though their card was already charged, stock was decremented, and the order was persisted in `db.orders`.

## Root Cause
`checkout` awaits `sendOrderConfirmation(order)` synchronously inside the critical checkout transaction without error isolation, retry queue, or outbox/event decoupling.
