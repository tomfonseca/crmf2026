import { test, expect } from "@playwright/test";
import {
  deviceName,
  deviceOrigin as origin,
  deviceTime,
  installDeviceFixture,
  spareNetworkId,
  store,
  storeId,
} from "./device-fixture";

for (const width of [1440, 360])
  test(`network devices support remains readonly through detail, errors and network selection at ${width}px`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 1000 });
    await page.clock.install({ time: deviceTime });
    const errors: string[] = [];
    page.on("pageerror", (e) => errors.push(e.message));
    const model = await installDeviceFixture(page, {
      support: true,
      active: true,
    });
    await page.goto(origin + "/devices");
    await expect(
      page.getByRole("heading", {
        level: 1,
        name: "Dispositivos",
        exact: true,
      }),
    ).toBeVisible();
    await expect(
      page.getByRole("combobox", { name: "Rede dos dispositivos" }),
    ).toHaveValue(storeId);
    const row = page.getByRole("row").filter({ hasText: store.name });
    await expect(row).toContainText(deviceName);
    await expect(row.getByText("Ativo", { exact: true })).toBeVisible();
    await expect(row.getByText("Em dia", { exact: true })).toBeVisible();
    await expect(
      page.getByRole("button", {
        name: /Novo dispositivo|Revogar|Gerar novo código|Continuar/,
      }),
    ).toHaveCount(0);
    await expect(
      page.getByRole("link", { name: "Cadastrar", exact: true }),
    ).toHaveCount(0);
    await expect
      .poll(() =>
        page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
      )
      .toBe(true);
    await page.screenshot({
      path: `test-results/devices-readonly-${width}.png`,
      fullPage: true,
    });

    // The store-name link is also the mobile entry point (the chevron is desktop-only).
    await row.getByRole("link", { name: store.name, exact: true }).click();
    await expect(
      page.getByRole("heading", { level: 1, name: deviceName, exact: true }),
    ).toBeVisible();
    await expect(
      page.getByRole("heading", { name: "Sincronização", exact: true }),
    ).toBeVisible();
    await expect(
      page.getByRole("button", {
        name: /Trocar servidor|Revogar|Gerar novo código/,
      }),
    ).toHaveCount(0);
    await page.getByRole("link", { name: "DISPOSITIVOS", exact: true }).click();
    await expect(page).toHaveURL(origin + "/devices");
    model.failOverview = true;
    const search = page.getByRole("textbox", {
      name: "Buscar loja, filial ou dispositivo",
    });
    await search.fill("falha");
    await expect(page.getByRole("alert")).toHaveText(
      "Não foi possível carregar os dispositivos.",
    );
    await expect(page.getByRole("table")).toHaveCount(0);
    model.failOverview = false;
    await page
      .getByRole("button", { name: "Tentar de novo", exact: true })
      .click();
    await expect(
      page.getByText("Nenhum resultado para estes filtros.", { exact: true }),
    ).toBeVisible();
    await search.fill("");
    await expect(row).toContainText(deviceName);
    await page
      .getByRole("combobox", { name: "Rede dos dispositivos" })
      .selectOption(spareNetworkId);
    await expect(
      page.getByText("Esta rede ainda não tem lojas", { exact: true }),
    ).toBeVisible();
    await page.reload();
    await expect(
      page.getByRole("combobox", { name: "Rede dos dispositivos" }),
    ).toHaveValue(spareNetworkId);
    await expect(
      page.getByText("Esta rede ainda não tem lojas", { exact: true }),
    ).toBeVisible();
    await expect(
      page.getByRole("link", { name: "Cadastrar", exact: true }),
    ).toHaveCount(0);
    expect(
      await page.evaluate(() => localStorage.getItem("crmf.device.network")),
    ).toBe(spareNetworkId);
    expect(model.writes).toEqual([]);
    expect(
      model.requests.every(
        (r) => r.startsWith("GET ") || r.startsWith("OPTIONS "),
      ),
    ).toBe(true);
    expect(model.unexpected).toEqual([]);
    expect(await page.evaluate(() => sessionStorage.length)).toBe(0);
    expect(errors).toEqual([]);
  });
