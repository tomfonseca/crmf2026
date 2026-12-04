import { expect, test } from "@playwright/test";
const origin = "http://localhost:5177";
const id = "00000000-0000-7000-8000-000000000001";

test("QG unavailable routes retain reference structure without inventing data or operations", async ({
  page,
}) => {
  const calls: string[] = [];
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route("**/v1/**", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    const call = request.method() + " " + url.pathname;
    calls.push(call);
    expect(url.origin).toBe("http://localhost:8080");
    expect(call).toBe("GET /v1/hq/me");
    expect(url.search).toBe("");
    await route.fulfill({
      headers: {
        "Access-Control-Allow-Origin": origin,
        "Access-Control-Allow-Credentials": "true",
      },
      json: {
        realm: "platform",
        user_id: id,
        store_ids: [],
        grants: [{ role: "platform_support" }],
      },
    });
  });
  for (const width of [1440, 1024, 768, 390]) {
    await page.setViewportSize({ width, height: 900 });
    for (const [path, title] of [
      ["/overview", "Painel operacional"],
      ["/users", "Usuários internos"],
      ["/audit", "Auditoria"],
      ["/audit/" + id, "Evento de auditoria"],
    ]) {
      await page.goto(origin + path);
      await expect(page.getByRole("heading", { level: 1 })).toHaveText(title);
      await expect(
        page.getByText("Acesso de suporte: somente leitura.", { exact: true }),
      ).toBeVisible();
      await expect(
        page.getByText(/Indisponível — integração prevista/),
      ).toBeVisible();
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      ).toBe(true);
      if (path === "/overview") {
        await expect(page.locator(".qg-read-kpis .is-unavailable")).toHaveText(
          Array(4).fill("Indisponível"),
        );
        await expect(
          page.locator(".qg-read-kpis .is-unavailable").first(),
        ).toHaveCSS("font-size", "20px");
        const columns = await page
          .locator(".qg-read-kpis")
          .evaluate(
            (e) => getComputedStyle(e).gridTemplateColumns.split(" ").length,
          );
        expect(columns).toBe(
          width >= 1280 ? 4 : width >= 992 ? 3 : width < 760 ? 2 : 4,
        );
        await expect(
          page.getByRole("button", { name: "Atualizar", exact: true }),
        ).toBeDisabled();
        await expect(page.getByRole("table")).toHaveCount(1);
        await expect(page.locator(".qg-topbar .ds-notifications")).toHaveCSS(
          "margin-top",
          "0px",
        );
        await expect(page.locator(".qg-topbar .ds-notifications")).toHaveCSS(
          "border-top-width",
          "0px",
        );
      } else if (path === "/users") {
        await expect(page.getByRole("columnheader")).toHaveText([
          "Usuário",
          "Papel",
          "Situação",
          "Último acesso",
          "Ações",
        ]);
        await expect(
          page.getByRole("button", { name: "Convidar usuário", exact: true }),
        ).toHaveCount(0);
      } else if (path === "/audit") {
        await expect(page.getByRole("columnheader")).toHaveText([
          "Quando",
          "Ator",
          "Ação",
          "Recurso afetado",
          "Resultado",
        ]);
        await expect(
          page.getByLabel("Buscar por ator ou recurso"),
        ).toBeDisabled();
        await expect(
          page.getByRole("button", { name: "Exportar CSV", exact: true }),
        ).toBeDisabled();
      } else {
        await expect(page.getByRole("heading", { level: 2 })).toHaveText([
          "Evento",
          "Detalhes",
        ]);
        await page
          .getByRole("button", {
            name: "← Voltar para a auditoria",
            exact: true,
          })
          .click();
        await expect(page).toHaveURL(origin + "/audit");
      }
    }
    await page.goto(origin + "/minha-conta");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(
      "Minha conta",
    );
    await expect(page.locator(".auth-profile > div")).toHaveCount(6);
    await expect(page.locator(".auth-profile dd").first()).toHaveText(
      "Não disponibilizado pela API",
    );
    const profileColumns = await page
      .locator(".auth-profile > div")
      .first()
      .evaluate(
        (e) => getComputedStyle(e).gridTemplateColumns.split(" ").length,
      );
    expect(profileColumns).toBe(width < 760 ? 1 : 2);
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
  }
  expect(calls.length).toBeGreaterThan(0);
  expect(calls.every((call) => call === "GET /v1/hq/me")).toBe(true);
  expect(errors).toEqual([]);
});

test("QG synthetic preview is labelled and shares the overview presentation", async ({
  page,
}) => {
  const requests: string[] = [];
  page.on("request", (request) => {
    if (new URL(request.url()).pathname.startsWith("/v1/"))
      requests.push(request.url());
  });
  await page.goto(origin + "/__qg-design");
  await expect(page.locator(".qg-read-kpis .kpi-value")).toHaveText([
    "3",
    "20",
    "44",
    "5",
  ]);
  await expect(page.getByText(/Dados de exemplo\./)).toBeVisible();
  await expect(page.locator(".qg-reference-alerts li")).toHaveCount(4);
  await page
    .getByLabel("Prancheta")
    .selectOption("QG-Painel--estado-sem-dados.html");
  await expect(page.locator(".qg-read-kpis .is-unavailable")).toHaveCount(4);
  await page.getByRole("button", { name: "Tema escuro", exact: true }).click();
  await expect(page.locator(".qg-read-kpis .kpi").first()).toHaveCSS(
    "background-color",
    "rgb(38, 38, 38)",
  );
  expect(requests).toEqual([]);
});
