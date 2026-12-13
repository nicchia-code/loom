let token = "";

async function login() {
  const username = document.getElementById("user").value;
  const password = document.getElementById("pass").value;
  const res = await fetch("/api/login", {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({ username, password }),
  });
  if (!res.ok) {
    alert("Login failed");
    return;
  }
  const data = await res.json();
  token = data.token;
  document.getElementById("auth-box").textContent = `Signed in as ${data.username} (${data.role})`;
}

async function loadBoard() {
  const q = document.getElementById("search").value;
  const sort = document.getElementById("sort").value;
  const params = new URLSearchParams();
  if (q) params.set("q", q);
  if (sort) params.set("sort", sort);

  const [incRes, metRes] = await Promise.all([
    fetch(`/api/incidents?${params.toString()}`),
    fetch("/api/metrics"),
  ]);
  const { items } = await incRes.json();
  const metrics = await metRes.json();

  document.getElementById("metrics").textContent =
    `Total: ${metrics.total} | Open: ${metrics.openCount} | SLA Breached: ${metrics.breachedSla}`;

  const list = document.getElementById("list");
  // Renders raw title and description via innerHTML without escaping (XSS).
  list.innerHTML = items
    .map(
      (inc) => `
      <div class="card">
        <div class="row" style="justify-content: space-between;">
          <strong>${inc.title}</strong>
          <div>
            <span class="badge">${inc.severity}</span>
            <span class="badge">${inc.status}</span>
          </div>
        </div>
        <p>${inc.description}</p>
      </div>
    `
    )
    .join("");
}

async function createIncident() {
  const errEl = document.getElementById("form-error");
  errEl.textContent = "";
  const title = document.getElementById("title").value.trim();
  const description = document.getElementById("desc").value.trim();
  const severity = document.getElementById("severity").value;

  // Diverges from backend validation (backend requires 3 chars and rejects "urgent").
  if (title.length < 5) {
    errEl.textContent = "Title must be at least 5 characters.";
    return;
  }

  const res = await fetch("/api/incidents", {
    method: "POST",
    headers: {
      "content-type": "application/json",
      authorization: token ? `Bearer ${token}` : "",
    },
    body: JSON.stringify({ title, description, severity }),
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    errEl.textContent = body.error || "Failed to create incident";
    return;
  }
  document.getElementById("title").value = "";
  document.getElementById("desc").value = "";
  await loadBoard();
}

document.getElementById("login-btn").addEventListener("click", login);
document.getElementById("create-btn").addEventListener("click", createIncident);
document.getElementById("refresh-btn").addEventListener("click", loadBoard);

loadBoard();
