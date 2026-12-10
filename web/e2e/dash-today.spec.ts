import { expect, test, type Page } from "@playwright/test";
import { dashIdentity, dashReport, dashStores } from "../test/dash-fixtures";
import { todayReport } from "../test/today-fixtures";
const base = "http://127.0.0.1:5178";
type State = {
  status: number;
  populated: boolean;
  invalid?: boolean;
  partial?: boolean;
};
async function fixture(page: Page, state: State) {
  const calls: string[] = [],
    unexpected: string[] = [];
  await page.route("http://localhost:8080/v1/**", async (route) => {
    const request = route.request(),
      url = new URL(request.url());
    const headers = {
      "Access-Control-Allow-Origin": base,
      "Access-Control-Allow-Credentials": "true",
      "Cache-Control": "no-store",
    };
    expect(request.headers()["authorization"]).toBeUndefined();
    if (request.method() !== "GET") {
      unexpected.push(request.method() + url.pathname);
      return route.abort();
    }
    if (url.pathname === "/v1/me")
      return route.fulfill({
        headers,
        status: state.status === 401 ? 401 : 200,
        json: state.status === 401 ? { type: "unauthenticated" } : dashIdentity,
      });
    if (url.pathname === "/v1/dash/today") {
      calls.push(url.search);
      expect([...url.searchParams.keys()].every((k) => k === "store")).toBe(
        true,
      );
      if (state.status !== 200)
        return route.fulfill({
          headers,
          status: state.status,
          json: {
            type: state.status === 403 ? "module_not_in_plan" : "unavailable",
          },
        });
      const body = todayReport(
        url.searchParams.get("store") ?? undefined,
        state.populated,
      );
      if (state.invalid) body.stores[0].kpis.net = "NaN";
      if (state.partial && body.network) {
        const missing = todayReport(undefined, false).stores[1];
        missing.freshness.state = "stale";
        missing.freshness.last_received_at = "2026-12-10T15:30:00Z";
        missing.freshness.age_seconds = 3600;
        body.stores[1] = missing;
        body.network.stores_with_data = 1;
        body.network.stores_stale = 1;
        body.network.kpis = {
          ...body.stores[0].kpis,
          previous_net: null,
          previous_coupons: null,
          previous_ticket: null,
          net_change: null,
          coupons_change: null,
          ticket_change: null,
        };
        body.network.hours = body.stores[0].hours.map((h) => ({
          ...h,
          previous_net: null,
        }));
      }
      return route.fulfill({ headers, json: body });
    }
    if (url.pathname === "/v1/dash/report")
      return route.fulfill({
        headers,
        json: dashReport(
          url.searchParams.get("from")!,
          url.searchParams.get("to")!,
          url.searchParams.get("store") ?? undefined,
        ),
      });
    unexpected.push(url.pathname);
    return route.abort();
  });
  return { calls, unexpected };
}
test("Hoje: direct link, exact values, filters/history, gaps, failure and plan lock", async ({
  page,
}) => {
  const state: State = { status: 200, populated: true };
  const { calls, unexpected } = await fixture(page, state);
  await page.goto(base + "/hoje");
  await expect(
    page.getByRole("heading", { name: "Hoje", exact: true }),
  ).toBeVisible();
  await expect(page.getByText(/2 de 2 lojas com valores/)).toBeVisible();
  await expect(page.getByRole("img", { name: /Venda por hora/ })).toBeVisible();
  await page.getByText("Ver valores por hora", { exact: true }).click();
  const table = page.getByRole("region", { name: "Valores por hora" });
  await expect(table.getByRole("row", { name: /^8h / })).toContainText(
    /R\$\s0,00/,
  );
  await expect(table.getByRole("row", { name: /^14h/ })).toContainText(
    "Indisponível",
  );
  await page
    .getByRole("combobox", { name: "Loja de hoje" })
    .selectOption(dashStores[0]);
  await expect(page).toHaveURL(new RegExp(`store=${dashStores[0]}`));
  await expect(page.locator(".today-kpis .kpi-value").first()).toHaveText(
    /R\$\s25,00/,
  );
  await page.goBack();
  await expect(page.getByText(/2 de 2 lojas com valores/)).toBeVisible();
  state.partial = true;
  await page.getByRole("button", { name: "Atualizar", exact: true }).click();
  await expect(page.getByText(/1 de 2 lojas com valores/)).toBeVisible();
  await expect(
    page.getByText("Recebimento atrasado", { exact: true }),
  ).toBeVisible();
  state.status = 503;
  await page.getByRole("button", { name: "Atualizar", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText(
    "Nenhum dado de demonstração",
  );
  await expect(page.locator(".today-kpis")).toHaveCount(0);
  state.status = 403;
  await page.getByRole("button", { name: "Tentar novamente" }).click();
  await expect(
    page.getByText("Hoje não faz parte do plano da sua rede"),
  ).toBeVisible();
  await expect(page.getByText(/Nenhum plano foi alterado/)).toBeVisible();
  expect(calls.length).toBeGreaterThan(3);
  expect(unexpected).toEqual([]);
});
test("Hoje: responsive themes, menu navigation and no browser storage of sales", async ({
  page,
}, info) => {
  const state: State = { status: 200, populated: true };
  const { unexpected } = await fixture(page, state);
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto(base + "/hoje");
    await expect(page.getByText(/2 de 2 lojas com valores/)).toBeVisible();
    for (const theme of ["light", "dark"]) {
      if (
        (await page
          .locator(".dashboard[data-collapsed]")
          .getAttribute("data-theme")) !== theme
      )
        await page
          .getByRole("button", { name: /Usar tema claro|Usar tema escuro/ })
          .click();
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      ).toBe(true);
      await page.screenshot({
        path: info.outputPath(`today-${width}-${theme}.png`),
        fullPage: true,
      });
    }
  }
  await page
    .getByRole("button", { name: "Abrir navegação", exact: true })
    .click();
  await page.getByRole("link", { name: "Meu desempenho", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Meu desempenho", exact: true }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Abrir navegação", exact: true })
    .click();
  await page.getByRole("link", { name: "Hoje", exact: true }).click();
  await expect(page.getByText(/2 de 2 lojas com valores/)).toBeVisible();
  const storage = await page.evaluate(() => ({
    local: Object.values(localStorage),
    session: Object.values(sessionStorage),
  }));
  expect(
    storage.local.every((v) =>
      ["light", "dark", "collapsed", "expanded"].includes(v),
    ),
  ).toBe(true);
  expect(storage.session).toEqual([]);
  expect(unexpected).toEqual([]);
  expect(errors).toEqual([]);
});
test("Hoje: missing data, incompatible response and session expiry clear financial values", async ({
  page,
}) => {
  const state: State = { status: 200, populated: false };
  const { unexpected } = await fixture(page, state);
  await page.goto(base + "/hoje");
  await expect(page.getByText(/0 de 2 lojas com valores/)).toBeVisible();
  await expect(page.getByText(/R\$\s0,00/)).toHaveCount(0);
  state.populated = true;
  state.invalid = true;
  await page.getByRole("button", { name: "Atualizar", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("dados incompatíveis");
  state.invalid = false;
  await page.getByRole("button", { name: "Tentar novamente" }).click();
  await expect(page.getByText(/2 de 2 lojas com valores/)).toBeVisible();
  state.status = 401;
  await page.getByRole("button", { name: "Atualizar", exact: true }).click();
  await expect(page.getByLabel("E-mail", { exact: true })).toBeVisible();
  await expect(page.locator(".today-kpis")).toHaveCount(0);
  expect(unexpected).toEqual([]);
});
test("Hoje: automatically polls after 60s and stops after navigation", async ({
  page,
}) => {
  await page.clock.install();
  const state: State = { status: 200, populated: true };
  const { calls, unexpected } = await fixture(page, state);
  await page.goto(base + "/hoje");
  await expect(page.getByText(/2 de 2 lojas com valores/)).toBeVisible();
  const initial = calls.length;
  await page.clock.runFor(60000);
  await expect.poll(() => calls.length).toBeGreaterThan(initial);
  await page.getByRole("link", { name: "Meu desempenho", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Meu desempenho", exact: true }),
  ).toBeVisible();
  const stopped = calls.length;
  await page.clock.runFor(61000);
  expect(calls).toHaveLength(stopped);
  expect(unexpected).toEqual([]);
});
