import { expect, test } from "@playwright/test";
const origin = "http://localhost:5178";
for (const width of [1440, 390]) {
  test(`Dash login cover at ${width}px preserves form and responsive layout`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 900 });
    const errors: string[] = [];
    page.on("pageerror", (error) => errors.push(error.message));
    await page.route("http://localhost:8080/v1/**", async (route) => {
      expect(route.request().method()).toBe("GET");
      expect(new URL(route.request().url()).pathname).toBe("/v1/me");
      await route.fulfill({
        status: 401,
        headers: {
          "Access-Control-Allow-Origin": origin,
          "Access-Control-Allow-Credentials": "true",
          "Cache-Control": "no-store",
        },
        json: { type: "unauthenticated" },
      });
    });
    await page.goto(origin + "/login");
    await expect(
      page.getByRole("button", { name: "Entrar", exact: true }),
    ).toBeVisible();
    await expect(page.getByLabel("E-mail", { exact: true })).toBeVisible();
    await expect(page.getByLabel("Senha", { exact: true })).toHaveAttribute(
      "type",
      "password",
    );
    const cover = page.locator(".auth-cover img");
    await expect(cover).toHaveAttribute(
      "alt",
      "Fachada de farmácia com atendimento ao cliente",
    );
    if (width >= 992) {
      await expect(cover).toBeVisible();
      await expect
        .poll(() =>
          cover.evaluate(
            (element) => (element as HTMLImageElement).naturalWidth,
          ),
        )
        .toBe(1310);
      await expect(cover).toHaveCSS("object-fit", "cover");
      await expect(cover).toHaveCSS("opacity", "0.5");
    } else await expect(cover).toBeHidden();
    await expect(
      page.getByText("[Imagem de capa]", { exact: true }),
    ).toHaveCount(0);
    await page.getByRole("button", { name: "Usar tema escuro" }).click();
    await expect(page.locator(".auth-app")).toHaveAttribute(
      "data-theme",
      "dark",
    );
    await expect
      .poll(() =>
        page
          .locator("html")
          .evaluate((element) => element.scrollWidth <= innerWidth),
      )
      .toBe(true);
    expect(errors).toEqual([]);
    await page.screenshot({
      path: `test-results/dash-login-cover-${width}.png`,
      fullPage: true,
    });
  });
}
