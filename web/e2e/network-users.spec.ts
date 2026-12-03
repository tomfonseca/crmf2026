import { expect, test, type Page } from "@playwright/test";
import { dashIdentity } from "../test/dash-fixtures";
const base = "http://127.0.0.1:5178";
async function api(page: Page, admin = true) {
  const state = { fail: false, forbidden: false, expired: false };
  const requests: string[] = [];
  await page.route("http://localhost:8080/v1/**", async (route) => {
    const request = route.request(),
      url = new URL(request.url());
    requests.push(url.pathname + url.search);
    expect(request.method()).toBe("GET");
    expect(request.headers()["authorization"]).toBeUndefined();
    const headers = {
      "Access-Control-Allow-Origin": base,
      "Access-Control-Allow-Credentials": "true",
      "Cache-Control": "no-store",
    };
    if (url.pathname === "/v1/me")
      return route.fulfill({
        headers,
        status: state.expired ? 401 : 200,
        json: state.expired
          ? { status: 401, type: "unauthenticated", title: "Expired" }
          : {
              ...dashIdentity,
              grants: admin ? [{ role: "network_admin" }] : dashIdentity.grants,
            },
      });
    if (url.pathname === "/v1/users") {
      expect([...url.searchParams.keys()].every((k) => k === "after")).toBe(
        true,
      );
      if (state.fail || state.forbidden || state.expired) {
        const status = state.expired ? 401 : state.forbidden ? 403 : 503;
        return route.fulfill({
          headers,
          status,
          json: {
            status,
            type: "unavailable",
            title: "Do not show private diagnostic",
          },
        });
      }
      const after = url.searchParams.get("after");
      const items = Array.from({ length: after ? 1 : 100 }, (_, i) => ({
        id: `10000000-0000-4000-8000-${String((after ? 101 : 1) + i).padStart(12, "0")}`,
        name: after ? "Última pessoa sintética" : `Pessoa sintética ${i + 1}`,
        email: `pessoa${i + 1}@example.invalid`,
        status: after ? "invited" : "active",
        created_at: "2026-01-01T00:00:00Z",
        grants:
          i === 0
            ? [{ role: "network_admin" }]
            : [{ role: "employee", store_id: dashIdentity.store_ids[0] }],
      }));
      return route.fulfill({
        headers,
        json: { items, ...(!after ? { next_cursor: items[99].id } : {}) },
      });
    }
    throw new Error(
      "Users must not request analytical routes, tenant selectors or writes",
    );
  });
  return { state, requests };
}
test("admin opens a real read-only route, paginates and clears identities after denied refresh", async ({
  page,
}) => {
  const { state, requests } = await api(page);
  await page.goto(base + "/usuarios");
  await expect(
    page.getByRole("heading", { name: "Usuários da rede" }),
  ).toBeVisible();
  await expect(
    page.getByText("Pessoa sintética 1", { exact: true }),
  ).toBeVisible();
  await expect(page.getByText(/100 usuário\(s\) nesta página/)).toBeVisible();
  await page.getByRole("button", { name: "Próxima página" }).click();
  await expect(page.getByText("Última pessoa sintética")).toBeVisible();
  await expect(page.getByText("Convidado", { exact: true })).toBeVisible();
  await expect(
    page.getByText("Pessoa sintética 1", { exact: true }),
  ).toHaveCount(0);
  state.forbidden = true;
  await page.getByRole("button", { name: "Atualizar usuários" }).click();
  await expect(page.getByRole("alert")).toContainText("não está autorizado");
  await expect(page.getByText("Última pessoa sintética")).toHaveCount(0);
  expect(requests.some((p) => p.startsWith("/v1/dash/"))).toBe(false);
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
});
test("employee direct URL reveals neither user list nor administration navigation", async ({
  page,
}) => {
  const { requests } = await api(page, false);
  await page.goto(base + "/usuarios");
  await expect(page.getByRole("alert")).toContainText(
    "Somente administradores",
  );
  await expect(
    page.getByRole("link", { name: "Usuários da rede" }),
  ).toHaveCount(0);
  expect(requests.length).toBeGreaterThan(0);
  expect(requests.every((path) => path === "/v1/me")).toBe(true);
});
for (const width of [320, 360])
  test(`read-only user cards and navigation fit ${width}px in both themes`, async ({
    page,
  }) => {
    await api(page);
    await page.setViewportSize({ width, height: 800 });
    await page.goto(base + "/usuarios");
    await expect(
      page.getByText("Pessoa sintética 1", { exact: true }),
    ).toBeVisible();
    for (let i = 0; i < 2; i++) {
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      ).toBe(true);
      await page.getByRole("button", { name: /Usar tema/ }).click();
    }
    await page.getByRole("button", { name: "Abrir navegação" }).click();
    await expect(
      page.getByRole("dialog", { name: "Barra lateral" }),
    ).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(
      page.getByRole("button", { name: "Abrir navegação" }),
    ).toBeFocused();
    await page.evaluate(() => window.dispatchEvent(new Event("pagehide")));
    await expect(page.getByText(/Conteúdo oculto/)).toBeVisible();
    await expect(
      page.getByText("Pessoa sintética 1", { exact: true }),
    ).toHaveCount(0);
  });
