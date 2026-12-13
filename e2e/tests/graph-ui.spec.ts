import { test, expect } from "@playwright/test";

test.describe("graph-ui-explorer", () => {
  test("happy-ui-audit: loads snapshot and explores flows, overview, and requirements", async ({ page }) => {
    await page.goto("/");

    await expect(page.locator("#projectName")).toHaveText("loom");
    await expect(page.locator("#coverageBadge")).toContainText("Coverage:");
    await expect(page.locator("#flowsSidebar .nav-item").first()).toBeVisible();
    await expect(page.locator("#nodesLayer > *").first()).toBeVisible();

    await page.locator("#overviewNavBtn").click();
    await expect(page.locator("#nodesLayer > *").first()).toBeVisible();

    await page.locator("#tabReqs").click();
    await expect(page.locator("#drawerContent")).toContainText("single-binary-embed");
  });

  test("unhappy-ui-initial-load-error: shows toast and error card when /api/graph fails", async ({ page }) => {
    await page.route("**/api/graph", (route) =>
      route.fulfill({
        status: 500,
        contentType: "application/json",
        body: JSON.stringify({ error: "simulated backend failure" }),
      })
    );

    await page.goto("/");

    await expect(page.locator("#toast")).toContainText("Failed to load graph: simulated backend failure");
    await expect(page.locator("#drawerContent")).toContainText("Failed to load graph");
    await expect(page.locator("#drawerContent")).toContainText("simulated backend failure");
  });

  test("happy-ui-trigger-tests: runs tests from UI and refreshes snapshot", async ({ page }) => {
    await page.route("**/api/tests/run", (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ passed: 3, failed: 0, blocked: 0 }),
      })
    );

    await page.goto("/");
    await expect(page.locator("#projectName")).toHaveText("loom");

    const reloadPromise = page.waitForResponse((res) => res.url().endsWith("/api/graph") && res.status() === 200);
    await page.locator("#runTestsBtn").click();
    await reloadPromise;

    await expect(page.locator("#toast")).toContainText("Tests: 3 pass, 0 fail, 0 blocked");
  });

  test("unhappy-ui-trigger-tests-error: shows error toast when /api/tests/run fails", async ({ page }) => {
    await page.route("**/api/tests/run", (route) =>
      route.fulfill({
        status: 500,
        contentType: "application/json",
        body: JSON.stringify({ error: "test runner unavailable" }),
      })
    );

    await page.goto("/");
    await expect(page.locator("#projectName")).toHaveText("loom");

    await page.locator("#runTestsBtn").click();
    await expect(page.locator("#toast")).toContainText("test runner unavailable");
  });
});
