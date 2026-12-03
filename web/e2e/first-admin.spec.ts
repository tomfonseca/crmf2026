import { expect, test } from "@playwright/test";
const id = "00000000-0000-7000-8000-000000000001";
const proof = "A".repeat(43);
const root = "http://localhost:5177";
test("assisted first admin stays separate from QG, has a memory-only proof and mobile first access", async ({
  page,
  context,
}) => {
  let revision = 0,
    issued = 0,
    accepted = 0;
  await context.route("http://localhost:8080/v1/**", async (route) => {
    const req = route.request(),
      path = new URL(req.url()).pathname;
    const headers = {
      "Access-Control-Allow-Origin": req.headers().origin,
      "Access-Control-Allow-Credentials": "true",
      "Access-Control-Allow-Headers": "content-type,x-crmf-request",
      "Access-Control-Allow-Methods": "GET,POST",
      "Cache-Control": "no-store",
    };
    if (req.method() === "OPTIONS")
      return route.fulfill({ status: 204, headers });
    expect(req.url()).not.toContain(proof);
    if (path === "/v1/hq/me")
      return route.fulfill({
        headers,
        json: {
          user_id: id,
          realm: "platform",
          store_ids: [],
          grants: [{ role: "platform_admin" }],
        },
      });
    if (path === "/v1/hq/tenants")
      return route.fulfill({
        headers,
        json: {
          items: [
            {
              id,
              slug: "synthetic",
              legal_name: "Rede sintética",
              cnpj: "",
              plan_id: id,
              plan_name: "Plano sintético",
              status: "trial",
              provision_status: "ready",
              schema_version: 2,
              generation: 1,
            },
          ],
        },
      });
    if (path.endsWith("/first-admin")) {
      if (req.method() === "GET")
        return route.fulfill({
          headers,
          json: { state: revision ? "pending" : "not_issued", revision },
        });
      expect(req.headers()["x-crmf-request"]).toBe("1");
      expect(req.postDataJSON()).toEqual({
        name: "Destinatário sintético",
        email: "recipient@example.test",
        expected_revision: 0,
      });
      issued++;
      revision++;
      return route.fulfill({
        status: 201,
        headers,
        json: {
          token: proof,
          revision,
          expires_at: new Date(Date.now() + 7200000).toISOString(),
        },
      });
    }
    if (path === "/v1/auth/first-admin/accept") {
      expect(req.method()).toBe("POST");
      expect(req.headers()["x-crmf-request"]).toBe("1");
      expect(req.postDataJSON()).toEqual({
        token: proof,
        new_password: "Synthetic recipient password! 2026",
      });
      accepted++;
      return route.fulfill({ status: 204, headers });
    }
    if (path === "/v1/me")
      return route.fulfill({ status: 401, headers, json: {} });
    throw new Error("Unexpected endpoint in isolated first-admin browser flow");
  });
  await page.goto(root + "/tenants/synthetic?aba=usuarios");
  await page.getByLabel("Nome do destinatário").fill("Destinatário sintético");
  await page.getByLabel("E-mail de login").fill("recipient@example.test");
  await page.getByLabel(/Confirmei a identidade/).check();
  await page
    .getByRole("button", { name: "Emitir primeiro acesso", exact: true })
    .click();
  await expect(page.getByLabel("Link privado de uso único")).toHaveValue(
    "http://localhost:5174/login/convite#token=" + proof,
  );
  expect(issued).toBe(1);
  await page.setViewportSize({ width: 320, height: 850 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.getByRole("button", { name: "Apagar prova desta tela" }).click();
  await expect(page.getByLabel("Link privado de uso único")).toHaveCount(0);
  const recipient = await context.newPage();
  await recipient.setViewportSize({ width: 320, height: 850 });
  await recipient.goto("http://localhost:5178/login/convite#token=" + proof);
  await expect(
    recipient.getByRole("heading", {
      name: "Definir senha do primeiro acesso",
    }),
  ).toBeVisible();
  expect(recipient.url()).toBe("http://localhost:5178/login/convite");
  await recipient
    .getByLabel("Nova senha", { exact: true })
    .fill("Synthetic recipient password! 2026");
  await recipient
    .getByLabel("Confirmar nova senha", { exact: true })
    .fill("Synthetic recipient password! 2026");
  await recipient
    .getByRole("button", { name: "Ativar meu acesso", exact: true })
    .click();
  await expect(
    recipient.getByRole("heading", { name: "Acesso ativado" }),
  ).toBeVisible();
  expect(accepted).toBe(1);
  expect(
    await recipient.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  for (const browser of [page, recipient]) {
    expect(
      await browser.evaluate(() =>
        Object.values(localStorage).some(
          (value) =>
            value.includes("AAAA") || value.includes("recipient@example.test"),
        ),
      ),
    ).toBe(false);
    expect(await browser.evaluate(() => sessionStorage.length)).toBe(0);
  }
  expect(await context.cookies()).toEqual([]);
});
