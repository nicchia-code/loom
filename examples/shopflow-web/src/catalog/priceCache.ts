const cachedPrices = new Map<string, number>();

export function getCachedPrice(productId: string): number | undefined {
  return cachedPrices.get(productId);
}

export function setCachedPrice(productId: string, price: number): void {
  cachedPrices.set(productId, price);
}

export function clearPriceCache(): void {
  cachedPrices.clear();
}
