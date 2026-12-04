import { expect, test } from "@playwright/test";

for (const port of [5177, 5178]) {
  test(`DEV reference on ${port}: tokens, filters, keyboard tabs and destructive confirmation`, async ({
    page,
  }) => {
    const api: string[] = [],
      errors: string[] = [];
    page.on("pageerror", (error) => errors.push(error.message));
    await page.route("**/v1/**", (route) => {
      api.push(route.request().url());
      return route.abort();
    });
    await page.goto(`http://127.0.0.1:${port}/__design`);
    await expect(
      page.getByRole("heading", { name: "Componentes", exact: true }),
    ).toBeVisible();
    await expect(page.locator(".ds-design")).toHaveAttribute(
      "data-theme",
      "light",
    );
    await expect(page.locator(".kpi-value.is-unavailable")).toHaveText([
      "Indisponível",
      "Sem base",
    ]);
    await page.getByRole("button", { name: "Usar tema escuro" }).click();
    expect(
      await page
        .locator("main")
        .evaluate((el) =>
          getComputedStyle(el).getPropertyValue("--ds-page").trim(),
        ),
    ).toBe("#171717");
    expect(
      await page
        .locator("main")
        .evaluate((el) =>
          getComputedStyle(el).getPropertyValue("--ds-accent").trim(),
        ),
    ).toBe("#066fd1");
    await page.getByRole("button", { name: "Usar tema claro" }).click();
    await page
      .getByRole("button", { name: "Remover filtro Loja: HIPER 331" })
      .click();
    await expect(page.getByRole("combobox", { name: "Lojas" })).toHaveValue("");
    await expect(
      page.getByRole("button", { name: "Limpar filtros" }),
    ).toHaveCount(0);
    const sales = page.getByRole("tab", { name: "Vendas", exact: true });
    await sales.focus();
    await page.keyboard.press("ArrowRight");
    await expect(page.getByRole("tab", { name: "Detalhes" })).toBeFocused();
    await expect(page.getByRole("tab", { name: "Detalhes" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await page.keyboard.press("Home");
    await expect(sales).toBeFocused();
    await page.getByText("Ver como tabela", { exact: true }).click();
    await expect(
      page.getByRole("table", { name: "Venda líquida por dia" }),
    ).toBeVisible();
    await expect(page.locator(".ds-bar-missing")).toHaveCount(1);
    for (const width of [1440, 390]) {
      await page.setViewportSize({ width, height: 900 });
      const trigger = page.getByRole("button", {
        name: "Abrir confirmação destrutiva",
      });
      await trigger.click();
      const dialog = page.getByRole("dialog", { name: "Excluir plano" });
      await expect(dialog).toBeVisible();
      const confirm = dialog.getByRole("button", { name: "Excluir plano" });
      await expect(confirm).toBeDisabled();
      await dialog.getByRole("textbox").fill("exemplo-A");
      await expect(confirm).toBeDisabled();
      await dialog.getByRole("textbox").fill("exemplo-a");
      await expect(confirm).toBeEnabled();
      const bounds = await dialog.boundingBox();
      expect(bounds!.width).toBeLessThanOrEqual(width === 390 ? 390 : 560);
      if (width === 390) expect(bounds!.height).toBe(900);
      await page.keyboard.press("Escape");
      await expect(dialog).not.toBeVisible();
      await expect(trigger).toBeFocused();
    }
    await page.getByRole("link", { name: "Estados", exact: true }).click();
    await expect(page.locator(".ds-state-card")).toHaveCount(23);
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
    expect(api).toEqual([]);
    expect(errors).toEqual([]);
  });
}
for (const width of [1440, 1100, 800, 390]) {
  test(`shell breakpoints ${width}: dimensions, drawer, theme and no overflow`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 1000 });
    await page.goto("/meu-desempenho");
    await expect(
      page.getByRole("heading", { name: "Meu desempenho", exact: true }),
    ).toBeVisible();
    expect((await page.locator(".topbar").boundingBox())!.height).toBe(56);
    const sidebar = page.locator(".sidebar");
    if (width >= 992) {
      expect((await sidebar.boundingBox())!.width).toBe(
        width >= 1280 ? 256 : 72,
      );
    } else {
      await expect(sidebar).not.toBeVisible();
      await page
        .getByRole("button", { name: "Abrir navegação", exact: true })
        .click();
      await expect(sidebar).toBeVisible();
      // Visibility precedes the end of the slide transition; measure settled geometry.
      await expect
        .poll(async () => (await sidebar.boundingBox())!.width)
        .toBe(256);
      await page.keyboard.press("Escape");
      await expect(sidebar).not.toBeVisible();
    }
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
    await page.goto("http://127.0.0.1:5177/__qg-design");
    await expect(page.locator(".qg-topbar")).toBeVisible();
    expect((await page.locator(".qg-topbar").boundingBox())!.height).toBe(56);
    if (width >= 992)
      expect((await page.locator(".qg-sidebar").boundingBox())!.width).toBe(
        width >= 1280 ? 256 : 72,
      );
    else {
      await page.getByRole("button", { name: "Alternar menu" }).click();
      await expect(page.locator(".qg-sidebar")).toBeVisible();
      await page.keyboard.press("Escape");
      await expect(page.locator(".qg-sidebar")).not.toBeVisible();
    }
    await page
      .getByRole("button", { name: "Notificações", exact: true })
      .click();
    await expect(page.locator(".ds-notifications-panel")).toContainText(
      "Indisponível",
    );
    await page.keyboard.press("Escape");
    await expect(page.locator(".ds-notifications-panel")).not.toBeVisible();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
  });
}
