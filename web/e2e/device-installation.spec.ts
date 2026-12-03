import { expect, test } from "@playwright/test";
const origin = "http://localhost:5187";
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
  test(`device enrollment and inventory at ${width}px use synthetic contracts only`, async ({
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
      name: "Servidor principal sintético",
      status: "pending",
      created_at: "2026-11-29T12:00:00Z",
      pairing_expires_at: "2026-11-29T12:15:00Z",
    };
    const active = {
      ...pending,
      status: "active",
      paired_at: "2026-11-29T12:01:00Z",
      agent_version: "0.1.0",
      last_contact_at: "2026-11-29T12:02:00Z",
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
        memory_bytes: 8 * 1024 ** 3,
        volumes: [
          {
            unit: "C:",
            total_bytes: 100 * 1024 ** 3,
            used_bytes: 40 * 1024 ** 3,
            free_bytes: 60 * 1024 ** 3,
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
      if (path === "/v1/hq/stores")
        return route.fulfill({ headers, json: { items: [store] } });
      if (path === `/v1/hq/stores/${storeId}/enrollments`) {
        if (request.method() === "POST") {
          writes++;
          expect(created).toBe(false);
          expect(request.headers()["x-crmf-request"]).toBe("1");
          expect(request.postDataJSON()).toEqual({
            name: pending.name,
            store_version: 1,
            send_email: true,
            copy_network: true,
          });
          created = true;
          return route.fulfill({
            status: 201,
            headers,
            json: {
              device: pending,
              code: "ABCDEFGH",
              delivery_status: "accepted",
            },
          });
        }
        return route.fulfill({
          headers,
          json: {
            items: created ? [paired ? active : pending] : [],
            email_available: true,
          },
        });
      }
      if (path === `/v1/hq/stores/${storeId}/enrollments/${deviceId}/profile`)
        return route.fulfill({
          headers,
          json: {
            schema_version: 1,
            expected_device_id: deviceId,
            expected_tenant_id: storeId,
            expected_store_id: storeId,
            device_name: pending.name,
            store_name: store.name,
            network_name: store.network_name,
            origin: "https://ingest.synthetic.invalid",
            download_url: "https://qg.synthetic.invalid/setup.exe",
            timezone: store.timezone,
            erp: "linx_big",
            interval_seconds: 5400,
          },
        });
      throw new Error(
        "Unexpected synthetic request: " + request.method() + " " + path,
      );
    });
    await page.goto(origin + "/devices");
    await page.getByLabel("Loja dos dispositivos").selectOption(storeId);
    await expect(
      page.getByText("Nenhum dispositivo cadastrado nesta loja."),
    ).toBeVisible();
    await page.getByRole("button", { name: "Novo dispositivo" }).click();
    await page.getByLabel("Nome do dispositivo").fill(pending.name);
    await page.getByLabel("Enviar instruções ao administrador da loja").check();
    await page.getByLabel("Enviar cópia ao administrador da rede").check();
    await page
      .getByRole("button", { name: "Criar dispositivo", exact: true })
      .click();
    await expect(page.getByText("ABCDEFGH", { exact: true })).toBeVisible();
    await expect(page.getByText(/não confirma entrega na caixa/)).toBeVisible();
    const download = page.waitForEvent("download");
    await page
      .getByRole("button", { name: "Baixar perfil de instalação", exact: true })
      .click();
    expect((await download).suggestedFilename()).toBe(
      `CRMF-dispositivo-${deviceId}.json`,
    );
    await expect(
      page.getByRole("link", { name: "Baixar instalador .exe" }),
    ).toHaveAttribute("href", "https://qg.synthetic.invalid/setup.exe");
    paired = true;
    await page
      .getByRole("button", { name: "Concluir e ocultar código" })
      .click();
    await expect(page.getByText("ABCDEFGH", { exact: true })).toHaveCount(0);
    await page.getByText("Inventário do servidor", { exact: true }).click();
    await expect(
      page.getByText("CPU sintética", { exact: true }),
    ).toBeVisible();
    await expect(page.getByText("8 GiB", { exact: true })).toBeVisible();
    await expect(
      page.getByRole("button", { name: "Novo dispositivo" }),
    ).toBeDisabled();
    await expect
      .poll(() =>
        page
          .locator("html")
          .evaluate((element) => element.scrollWidth <= innerWidth),
      )
      .toBe(true);
    expect(writes).toBe(1);
    expect(errors).toEqual([]);
    expect(await page.evaluate(() => sessionStorage.length)).toBe(0);
    await page.screenshot({
      path: `test-results/device-installation-${width}.png`,
      fullPage: true,
    });
  });
