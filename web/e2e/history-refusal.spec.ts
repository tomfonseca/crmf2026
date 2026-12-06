import { test, expect } from "@playwright/test";
import { deviceOrigin, installDeviceFixture, storeId } from "./device-fixture";

for (const width of [1440, 1920, 2560, 390])
  for (const theme of ["light", "dark"]) {
    test(`H1 refusal preserves F10F layout ${width}px ${theme}`, async ({
      page,
    }) => {
      await page.setViewportSize({ width, height: 1069 });
      await page.addInitScript(
        (theme) => localStorage.setItem("crmf.auth.theme", theme),
        theme,
      );
      const errors: string[] = [];
      page.on("pageerror", (e) => errors.push(e.message));
      const model = await installDeviceFixture(page, {
        active: true,
        support: true,
      });
      const id = "00000000-0000-7000-8000-000000000099";
      const at = "2026-12-05T12:00:00Z";
      model.sync = {
        ...model.sync,
        sync_state: "initial",
        inspection_count: 0,
        batches: [],
        history: { months_done: 3, months_target: 6, percent: 50 },
        history_oldest_day: "2026-08-02",
        history_last_error: {
          day: "2026-08-03",
          batch_id: id,
          at,
          reason: "invalid",
        },
        history_days: [{ day: "2026-12-03", result: "applied", at, rows: 1 }],
      };
      model.batches = {
        [id]: {
          id,
          type: "history",
          day: "2026-08-03",
          window_from: "2026-08-03",
          window_to: "2026-08-03",
          rows: 2,
          created_at: at,
          status: "rejected",
          reason: "invalid",
          validation: {
            code: "canonical_int32",
            field: "produto_id",
            part: 1,
            row: 2,
          },
          events_truncated: false,
          events: [],
        },
      };
      await page.goto(
        `${deviceOrigin}/stores/${storeId}/devices/00000000-0000-7000-8000-000000000002`,
      );
      await expect(
        page.getByText("Último dia tratado: 02/08/2026", { exact: true }),
      ).toBeVisible();
      const detail = page.locator(".device-detail");
      const column = detail.locator(".device-sync-column");
      const syncCard = column.locator(":scope > .networks-card").first();
      const card = (await syncCard.boundingBox())!;
      const heading = (await detail
        .locator(":scope > .plans-heading")
        .boundingBox())!;
      const grid = (await detail.locator(".device-store-grid").boundingBox())!;
      const sidebar = (await detail
        .locator(".device-detail-sidebar")
        .boundingBox())!;
      expect(Math.abs(heading.x - card.x)).toBeLessThanOrEqual(1);
      expect(Math.abs(heading.width - grid.width)).toBeLessThanOrEqual(1);
      if (width >= 1440) {
        expect(sidebar.x).toBeGreaterThanOrEqual(card.x + card.width);
        expect(Math.abs(card.width / sidebar.width - 2)).toBeLessThan(0.01);
      } else {
        expect(sidebar.y).toBeGreaterThanOrEqual(card.y + card.height);
        expect(Math.abs(sidebar.width - card.width)).toBeLessThanOrEqual(1);
      }
      const track = detail.locator(".sync-track").last();
      const rect = (await track.boundingBox())!;
      expect(rect.width / card.width).toBeGreaterThanOrEqual(0.9);
      await track.getByRole("button").focus();
      const tip = (await page.getByRole("tooltip").boundingBox())!;
      expect(tip.x).toBeGreaterThanOrEqual(rect.x - 1);
      expect(tip.x + tip.width).toBeLessThanOrEqual(rect.x + rect.width + 1);
      await page.keyboard.press("Escape");
      expect(
        await page.evaluate(() => document.documentElement.scrollWidth),
      ).toBeLessThanOrEqual(width);
      await page
        .getByRole("button", {
          name: "Último erro: 03/08/2026 · Dados inválidos",
        })
        .click();
      const dialog = page.getByRole("dialog");
      await expect(dialog).toContainText(
        "canonical_int32 · campo produto_id · parte 1 · linha 2",
      );
      const panel = (await dialog.boundingBox())!;
      expect(panel.x).toBeGreaterThanOrEqual(0);
      expect(panel.x + panel.width).toBeLessThanOrEqual(width);
      expect(
        await dialog.evaluate((el) => el.scrollWidth - el.clientWidth),
      ).toBe(0);
      expect(model.unexpected).toEqual([]);
      expect(model.writes).toEqual([]);
      expect(errors).toEqual([]);
    });
  }
