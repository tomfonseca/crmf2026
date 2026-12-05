import { test, expect } from "@playwright/test";
import { dashIdentity, dashReport } from "../test/dash-fixtures";

const base = process.env.CRMF_LIVE_TEST_BASE ?? "http://127.0.0.1:5178";
test("received store data feed the native cards, annual series and period filters without an extra board", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 1000 });
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.route("http://localhost:8080/v1/**", async (route) => {
    const url = new URL(route.request().url());
    const headers = {
      "Access-Control-Allow-Origin": base,
      "Access-Control-Allow-Credentials": "true",
      "Cache-Control": "no-store",
    };
    if (route.request().method() !== "GET")
      throw new Error("Unexpected API method");
    if (url.pathname === "/v1/me")
      return route.fulfill({ headers, json: dashIdentity });
    if (url.pathname !== "/v1/dash/report")
      throw new Error("Unexpected API request");
    const from = url.searchParams.get("from")!,
      to = url.searchParams.get("to")!;
    const report = dashReport(
      from,
      to,
      url.searchParams.get("store") ?? undefined,
    );
    report.metric_basis = "store";
    report.history_from = "2026-06-01";
    for (const s of [...report.store_options, ...report.stores])
      s.today = "2026-12-05";
    report.metrics.status = "partial";
    const amounts = {
      status: "partial" as const,
      net: "90.0000",
      store_net: "90.0000",
      coupons: "4.0000",
      store_coupons: "4.0000",
      quantity: "6.0000",
      ticket: "22.5000",
    };
    if (from <= "2026-09-01" && to >= "2026-09-01")
      report.metrics = { ...report.metrics, ...amounts };
    report.series = report.series.map((s) =>
      s.month === "2026-09" ? { ...s, ...amounts } : s,
    );
    return route.fulfill({ headers, json: report });
  });
  await page.goto(base + "/meu-desempenho");
  await expect(
    page.getByRole("heading", { name: "Desempenho da loja", exact: true }),
  ).toBeVisible();
  const month = page.getByRole("combobox", { name: "Mês", exact: true });
  await expect(month).toHaveValue("12");
  await expect(month.getByRole("option", { name: "maio" })).toBeDisabled();
  await expect(month.getByRole("option", { name: "junho" })).toBeEnabled();
  await expect(
    page
      .getByRole("combobox", { name: "Ano", exact: true })
      .getByRole("option"),
  ).toHaveText(["2026"]);
  await month.selectOption("9");
  const card = (name: string) =>
    page
      .locator(".kpi")
      .filter({
        has: page.locator(".kpi-label").getByText(name, { exact: true }),
      })
      .locator(".kpi-value");
  await expect(card("Venda líquida")).toHaveText(/R\$\s90,00/);
  await expect(card("Clientes atendidos")).toHaveText("4");
  await expect(card("Ticket médio")).toHaveText(/R\$\s22,50/);
  await expect(card("Hoje na loja")).toHaveText("Indisponível");
  await expect(card("Itens por cupom")).toHaveText("Indisponível");
  await expect(
    page.locator(".kpi-label").getByText("CMV", { exact: true }),
  ).toHaveCount(0);
  await expect(card("Participação na loja")).toHaveText("Indisponível");
  await expect(page.locator(".received-sales")).toHaveCount(0);
  await expect(
    page.getByRole("combobox", { name: "Mês", exact: true }),
  ).toHaveValue("9");
  await expect(
    page
      .getByRole("status")
      .filter({ hasText: /Vendedor ainda não vem do ERP/ }),
  ).toBeVisible();
  await expect(page.getByText("Dados parciais", { exact: true })).toBeVisible();
  await expect(page.getByText(/Comparação.*Sem base/)).toBeVisible();
  await page.screenshot({
    path: "test-results/native-store-indicators-desktop.png",
    fullPage: true,
  });
  await page.setViewportSize({ width: 360, height: 900 });
  await expect(card("Venda líquida")).toHaveText(/R\$\s90,00/);
  await expect
    .poll(() =>
      page.locator("html").evaluate((e) => e.scrollWidth > innerWidth),
    )
    .toBe(false);
  await page.screenshot({
    path: "test-results/native-store-indicators-mobile.png",
    fullPage: true,
  });
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page
    .getByRole("combobox", { name: "Mês", exact: true })
    .selectOption("6");
  await expect(card("Venda líquida")).toHaveText("Indisponível");
  await expect(
    page.getByText(/Não há totais disponíveis neste período/),
  ).toBeVisible();
  await page.goto(base + "/minhas-metas");
  await expect(page.getByLabel("Data inicial")).toHaveAttribute(
    "min",
    "2026-06-01",
  );
  await expect(page.getByLabel("Data final")).toHaveAttribute(
    "min",
    "2026-06-01",
  );
  expect(errors).toEqual([]);
});
