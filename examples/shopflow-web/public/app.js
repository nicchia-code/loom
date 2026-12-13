const CART_ID = "demo-cart";

async function loadAll() {
  const [prodRes, cartRes, revRes] = await Promise.all([
    fetch("/api/products"),
    fetch(`/api/carts/${CART_ID}`),
    fetch("/api/admin/revenue"),
  ]);
  const { products } = await prodRes.json();
  const cart = await cartRes.json();
  const rev = await revRes.json();

  const catEl = document.getElementById("catalog");
  catEl.innerHTML = "";
  for (const p of products) {
    const row = document.createElement("div");
    row.className = "row";
    row.innerHTML = `<span><strong>${p.name}</strong> (${p.id}) — $${p.effectivePrice.toFixed(2)} [stock: ${p.stock}]</span>`;
    const btn = document.createElement("button");
    btn.textContent = "Add";
    btn.onclick = async () => {
      await fetch(`/api/carts/${CART_ID}/items`, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ productId: p.id, quantity: 1 }),
      });
      await loadAll();
    };
    row.appendChild(btn);
    catEl.appendChild(row);
  }

  document.getElementById("cart").innerHTML = `
    <div>Items: ${cart.cart.items.length}</div>
    <div>Coupons: ${cart.cart.couponCodes.join(", ") || "none"}</div>
    <div>Subtotal: $${cart.subtotal.toFixed(2)}</div>
    <div>Discount: -$${cart.discount.toFixed(2)}</div>
    <div>Tax: $${cart.tax.toFixed(2)}</div>
    <div>Shipping: $${cart.shipping.toFixed(2)}</div>
    <strong>Total: $${cart.total.toFixed(2)}</strong>
  `;

  document.getElementById("revenue").textContent =
    `Orders: ${rev.orderCount} | Cancelled: ${rev.cancelledCount} | Gross Revenue: $${rev.grossRevenue.toFixed(2)} | AOV: $${rev.averageOrderValue.toFixed(2)}`;
}

document.getElementById("apply-coupon-btn").addEventListener("click", async () => {
  const code = document.getElementById("coupon-code").value.trim();
  if (!code) return;
  await fetch(`/api/carts/${CART_ID}/coupons`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ code }),
  });
  await loadAll();
});

document.getElementById("checkout-btn").addEventListener("click", async () => {
  const res = await fetch("/api/checkout", {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({
      cartId: CART_ID,
      customerEmail: document.getElementById("email").value,
      cardLast4: document.getElementById("card").value,
    }),
  });
  document.getElementById("checkout-out").textContent = JSON.stringify(await res.json(), null, 2);
  await loadAll();
});

document.getElementById("update-price-btn").addEventListener("click", async () => {
  const pid = document.getElementById("admin-pid").value.trim();
  const price = Number(document.getElementById("admin-price").value);
  await fetch(`/api/admin/products/${pid}/price`, {
    method: "PATCH",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ price }),
  });
  await loadAll();
});

loadAll();
