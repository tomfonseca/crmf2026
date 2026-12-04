import { expect, test } from "@playwright/test";
import { qgPreviewCases } from "../apps/hq/src/qg-preview-cases";
import {
  deviceName,
  deviceOrigin as origin,
  installDeviceFixture,
  storeId,
} from "./device-fixture";
test("all 125 QG references render at desktop and 320px without API access", async ({
  page,
}) => {
  test.slow();
  const errors: string[] = [],
    requests: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("request", (r) => {
    if (new URL(r.url()).pathname.startsWith("/v1/")) requests.push(r.url());
  });
  await page.goto("http://localhost:5177/__qg-design");
  const select = page.getByLabel("Prancheta");
  expect(qgPreviewCases.length).toBe(125);
  for (const width of [1440, 320]) {
    await page.setViewportSize({ width, height: 900 });
    for (const entry of qgPreviewCases) {
      await select.selectOption(entry.file);
      await expect(page.locator("main h1")).toHaveText(entry.title);
      await expect(page.locator("h1")).toHaveCount(1);
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
        entry.file + " @" + width,
      ).toBe(true);
    }
  }
  await page.setViewportSize({ width: 1440, height: 900 });
  await select.selectOption("QG-Painel.html");
  await page.screenshot({
    path: "test-results/qg-overview-light.png",
    fullPage: true,
  });
  await select.selectOption("QG-Dispositivo--tema-escuro.html");
  await page.screenshot({
    path: "test-results/qg-device-dark.png",
    fullPage: true,
  });
  expect(errors).toEqual([]);
  expect(requests).toEqual([]);
});
test("operational routes require identity and never manufacture data or commands", async ({
  page,
}) => {
  const requests: string[] = [],
    errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.route("**/v1/**", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    const key = request.method() + " " + url.pathname;
    requests.push(key);
    expect(url.origin).toBe("http://localhost:8080");
    expect(key).toBe("GET /v1/hq/me");
    expect(url.search).toBe("");
    await route.fulfill({
      status: 401,
      headers: {
        "Access-Control-Allow-Origin": origin,
        "Access-Control-Allow-Credentials": "true",
        "Cache-Control": "no-store",
      },
      json: { type: "unauthorized" },
    });
  });
  const routes = [
    "/devices",
    `/devices/new?tenant_id=${storeId}`,
    `/devices/${storeId}/00000000-0000-7000-8000-000000000002`,
    `/devices/history/${storeId}`,
    "/devices/example",
    `/stores/${storeId}/devices`,
    `/stores/${storeId}/pairing`,
    `/stores/${storeId}/devices/00000000-0000-7000-8000-000000000002`,
  ];
  for (const path of routes) {
    const before = requests.length;
    await page.goto(origin + path);
    await expect(
      page.getByRole("heading", {
        level: 1,
        name: "Entrar no QG",
        exact: true,
      }),
    ).toBeVisible();
    expect(requests.length).toBeGreaterThan(before);
    await expect(page.locator(".devices-page")).toHaveCount(0);
    await expect(
      page.getByRole("button", {
        name: /Revogar|Solicitar diagnóstico|Cadastrar|Gerar novo código/,
      }),
    ).toHaveCount(0);
    await expect(page.getByText("DEV-EXEMPLO", { exact: true })).toHaveCount(0);
    await expect(page.getByText(deviceName, { exact: true })).toHaveCount(0);
  }
  // Vite StrictMode may restore twice; every request must still be exactly GET /me.
  expect(requests.every((r) => r === "GET /v1/hq/me")).toBe(true);
  expect(errors).toEqual([]);
});
test("authenticated legacy device routes redirect without manufacturing data or writes", async ({
  page,
}) => {
  const model = await installDeviceFixture(page, {
    support: true,
    active: true,
  });
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const deviceId = "00000000-0000-7000-8000-000000000002";
  for (const [legacy, target, title] of [
    [`/stores/${storeId}/devices`, "/devices", "Dispositivos"],
    [`/stores/${storeId}/pairing`, "/devices", "Dispositivos"],
    [
      `/stores/${storeId}/devices/${deviceId}`,
      `/devices/${storeId}/${deviceId}`,
      deviceName,
    ],
  ]) {
    await page.goto(origin + legacy);
    await expect(page).toHaveURL(origin + target);
    await expect(
      page.getByRole("heading", { level: 1, name: title, exact: true }),
    ).toBeVisible();
    await expect(
      page.getByRole("button", {
        name: /Revogar|Solicitar diagnóstico|Cadastrar|Gerar novo código/,
      }),
    ).toHaveCount(0);
    await expect(page.getByText("DEV-EXEMPLO", { exact: true })).toHaveCount(0);
  }
  expect(model.requests).toContain("GET /v1/hq/devices/overview");
  expect(model.requests).toContain(
    `GET /v1/hq/stores/${storeId}/devices/${deviceId}/sync`,
  );
  expect(model.unexpected).toEqual([]);
  expect(model.writes).toEqual([]);
  expect(errors).toEqual([]);
});
