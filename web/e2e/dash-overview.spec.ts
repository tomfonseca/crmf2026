import { expect, test, type Page } from "@playwright/test";
import { overviewIdentity, overviewReport } from "../test/overview-fixtures";
import { dashIdentity, dashStores } from "../test/dash-fixtures";
const base = "http://127.0.0.1:5178";
type State = {
  status: number;
  populated: boolean;
  invalid?: boolean;
  employee?: boolean;
};
async function fixture(page: Page, state: State) {
  const unexpected: string[] = [],
    calls: string[] = [];
  await page.route("http://localhost:8080/v1/**", async (route) => {
    const req = route.request(),
      url = new URL(req.url());
    const headers = {
      "Access-Control-Allow-Origin": base,
      "Access-Control-Allow-Credentials": "true",
      "Cache-Control": "no-store",
    };
    expect(req.headers()["authorization"]).toBeUndefined();
    if (req.method() !== "GET") {
      unexpected.push(req.method() + url.pathname);
      return route.abort();
    }
    if (url.pathname === "/v1/me")
      return route.fulfill({
        headers,
        status: state.status === 401 ? 401 : 200,
        json:
          state.status === 401
            ? { type: "unauthenticated" }
            : state.employee
              ? dashIdentity
              : overviewIdentity,
      });
    if (url.pathname === "/v1/dash/overview") {
      calls.push(url.search);
      expect(
        [...url.searchParams.keys()].every((k) =>
          ["from", "to", "stores"].includes(k),
        ),
      ).toBe(true);
      if (state.status !== 200)
        return route.fulfill({
          headers,
          status: state.status,
          json: { type: "unavailable" },
        });
      const body = overviewReport(
        url.searchParams.get("from")!,
        url.searchParams.get("to")!,
        url.searchParams.get("stores")?.split(",") ?? [],
        state.populated,
      );
      if (state.invalid) body.totals.net_sales = "NaN";
      return route.fulfill({ headers, json: body });
    }
    unexpected.push(url.pathname);
    return route.abort();
  });
  return { unexpected, calls };
}
test("Visão geral: monthly API, store filters/back, gaps, refresh error and unavailable blocks", async ({
  page,
}) => {
  const state: State = { status: 200, populated: true };
  const { unexpected, calls } = await fixture(page, state);
  await page.goto(base + "/visao-geral?month=2026-11");
  await expect(
    page.getByRole("heading", { name: "Visão geral", exact: true }),
  ).toBeVisible();
  await expect(page.getByText(/2 de 2 lojas com valores/)).toBeVisible();
  await expect(
    page.getByRole("img", { name: /Venda líquida por dia/ }),
  ).toBeVisible();
  await expect(page.getByText("Categorias indisponíveis")).toBeVisible();
  await expect(page.getByText("Recomendações indisponíveis")).toBeVisible();
  await page.getByText("Ver tabela diária", { exact: true }).click();
  const table = page.getByRole("region", { name: "Venda líquida por dia" });
  await expect(table.getByRole("row", { name: /^02\/11\/2026/ })).toContainText(
    /R\$\s0,00/,
  );
  await expect(table.getByRole("row", { name: /^03\/11\/2026/ })).toContainText(
    "Indisponível",
  );
  await page
    .getByRole("combobox", { name: "Lojas da visão geral" })
    .selectOption(dashStores[0]);
  await expect(page.getByText(/1 de 1 lojas com valores/)).toBeVisible();
  await expect(page).toHaveURL(new RegExp(`stores=${dashStores[0]}`));
  await page.goBack();
  await expect(page.getByText(/2 de 2 lojas com valores/)).toBeVisible();
  await page.getByLabel("Mês e ano").fill("2026-10");
  await expect(page).toHaveURL(/month=2026-10/);
  await expect(page.getByText(/2 de 2 lojas com valores/)).toBeVisible();
  expect(calls.at(-1)).toContain("to=2026-10-31");
  state.status = 503;
  await page.getByRole("button", { name: "Atualizar", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText(
    "Nenhum dado de demonstração",
  );
  await expect(page.locator(".overview-kpis")).toHaveCount(0);
  state.status = 200;
  state.invalid = true;
  await page.getByRole("button", { name: "Tentar novamente" }).click();
  await expect(page.getByRole("alert")).toContainText("dados incompatíveis");
  expect(unexpected).toEqual([]);
});
test("Visão geral: empty data does not produce sales zero or offline status", async ({
  page,
}) => {
  const { unexpected } = await fixture(page, { status: 200, populated: false });
  await page.goto(base + "/visao-geral?month=2026-11");
  await expect(page.getByText(/0 de 2 lojas com valores/)).toBeVisible();
  await expect(page.locator(".overview-kpis .kpi-value").first()).toHaveText(
    "Indisponível",
  );
  await expect(page.getByText("Sem contato", { exact: true })).toHaveCount(0);
  expect(unexpected).toEqual([]);
});
test("Visão geral: expired session removes financial values", async ({
  page,
}) => {
  const state: State = { status: 200, populated: true };
  const { unexpected } = await fixture(page, state);
  await page.goto(base + "/visao-geral?month=2026-11");
  await expect(page.getByText(/2 de 2 lojas com valores/)).toBeVisible();
  state.status = 401;
  await page.getByRole("button", { name: "Atualizar", exact: true }).click();
  await expect(page.getByLabel("E-mail", { exact: true })).toBeVisible();
  await expect(page.locator(".overview-kpis")).toHaveCount(0);
  expect(unexpected).toEqual([]);
});
test("Visão geral: employee deep-link is denied locally", async ({ page }) => {
  const { unexpected, calls } = await fixture(page, {
    status: 200,
    populated: true,
    employee: true,
  });
  await page.goto(base + "/visao-geral");
  await expect(page.getByText("Visão geral restrita")).toBeVisible();
  expect(calls).toEqual([]);
  expect(unexpected).toEqual([]);
});
test("Visão geral: responsive themes, keyboard and no financial storage", async ({
  page,
}, info) => {
  const { unexpected } = await fixture(page, { status: 200, populated: true });
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto(base + "/visao-geral?month=2026-11");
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
      await expect(page.locator(".dashboard[data-collapsed]")).toHaveAttribute(
        "data-theme",
        theme,
      );
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= window.innerWidth,
        ),
      ).toBe(true);
      await page.screenshot({
        path: info.outputPath(`overview-${width}-${theme}.png`),
        fullPage: true,
      });
    }
    await page.keyboard.press("Tab");
    expect(await page.evaluate(() => document.activeElement?.tagName)).not.toBe(
      "BODY",
    );
  }
  const storage = await page.evaluate(() =>
    JSON.stringify({
      local: { ...localStorage },
      session: { ...sessionStorage },
    }),
  );
  expect(storage).not.toContain("net_sales");
  expect(storage).not.toContain("50.0000");
  expect(errors).toEqual([]);
  expect(unexpected).toEqual([]);
});
