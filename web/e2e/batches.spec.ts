import { test, expect } from "@playwright/test";
const origin = "http://localhost:5177";
const tenant = "00000000-0000-7000-8000-000000000001";
const store = "00000000-0000-7000-8000-000000000002";
const device = "00000000-0000-7000-8000-000000000003";
const processed = "a1000000-0000-7000-8000-000000000001";
const received = "b2000000-0000-7000-8000-000000000002";
function batch(id: string, minutesAgo: number, state: string) {
  const at = new Date(Date.now() - minutesAgo * 60000).toISOString();
  return {
    id,
    tenant_id: tenant,
    network_name: "Rede sintética",
    store_id: store,
    store_code: "S1",
    store_name: "Loja sintética",
    device_id: device,
    device_name: "Servidor da loja",
    state,
    attempts: [],
    received_at: at,
    ...(state === "processed" ? { processed_at: at } : {}),
    window_from: "2026-11-25",
    window_to: "2026-11-25",
    size_bytes: 190000,
    row_count: 1180,
    connector_version: "1.4.2",
    sha256: "7c41" + "0".repeat(56) + "e09a",
  };
}
for (const width of [1440, 360])
  test(`sales monitor lists batches and opens one at ${width}px`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 1000 });
    const errors: string[] = [];
    page.on("pageerror", (e) => errors.push(e.message));
    const items = [
      batch(processed, 90, "processed"),
      batch(received, 20, "received"),
      {
        ...batch("c3000000-0000-7000-8000-000000000003", 30, "failed"),
        last_error_code: "hash_mismatch",
        attempts: [
          {
            step: "upload",
            outcome: "refused",
            code: "hash_mismatch",
            occurred_at: new Date().toISOString(),
            duration_ms: 12,
          },
        ],
      },
      batch("d4000000-0000-7000-8000-000000000004", 40, "stalled"),
    ];
    await page.route("http://localhost:8080/v1/**", async (route) => {
      const request = route.request(),
        url = new URL(request.url()),
        path = url.pathname;
      const headers = {
        "Access-Control-Allow-Origin": origin,
        "Access-Control-Allow-Credentials": "true",
        "Cache-Control": "no-store",
      };
      expect(request.method()).toBe("GET");
      if (path.endsWith("/me"))
        return route.fulfill({
          headers,
          json: {
            user_id: tenant,
            realm: "platform",
            store_ids: [],
            grants: [{ role: "platform_support" }],
          },
        });
      if (path === "/v1/hq/tenants")
        return route.fulfill({ headers, json: { items: [] } });
      if (path === "/v1/hq/stores/freshness")
        return route.fulfill({
          headers,
          json: {
            items: [
              {
                store_id: store,
                tenant_id: tenant,
                store_code: "S1",
                store_name: "Loja sintética",
                interval_seconds: 60,
                last_sent_at: new Date(Date.now() - 600000).toISOString(),
              },
            ],
            truncated: false,
          },
        });
      if (path === "/v1/hq/stores")
        return route.fulfill({ headers, json: { items: [] } });
      if (path === "/v1/hq/batches") {
        expect(url.searchParams.get("from")).toBeTruthy();
        return route.fulfill({ headers, json: { items, truncated: false } });
      }
      const item = items.find((b) => path === `/v1/hq/batches/${b.id}`);
      if (item) return route.fulfill({ headers, json: item });
      throw new Error("Unexpected API request: " + path);
    });
    await page.goto(origin + "/batches");
    await expect(
      page.getByRole("heading", { name: "Monitor de envios", exact: true }),
    ).toBeVisible();
    const table = page.getByRole("table", { name: "Lotes" });
    await expect(table.getByText("Processado", { exact: true })).toBeVisible();
    await expect(table.getByText("Recebido", { exact: true })).toBeVisible();
    await expect(table.getByText("Falhou", { exact: true })).toBeVisible();
    await expect(table.getByText("Parado", { exact: true })).toBeVisible();
    await expect(page.getByText(/Último envio há/)).toBeVisible();
    await expect(page.getByText("Envio atrasado")).toBeVisible();
    for (const [state, label] of [
      ["failed", "Falhou"],
      ["stalled", "Parado"],
    ]) {
      await page.getByLabel("Situação").selectOption(state);
      await expect(table.getByText(label, { exact: true })).toBeVisible();
      await expect(table.locator("tbody tr")).toHaveCount(1);
    }
    await page.getByLabel("Situação").selectOption("processed");
    await expect(table.getByText("Recebido", { exact: true })).toHaveCount(0);
    await page.getByLabel("Situação").selectOption("");
    await expect
      .poll(() =>
        page.locator("html").evaluate((e) => e.scrollWidth <= innerWidth),
      )
      .toBe(true);
    await page.screenshot({
      path: `test-results/batches-${width}.png`,
      fullPage: true,
    });
    await page.getByRole("link", { name: "#b2000000" }).click();
    await expect(
      page.getByRole("heading", {
        level: 1,
        name: "Lote #b2000000",
        exact: true,
      }),
    ).toBeVisible();
    await expect(page.getByText(/ainda não processado/)).toBeVisible();
    await expect(page.getByText("sha256:7c41…e09a")).toBeVisible();
    await page.screenshot({
      path: `test-results/batch-detail-${width}.png`,
      fullPage: true,
    });
    await page.goto(origin + "/batches/c3000000-0000-7000-8000-000000000003");
    await expect(page.getByRole("list", { name: "Tentativas" })).toContainText(
      "Hash do arquivo divergente",
    );
    await expect(
      page.getByRole("status").filter({ hasText: "Falhou" }),
    ).toBeVisible();
    await page.goto(origin + "/batches/d4000000-0000-7000-8000-000000000004");
    await expect(
      page.getByRole("status").filter({ hasText: "Parado" }),
    ).toBeVisible();
    await expect
      .poll(() =>
        page.locator("html").evaluate((e) => e.scrollWidth <= innerWidth),
      )
      .toBe(true);
    expect(errors).toEqual([]);
  });
