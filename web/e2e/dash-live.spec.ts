import { expect, test, type Page } from "@playwright/test";
import { readFile } from "node:fs/promises";
import { dashIdentity, dashReport } from "../test/dash-fixtures";

const base = "http://127.0.0.1:5178";
type State = {
  populated: boolean;
  fail: boolean;
  expired: boolean;
  invalid: boolean;
};
async function interceptedAPI(page: Page, state: State) {
  const requests: string[] = [];
  await page.route("http://localhost:8080/v1/**", async (route) => {
    const request = route.request(),
      url = new URL(request.url());
    requests.push(url.pathname + url.search);
    expect(request.headers()["authorization"]).toBeUndefined();
    const headers = {
      "Access-Control-Allow-Origin": base,
      "Access-Control-Allow-Credentials": "true",
      "Cache-Control": "no-store",
    };
    if (url.pathname === "/v1/me")
      return route.fulfill({
        status: state.expired ? 401 : 200,
        headers,
        json: state.expired
          ? { type: "unauthenticated", status: 401, title: "Expired" }
          : dashIdentity,
      });
    if (url.pathname === "/v1/dash/report") {
      for (const key of url.searchParams.keys())
        expect(["from", "to", "store"]).toContain(key);
      if (state.expired || state.fail)
        return route.fulfill({
          status: state.expired ? 401 : 503,
          headers,
          json: {
            type: "unavailable",
            status: state.expired ? 401 : 503,
            title: "Unavailable",
          },
        });
      const report = dashReport(
        url.searchParams.get("from")!,
        url.searchParams.get("to")!,
        url.searchParams.get("store") ?? undefined,
        state.populated,
      );
      if (state.invalid) report.metrics.net = "NaN";
      return route.fulfill({ headers, json: report });
    }
    throw new Error("Unexpected live workspace route");
  });
  return requests;
}
test("live Dash uses the typed intercepted API and never falls back to demo or zero", async ({
  page,
}) => {
  const state = {
    populated: false,
    fail: false,
    expired: false,
    invalid: false,
  };
  const requests = await interceptedAPI(page, state);
  await page.goto(base + "/meu-desempenho");
  await expect(
    page.getByRole("heading", { name: "Meu desempenho", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByText(/Ainda não recebemos dados de vendas/),
  ).toBeVisible();
  await expect(
    page.getByText("Série anual sem dados confirmados"),
  ).toBeVisible();
  await expect(page.getByText(/Pericles/)).toHaveCount(0);
  await expect(page.getByText(/R\$\s0,00/)).toHaveCount(0);
  expect(requests.some((s) => s.startsWith("/v1/dash/report?"))).toBe(true);
  state.populated = true;
  await page.getByRole("button", { name: "Atualizar", exact: true }).click();
  await expect(
    page
      .locator(".kpi")
      .filter({
        has: page
          .locator(".kpi-label")
          .getByText("Venda líquida", { exact: true }),
      })
      .locator(".kpi-value"),
  ).toHaveText(/R\$\s7,00/);
  state.fail = true;
  await page.getByRole("button", { name: "Atualizar", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText(
    "Nenhum dado de demonstração",
  );
  await expect(page.getByText(/R\$\s7,00/)).toHaveCount(0);
  state.fail = false;
  state.invalid = true;
  await page.getByRole("button", { name: "Tentar novamente" }).click();
  await expect(page.getByRole("alert")).toContainText("dados incompatíveis");
  await expect(page.getByText("NaN", { exact: true })).toHaveCount(0);
  const storage = await page.evaluate(() => ({
    local: Object.values(localStorage),
    session: Object.values(sessionStorage),
  }));
  expect(
    storage.local.every((v) =>
      ["light", "dark", "expanded", "collapsed"].includes(v),
    ),
  ).toBe(true);
  expect(storage.session).toEqual([]);
});
test("live goals preserve pagination, sorting, filtered CSV and spreadsheet safety", async ({
  page,
}) => {
  await interceptedAPI(page, {
    populated: true,
    fail: false,
    expired: false,
    invalid: false,
  });
  await page.goto(base + "/minhas-metas");
  await expect(page.getByText("1–6 de 7 registros")).toBeVisible();
  await page.getByRole("button", { name: "Próxima página" }).click();
  await expect(page.getByText("7–7 de 7 registros")).toBeVisible();
  let download = page.waitForEvent("download");
  await page.getByRole("button", { name: "Exportar CSV" }).click();
  let csv = await readFile((await (await download).path())!, "utf8");
  expect(csv.charCodeAt(0)).toBe(0xfeff);
  expect(csv.split("\r\n")).toHaveLength(9);
  expect(csv).toContain('"\'=1+1"');
  expect(csv).toContain("Grupo sintético 7");
  expect(csv).toContain("Calendário não homologado");
  await page
    .getByRole("searchbox", { name: "Buscar na tabela" })
    .fill("sintetico 7");
  await expect(page.getByText(/1–1 de 1 registros/)).toBeVisible();
  await page.getByRole("button", { name: /Líquido/ }).click();
  await expect(
    page.getByRole("columnheader", { name: /Líquido/ }),
  ).toHaveAttribute("aria-sort", "ascending");
  download = page.waitForEvent("download");
  await page.getByRole("button", { name: "Exportar CSV" }).click();
  csv = await readFile((await (await download).path())!, "utf8");
  expect(csv.split("\r\n")).toHaveLength(3);
  expect(csv).toContain("Grupo sintético 7");
  expect(csv).not.toContain("Grupo sintético 2");
});
test("live Dash 320–360px supports themes, trapped drawer and scrollable goal table", async ({
  page,
}, info) => {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await interceptedAPI(page, {
    populated: true,
    fail: false,
    expired: false,
    invalid: false,
  });
  for (const width of [320, 360]) {
    await page.setViewportSize({ width, height: 820 });
    await page.goto(base + "/minhas-metas");
    await expect(
      page.getByRole("heading", { name: "Minhas metas", exact: true }),
    ).toBeVisible();
    await expect(page.getByText("1–6 de 7 registros")).toBeVisible();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
    ).toBe(true);
    const drawer = page.getByRole("button", {
      name: "Abrir navegação",
      exact: true,
    });
    await drawer.click();
    await expect(
      page.getByRole("dialog", { name: "Barra lateral" }),
    ).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(
      page.getByRole("dialog", { name: "Barra lateral" }),
    ).toHaveCount(0);
    await expect(drawer).toBeFocused();
    await page
      .getByRole("button", { name: /Usar tema claro|Usar tema escuro/ })
      .click();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
    ).toBe(true);
    await page.screenshot({
      path: info.outputPath(`dash-live-${width}.png`),
      fullPage: true,
    });
  }
  expect(errors).toEqual([]);
});
test("expired live session removes business data and returns to login", async ({
  page,
}) => {
  const state = {
    populated: true,
    fail: false,
    expired: false,
    invalid: false,
  };
  await interceptedAPI(page, state);
  await page.goto(base + "/meu-desempenho");
  await expect(
    page
      .locator(".kpi")
      .filter({
        has: page
          .locator(".kpi-label")
          .getByText("Venda líquida", { exact: true }),
      })
      .locator(".kpi-value"),
  ).toHaveText(/R\$\s7,00/);
  state.expired = true;
  await page.getByRole("button", { name: "Atualizar", exact: true }).click();
  await expect(page.getByRole("textbox", { name: "E-mail" })).toBeVisible();
  await expect(page.getByText(/R\$\s7,00/)).toHaveCount(0);
});
