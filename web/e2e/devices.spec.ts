import { test, expect } from "@playwright/test";
const origin = "http://localhost:5177";
const id = "00000000-0000-7000-8000-000000000001";
const other = "00000000-0000-7000-8000-000000000002";
const device = "00000000-0000-7000-8000-000000000003";
const store = {
  id,
  tenant_id: id,
  network_slug: "synthetic",
  network_name: "Rede sintética",
  cnpj: "00000000000191",
  code: "S1",
  name: "Loja sintética",
  city: "",
  uf: "",
  timezone: "America/Sao_Paulo",
  erp: "linx_big",
  status: "active",
  version: 1,
};
for (const width of [1440, 360])
  test(`devices page lists the selected store's devices at ${width}px`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 1000 });
    const errors: string[] = [];
    let writes = 0,
      fail = false;
    page.on("pageerror", (e) => errors.push(e.message));
    await page.route("http://localhost:8080/v1/**", async (route) => {
      const request = route.request(),
        path = new URL(request.url()).pathname;
      const headers = {
        "Access-Control-Allow-Origin": origin,
        "Access-Control-Allow-Credentials": "true",
        "Cache-Control": "no-store",
      };
      if (!["GET", "OPTIONS"].includes(request.method())) writes++;
      expect(request.method()).toBe("GET");
      if (path.endsWith("/me"))
        return route.fulfill({
          headers,
          json: {
            user_id: id,
            realm: "platform",
            store_ids: [],
            grants: [{ role: "platform_support" }],
          },
        });
      if (path === `/v1/hq/stores/${id}/enrollments`)
        return route.fulfill({
          headers,
          status: fail ? 503 : 200,
          json: fail
            ? { type: "store_unavailable" }
            : {
                items: [
                  {
                    id: device,
                    store_id: id,
                    name: "Servidor da loja",
                    source_store: 12,
                    status: "active",
                    created_at: "2026-11-27T11:00:00Z",
                    paired_at: "2026-11-27T12:00:00Z",
                  },
                ],
                email_available: false,
              },
        });
      if (path === `/v1/hq/stores/${other}/enrollments`)
        return route.fulfill({
          headers,
          json: { items: [], email_available: false },
        });
      if (path === "/v1/hq/stores")
        return route.fulfill({
          headers,
          json: {
            items: [
              store,
              { ...store, id: other, code: "S2", name: "Outra loja" },
            ],
          },
        });
      if (path === `/v1/hq/stores/${id}`)
        return route.fulfill({ headers, json: store });
      throw new Error("Unexpected API request: " + path);
    });
    await page.goto(origin + "/devices");
    await expect(
      page.getByRole("heading", { name: "Dispositivos", exact: true }),
    ).toBeVisible();
    await page.getByLabel("Loja dos dispositivos").selectOption(id);
    await expect(
      page.getByRole("link", { name: "Servidor da loja", exact: true }),
    ).toBeVisible();
    await expect(page.getByText("Pareado", { exact: true })).toBeVisible();
    await expect(
      page.getByRole("button", { name: /Criar|Revogar|Gerar/ }),
    ).toHaveCount(0);
    await expect
      .poll(() =>
        page.locator("html").evaluate((e) => e.scrollWidth <= innerWidth),
      )
      .toBe(true);
    await page.screenshot({
      path: `test-results/devices-readonly-${width}.png`,
      fullPage: true,
    });
    fail = true;
    await page
      .getByRole("button", { name: "Atualizar lista", exact: true })
      .click();
    await expect(
      page.getByText("Não foi possível carregar os dispositivos."),
    ).toBeVisible();
    fail = false;
    await page.getByLabel("Loja dos dispositivos").selectOption(other);
    await expect(page.getByText("Nenhum dispositivo nesta loja")).toBeVisible();
    expect(writes).toBe(0);
    expect(await page.evaluate(() => sessionStorage.length)).toBe(0);
    expect(errors).toEqual([]);
  });
