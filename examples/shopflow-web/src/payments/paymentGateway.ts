import type { PaymentResult } from "../types.ts";

const MAX_SINGLE_CHARGE = 5000;

export async function chargeCard(amount: number, cardLast4: string): Promise<PaymentResult> {
  await Bun.sleep(10);
  if (cardLast4 === "0000") {
    return { approved: false, reference: "", reason: "card declined by issuer" };
  }
  if (amount > MAX_SINGLE_CHARGE) {
    return { approved: false, reference: "", reason: "amount exceeds transaction limit" };
  }
  return {
    approved: true,
    reference: `pay_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`,
  };
}

export async function refundCharge(reference: string, amount: number): Promise<{ refunded: boolean; reference: string; amount: number }> {
  await Bun.sleep(5);
  return { refunded: true, reference, amount };
}
