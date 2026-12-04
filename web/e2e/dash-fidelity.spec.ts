import { expect, test, type Page } from "@playwright/test";
import { mkdir, readFile, readdir } from "node:fs/promises";
import { resolve, join } from "node:path";
import { dashIdentity, dashReport } from "../test/dash-fixtures";

const base = "http://127.0.0.1:5178";
const referenceRoot = process.env.CRMF_DESIGN_REFERENCES;
const phase = process.env.CRMF_DESIGN_PHASE ?? "depois";
async function capture(page: Page, number: string, width: number) {
  if (!referenceRoot) return;
  const directory = number.startsWith("0") ? "01-autenticacao" : "03-dash";
  const file = (await readdir(join(referenceRoot, directory))).find((f) =>
    f.startsWith(number + "-"),
  );
  if (!file) throw new Error(`Missing authorized reference ${number}`);
  const output = resolve("../.tools/design/fidelidade/dash");
  await mkdir(output, { recursive: true });
  await page.evaluate(() => document.fonts.ready);
  const actual = await page.screenshot({ fullPage: true });
  const prototype = await readFile(join(referenceRoot, directory, file));
  const compose = await page.context().newPage();
  await compose.setViewportSize({ width: width * 2, height: 1000 });
  await compose.setContent(
    `<style>body{margin:0;background:#fafafa;font:14px Arial;color:#404040}main{display:grid;grid-template-columns:repeat(2,${width}px)}img{width:100%;display:block}h2,p{padding:8px;margin:0}section{min-width:0;border-right:1px solid #aaa}</style><main><section><h2>${file}</h2><p>PNG original proporcional; somente 005 e 297 têm referência mobile própria.</p><img src="data:image/png;base64,${prototype.toString("base64")}"></section><section><h2>${phase} · Chromium ${width}px</h2><p>Fixture sintética; ausências preservadas conforme contrato atual.</p><img src="data:image/png;base64,${actual.toString("base64")}"></section></main>`,
  );
  await compose
    .locator("img")
    .evaluateAll((imgs) => Promise.all(imgs.map((i) => i.decode())));
  await compose.screenshot({
    path: join(output, `${number}-${phase}-${width}.png`),
    fullPage: true,
  });
  await compose.close();
}
for (const width of [1440, 390]) {
  test(`Dash fidelity: scoped content and unavailable states at ${width}px`, async ({
    page,
  }) => {
    test.slow();
    await page.setViewportSize({ width, height: 900 });
    let role = "employee",
      fail = false;
    const errors: string[] = [];
    page.on("pageerror", (error) => errors.push(error.message));
    await page.route("http://localhost:8080/v1/**", async (route) => {
      const request = route.request(),
        url = new URL(request.url());
      expect(request.method()).toBe("GET");
      const headers = {
        "Access-Control-Allow-Origin": base,
        "Access-Control-Allow-Credentials": "true",
      };
      if (url.pathname === "/v1/me")
        return route.fulfill({
          headers,
          json: {
            ...dashIdentity,
            grants: role === "employee" ? dashIdentity.grants : [{ role }],
          },
        });
      if (url.pathname === "/v1/dash/report") {
        if (fail)
          return route.fulfill({
            headers,
            status: 503,
            json: { type: "unavailable", title: "Unavailable", status: 503 },
          });
        const report = dashReport(
          url.searchParams.get("from")!,
          url.searchParams.get("to")!,
          url.searchParams.get("store") ?? undefined,
          true,
        );
        report.metrics = {
          ...report.metrics,
          net: "48230.0000",
          coupons: "1184.0000",
          ticket: "40.7300",
          units_per_coupon: "2.4000",
          share: "8.8000",
          store_net: "548230.0000",
        };
        return route.fulfill({ headers, json: report });
      }
      if (url.pathname === "/v1/users")
        return route.fulfill({
          headers,
          json: {
            items: [
              {
                id: dashIdentity.user_id,
                name: "Marina Exemplo",
                email: "marina@example.invalid",
                status: "active",
                created_at: "2026-01-01T00:00:00Z",
                grants: [{ role: "network_admin" }],
              },
            ],
          },
        });
      throw new Error(`Unexpected API: ${request.method()} ${url.pathname}`);
    });
    const noOverflow = async () =>
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      ).toBe(true);
    await page.goto(base + "/meu-desempenho");
    await expect(page.locator(".performance-kpis")).toContainText("48.230");
    await expect(
      page.getByRole("button", { name: "Usar tema escuro" }),
    ).toHaveCSS("background-color", "rgba(0, 0, 0, 0)");
    await expect(page.locator(".sidebar-close")).toBeHidden();
    if (width === 1440) await expect(page.locator(".mobile-menu")).toBeHidden();
    await expect(page.locator(".chart svg")).toBeVisible();
    await expect(page.locator(".performance-kpis")).toContainText(
      "Itens por cupom",
    );
    await expect(page.locator(".performance-kpis")).not.toContainText(
      "Fidelidade",
    );
    await capture(page, "227", width);
    await noOverflow();
    fail = true;
    await page.getByRole("button", { name: "Atualizar", exact: true }).click();
    await expect(page.getByRole("alert")).toContainText(
      "Nenhum dado de demonstração",
    );
    await capture(page, "234", width);
    fail = false;
    await page.goto(base + "/minhas-metas");
    await expect(page.getByText("1–6 de 7 registros")).toBeVisible();
    await capture(page, "235", width);
    await noOverflow();
    role = "network_admin";
    await page.goto(base + "/usuarios");
    await expect(page.getByText("marina@example.invalid")).toBeVisible();
    await expect(
      page.getByRole("table", { name: "Usuários e permissões cadastradas" }),
    ).toBeVisible();
    await capture(page, "276", width);
    await noOverflow();
    await page.getByRole("button", { name: "Usar tema escuro" }).click();
    await expect(page.locator(".dashboard").last()).toHaveAttribute(
      "data-theme",
      "dark",
    );
    expect(errors).toEqual([]);
  });
  test(`Dash login references at ${width}px`, async ({ page }) => {
    test.slow();
    let release: (() => void) | undefined;
    await page.setViewportSize({ width, height: 900 });
    await page.route("http://localhost:8080/v1/**", async (route) => {
      const request = route.request(),
        path = new URL(request.url()).pathname;
      if (request.method() === "OPTIONS")
        return route.fulfill({
          status: 204,
          headers: {
            "Access-Control-Allow-Origin": base,
            "Access-Control-Allow-Credentials": "true",
            "Access-Control-Allow-Headers": "content-type,x-crmf-request",
            "Access-Control-Allow-Methods": "POST",
          },
        });
      if (path === "/v1/auth/login") {
        expect(request.method()).toBe("POST");
        await new Promise<void>((resolve) => {
          release = resolve;
        });
        return route.fulfill({
          status: 401,
          headers: {
            "Access-Control-Allow-Origin": base,
            "Access-Control-Allow-Credentials": "true",
          },
          json: {
            type: "invalid_credentials",
            title: "Invalid credentials",
            status: 401,
          },
        });
      }
      expect(request.method()).toBe("GET");
      expect(path).toBe("/v1/me");
      await route.fulfill({
        status: 401,
        headers: {
          "Access-Control-Allow-Origin": base,
          "Access-Control-Allow-Credentials": "true",
        },
        json: {},
      });
    });
    await page.goto(base + "/login");
    await expect(page.getByLabel("E-mail", { exact: true })).toBeVisible();
    await capture(page, width === 390 ? "005" : "001", width);
    await page.getByRole("button", { name: "Entrar", exact: true }).click();
    await expect(page.getByText("Informe o e-mail.")).toBeVisible();
    await capture(page, "004", width);
    await page
      .getByLabel("E-mail", { exact: true })
      .fill("pessoa@example.invalid");
    await page
      .getByLabel("Senha", { exact: true })
      .fill("Synthetic password only");
    await page.getByRole("button", { name: "Entrar", exact: true }).click();
    await expect(
      page.getByRole("button", { name: "Entrando…", exact: true }),
    ).toBeDisabled();
    await capture(page, "002", width);
    await expect.poll(() => typeof release).toBe("function");
    release?.();
    await expect(page.getByRole("alert")).toBeVisible();
    await capture(page, "003", width);
  });
  test(`Dash account references at ${width}px`, async ({ page }) => {
    test.slow();
    await page.setViewportSize({ width, height: 900 });
    await page.route("http://localhost:8080/v1/**", async (route) => {
      expect(route.request().method()).toBe("GET");
      const path = new URL(route.request().url()).pathname;
      const headers = {
        "Access-Control-Allow-Origin": base,
        "Access-Control-Allow-Credentials": "true",
      };
      if (path === "/v1/me")
        return route.fulfill({ headers, json: dashIdentity });
      if (path === "/v1/me/sessions")
        return route.fulfill({
          headers,
          json: {
            items: [
              {
                id: dashIdentity.user_id,
                current: true,
                created_at: "2026-11-25T10:00:00Z",
                last_seen_at: "2026-11-25T14:02:00Z",
                idle_expires_at: "2026-11-25T16:00:00Z",
                expires_at: "2026-11-26T10:00:00Z",
                mfa_verified: false,
              },
            ],
          },
        });
      throw new Error(`Unexpected account API ${path}`);
    });
    await page.goto(base + "/login/minha-conta");
    await expect(
      page.getByRole("heading", { name: "Minha conta" }),
    ).toBeVisible();
    await capture(page, "062", width);
    for (const [tab, number] of [
      ["Senha", "064"],
      ["Sessões", "065"],
      ["Segurança e passkeys", "066"],
    ]) {
      await page.getByRole("tab", { name: tab, exact: true }).click();
      if (number === "065")
        await expect(
          page.getByRole("cell", {
            name: `Esta sessão ${dashIdentity.user_id}`,
            exact: true,
          }),
        ).toBeVisible();
      await capture(page, number, width);
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      ).toBe(true);
    }
  });
}
