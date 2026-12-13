import { describe, expect, test } from "bun:test";
import { handleRequest } from "../src/server.ts";

describe("pulse-web smoke", () => {
  test("GET /api/health returns ok", async () => {
    const res = await handleRequest(new Request("http://localhost/api/health"));
    expect(res.status).toBe(200);
    const body = (await res.json()) as { ok: boolean };
    expect(body.ok).toBe(true);
  });
});
