import { expect, test } from "@playwright/test";
import {
  deviceName,
  deviceOrigin as origin,
  deviceTime,
  installDeviceFixture,
  pairingCode,
  store,
  storeId,
} from "./device-fixture";

for (const width of [1440, 360])
  test(`network devices register, cancel, pair and open detail at ${width}px`, async ({
    page,
    context,
  }) => {
    await page.setViewportSize({ width, height: 1000 });
    await page.clock.install({ time: deviceTime });
    await context.grantPermissions(["clipboard-read", "clipboard-write"], {
      origin,
    });
    const errors: string[] = [];
    page.on("pageerror", (error) => errors.push(error.message));
    const model = await installDeviceFixture(page);
    await page.goto(origin + "/devices");
    await expect(
      page.getByRole("heading", {
        level: 1,
        name: "Dispositivos",
        exact: true,
      }),
    ).toBeVisible();
    const row = page.getByRole("row").filter({ hasText: store.name });
    await expect(row).toContainText("Sem dispositivo");

    async function register(first: boolean) {
      if (first)
        await page
          .getByRole("button", { name: "+ Novo dispositivo", exact: true })
          .click();
      else
        await row.getByRole("link", { name: "Cadastrar", exact: true }).click();
      await expect(page).toHaveURL(/\/devices\/new\?/);
      if (first) {
        const picker = page.getByRole("combobox", {
          name: "Buscar loja por nome ou código",
        });
        await picker.focus();
        await page
          .getByRole("option", { name: /Loja sintética.*Sem dispositivo/ })
          .click();
      }
      await expect(
        page.getByRole("heading", {
          name: "Passo 1 · Loja e filial",
          exact: true,
        }),
      ).toBeVisible();
      await expect(
        page.locator('.device-wizard-steps [aria-current="step"]'),
      ).toHaveText("1Loja e filial");
      const name = page.getByRole("textbox", { name: "Nome do dispositivo" });
      await expect(name).toHaveValue(`Servidor da loja ${store.name}`);
      await name.fill(deviceName);
      const source = page.getByRole("textbox", { name: "Filial no ERP" });
      if (first) {
        await expect(
          page.getByRole("button", { name: "Continuar", exact: true }),
        ).toBeDisabled();
        await source.fill("12");
      } else {
        await expect(source).toBeDisabled();
        await expect(source).toHaveValue("12");
      }
      await page
        .getByRole("button", { name: "Continuar", exact: true })
        .click();
      await expect(
        page.locator('.device-wizard-steps [aria-current="step"]'),
      ).toHaveText("2Código de pareamento");
      await expect(page.locator(".device-pairing-code")).toHaveText(
        "Kq7X m2Dp",
      );
      await expect(page.getByText(/Válido até 04\/12\/2026/)).toBeVisible();
      await expect(
        page.getByRole("heading", { name: "Instruções de instalação" }),
      ).toBeVisible();
      await expect(
        page
          .getByRole("status")
          .filter({ hasText: "Aguardando o agente parear" }),
      ).toBeVisible();
      await page
        .getByRole("button", { name: "Copiar código", exact: true })
        .click();
      await expect(
        page.getByRole("button", { name: "Código copiado", exact: true }),
      ).toBeVisible();
      expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(
        pairingCode,
      );
      await expect
        .poll(() =>
          page.evaluate(
            () => document.documentElement.scrollWidth <= innerWidth,
          ),
        )
        .toBe(true);
    }

    await register(true);
    await page.screenshot({
      path: `test-results/device-code-${width}.png`,
      fullPage: true,
    });
    await page
      .getByRole("button", { name: "Cancelar cadastro", exact: true })
      .click();
    // Opening the confirmation must not cancel or invalidate only the code.
    expect(model.writes.filter((r) => r.startsWith("DELETE"))).toHaveLength(0);
    await page
      .getByRole("button", { name: "Confirmar cancelamento", exact: true })
      .click();
    await expect(page).toHaveURL(origin + "/devices");
    await expect(row).toContainText("Sem dispositivo");
    await expect(page.locator(".device-pairing-code")).toHaveCount(0);
    expect(model.writes.filter((r) => r.startsWith("DELETE"))).toHaveLength(1);

    await register(false);
    model.pair(); // Synthetic agent pairs; the UI must learn this from polling.
    await page.clock.fastForward(15_000);
    await expect(
      page.getByRole("heading", { name: "Pareado", exact: true }),
    ).toBeVisible();
    await expect(
      page.locator('.device-wizard-steps [aria-current="step"]'),
    ).toHaveText("3Primeira sincronização");
    await expect(
      page.getByText("Primeiro lote aplicado confirmado pela central."),
    ).toBeVisible();
    await expect(page.locator(".device-pairing-code")).toHaveCount(0);
    await page
      .getByRole("button", { name: "Ver dispositivo", exact: true })
      .click();
    await expect(page).toHaveURL(
      new RegExp(`/devices/${storeId}/00000000-0000-7000-8000-000000000003$`),
    );
    await expect(
      page.getByRole("heading", { level: 1, name: deviceName, exact: true }),
    ).toBeVisible();
    await expect(
      page.getByRole("heading", { name: "Sincronização", exact: true }),
    ).toBeVisible();
    await expect(page.getByText("1.4.2", { exact: true })).toBeVisible();
    await expect(page.getByText(/Disco do spool: C:/)).toBeVisible();
    await expect(
      page.getByText("Somente leitura", { exact: true }),
    ).toHaveCount(0);
    await expect(page.getByText("Tipo de banco", { exact: true })).toHaveCount(
      0,
    );
    await expect(
      page.getByRole("columnheader", { name: "Período", exact: true }),
    ).toBeVisible();
    await expect(
      page.getByRole("columnheader", { name: /Resumo/ }),
    ).toHaveCount(0);
    await expect
      .poll(() =>
        page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
      )
      .toBe(true);
    await page.screenshot({
      path: `test-results/device-detail-${width}.png`,
      fullPage: true,
    });
    expect(model.writes.map((r) => r.split(" ")[0])).toEqual([
      "POST",
      "DELETE",
      "POST",
    ]);
    expect(model.requests).toContain(
      `GET /v1/hq/stores/${storeId}/devices/00000000-0000-7000-8000-000000000003/sync`,
    );
    expect(model.unexpected).toEqual([]);
    expect(errors).toEqual([]);
  });
