// Hardcoded tax rate diverges from CONFIG.taxRate (0.22) used in cart preview.
const CHECKOUT_TAX_RATE = 0.2;

export function calculateTax(preDiscountSubtotal: number, _discount: number): number {
  // Computes tax on full pre-discount subtotal instead of discounted amount.
  return Math.round(preDiscountSubtotal * CHECKOUT_TAX_RATE * 100) / 100;
}
