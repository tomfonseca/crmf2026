import { expect, test } from "@playwright/test";
const origin = "http://localhost:5177";
const storeId = "00000000-0000-7000-8000-000000000001";
const deviceId = "00000000-0000-7000-8000-000000000002";
const store = {
  id: storeId,
  tenant_id: storeId,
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
  test(`store device screen creates, shows the code and opens the device at ${width}px`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 1000 });
    let created = false,
      paired = false,
      writes = 0;
    const errors: string[] = [];
    page.on("pageerror", (error) => errors.push(error.message));
    const pending = {
      id: deviceId,
      store_id: storeId,
      name: "Servidor da loja",
      source_store: 12,
      status: "pending",
      created_at: "2026-11-29T12:00:00Z",
      pairing_expires_at: "2026-12-02T12:00:00Z",
    };
    const active = {
      ...pending,
      status: "active",
      paired_at: "2026-11-29T12:01:00Z",
      agent_version: "0.2.1",
      last_contact_at: new Date(Date.now() - 60_000).toISOString(),
      inventory: {
        schema_version: 1,
        os: {
          name: "Windows sintético",
          version: "10.0.12345",
          architecture: "amd64",
        },
        processor: {
          model: "CPU sintética",
          physical_cores: 4,
          logical_processors: 8,
        },
        memory_bytes: 8_000_000_000,
        volumes: [
          {
            unit: "C:",
            total_bytes: 100_000_000_000,
            used_bytes: 40_000_000_000,
            free_bytes: 60_000_000_000,
          },
        ],
      },
    };
    await page.route("http://localhost:8080/v1/**", async (route) => {
      const request = route.request(),
        path = new URL(request.url()).pathname;
      const headers = {
        "Access-Control-Allow-Origin": origin,
        "Access-Control-Allow-Credentials": "true",
        "Access-Control-Allow-Methods": "GET, POST, OPTIONS",
        "Access-Control-Allow-Headers": "Content-Type, X-CRMF-Request",
        "Cache-Control": "no-store",
      };
      if (request.method() === "OPTIONS")
        return route.fulfill({ status: 204, headers });
      if (path.endsWith("/me"))
        return route.fulfill({
          headers,
          json: {
            user_id: storeId,
            realm: "platform",
            store_ids: [],
            grants: [{ role: "platform_admin" }],
          },
        });
      if (path === `/v1/hq/stores/${storeId}`)
        return route.fulfill({ headers, json: store });
      if (path === `/v1/hq/stores/${storeId}/enrollments`) {
        if (request.method() === "POST") {
          writes++;
          expect(created).toBe(false);
          expect(request.headers()["x-crmf-request"]).toBe("1");
          expect(request.postDataJSON()).toEqual({
            name: pending.name,
            store_version: 1,
            send_email: false,
            copy_network: false,
            source_store: 12,
          });
          created = true;
          return route.fulfill({
            status: 201,
            headers,
            json: {
              device: pending,
              code: "ABCDEFGH",
              delivery_status: "not_requested",
            },
          });
        }
        return route.fulfill({
          headers,
          json: {
            items: created ? [paired ? active : pending] : [],
            email_available: false,
          },
        });
      }
      throw new Error(
        "Unexpected synthetic request: " + request.method() + " " + path,
      );
    });
    await page.goto(origin + `/stores/${storeId}/devices`);
    await expect(
      page.getByRole("heading", { name: "Dispositivo da loja", exact: true }),
    ).toBeVisible();
    await expect(page.getByText("Nenhum dispositivo nesta loja")).toBeVisible();
    await page.getByLabel("Nome do dispositivo").fill(pending.name);
    const create = page.getByRole("button", {
      name: "Criar dispositivo",
      exact: true,
    });
    await expect(create).toBeDisabled();
    await page.getByLabel("Filial no ERP").fill("12");
    await create.click();
    await expect(page.getByText("ABCD-EFGH", { exact: true })).toBeVisible();
    await expect(page.getByText("CRMF-Agente-x64.msi")).toBeVisible();
    await expect(page.getByText("Aguardando instalação")).toBeVisible();
    await expect
      .poll(() =>
        page.locator("html").evaluate((e) => e.scrollWidth <= innerWidth),
      )
      .toBe(true);
    await page.screenshot({
      path: `test-results/store-device-code-${width}.png`,
      fullPage: true,
    });
    await page.getByRole("button", { name: "Concluir", exact: true }).click();
    await expect(page.getByText("ABCD-EFGH", { exact: true })).toHaveCount(0);
    paired = true;
    await page
      .getByRole("button", { name: "Atualizar lista", exact: true })
      .click();
    await page.getByRole("link", { name: pending.name, exact: true }).click();
    await expect(
      page.getByRole("heading", { level: 1, name: pending.name }),
    ).toBeVisible();
    await expect(page.getByText(/^Saudável\./)).toBeVisible();
    await expect(page.getByText("agente 0.2.1", { exact: true })).toBeVisible();
    await expect(page.getByText(/C: 60 GB livres de 100 GB/)).toBeVisible();
    await expect
      .poll(() =>
        page.locator("html").evaluate((e) => e.scrollWidth <= innerWidth),
      )
      .toBe(true);
    await page.screenshot({
      path: `test-results/device-detail-${width}.png`,
      fullPage: true,
    });
    expect(writes).toBe(1);
    expect(errors).toEqual([]);
  });
