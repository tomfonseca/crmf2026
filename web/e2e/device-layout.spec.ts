import { test, expect, type Locator } from "@playwright/test";
import {
  deviceOrigin,
  deviceTime,
  installDeviceFixture,
  storeId,
} from "./device-fixture";

const evidence = process.env.F10F_EVIDENCE_DIR ?? "test-results/f10f";
async function box(locator: Locator) {
  await expect(locator).toBeVisible();
  const value = await locator.boundingBox();
  expect(value).not.toBeNull();
  return value!;
}
for (const width of [1440, 1920, 2560, 390])
  for (const theme of ["light", "dark"]) {
    test(`F10F device layout ${width}px ${theme}`, async ({ page }) => {
      await page.setViewportSize({ width, height: 1069 });
      await page.clock.install({ time: deviceTime });
      await page.addInitScript(
        (theme) => localStorage.setItem("crmf.auth.theme", theme),
        theme,
      );
      const errors: string[] = [];
      page.on("pageerror", (e) => errors.push(e.message));
      const model = await installDeviceFixture(page, {
        active: true,
        agentVersion: "0.4.4",
      });
      const id = "00000000-0000-7000-8000-000000000005",
        at = deviceTime.toISOString();
      model.batches[id] = {
        id,
        type: "history",
        window_from: "2026-08-09",
        window_to: "2026-08-09",
        day: "2026-08-09",
        created_at: at,
        rows: 12800,
        status: "rejected",
        reason: "checksum_mismatch",
        events_truncated: false,
        events: [
          {
            at,
            stage: "cold",
            outcome: "rejected",
            reason: "checksum_mismatch",
            scope: "generation",
            ms: 0,
          },
        ],
      };
      model.sync = {
        sync_state: "initial",
        cycles: "paapaapaapaapaapaapaapaapaapaarpfapaapaap".slice(0, 40),
        history: { months_done: 7, months_target: 12, percent: 62 },
        erp_last_read_at: at,
        hour_check: { state: "ok", hour: "2026-12-01T11:00:00Z" },
        history_days: Array.from({ length: 40 }, (_, i) => ({
          day: new Date(Date.UTC(2026, 6, 2 + i)).toISOString().slice(0, 10),
          result:
            i === 39
              ? "pending"
              : i === 38
                ? "failed"
                : i < 3
                  ? "missing"
                  : "applied",
          ...(i < 3
            ? {}
            : { at: i === 39 ? at : "2026-12-01T11:59:00Z", rows: 12800 }),
          ...(i === 38 ? { reason: "checksum_mismatch" } : {}),
        })),
        batches: [
          {
            id,
            type: "history",
            window_from: "2026-08-09",
            window_to: "2026-08-09",
            received_at: at,
            rows: 12800,
            status: "rejected",
          },
        ],
      };
      await page.goto(
        `${deviceOrigin}/stores/${storeId}/devices/00000000-0000-7000-8000-000000000002`,
      );
      const detail = page.locator(".device-detail"),
        column = detail.locator(".device-sync-column");
      const syncCard = column.locator(":scope > .networks-card").first();
      const batches = column.locator(":scope > .networks-card").last();
      await expect(
        page.getByRole("button", { name: "Trocar servidor", exact: true }),
      ).toBeVisible();
      await expect(
        detail.locator(".sync-track").first().getByRole("button"),
      ).toHaveCount(40);
      await expect(detail.getByText("0.4.4", { exact: true })).toBeVisible();
      await expect(
        detail.getByText("Histórico em andamento", { exact: true }),
      ).toBeVisible();
      await detail.getByText("Dados operacionais", { exact: true }).click();
      await page.screenshot({
        path: `${evidence}/092-${width}-${theme}.png`,
        fullPage: true,
      });
      await page.locator(".sync-batch-link").first().click();
      await expect(page.getByRole("dialog")).toContainText(
        "Conferência do dia não bateu",
      );
      const dialog = await box(page.getByRole("dialog"));
      expect.soft(dialog.width).toBe(width === 390 ? 390 : 440);
      expect.soft(dialog.x).toBe(width - dialog.width);
      expect.soft(dialog.x).toBeGreaterThanOrEqual(0);
      expect.soft(dialog.x + dialog.width).toBeLessThanOrEqual(width);
      expect
        .soft(
          await page
            .getByRole("dialog")
            .evaluate((el) => el.scrollWidth - el.clientWidth),
        )
        .toBe(0);
      await page.screenshot({ path: `${evidence}/098-${width}-${theme}.png` });
      await page.keyboard.press("Escape");

      const card = await box(syncCard),
        tableCard = await box(batches),
        heading = await box(detail.locator(":scope > .plans-heading"));
      const sidebar = await box(detail.locator(".device-detail-sidebar")),
        grid = await box(detail.locator(".device-store-grid"));
      if (width >= 1440) {
        expect.soft(sidebar.x).toBeGreaterThanOrEqual(card.x + card.width);
        expect.soft(Math.abs(sidebar.y - card.y)).toBeLessThanOrEqual(1);
        expect
          .soft(Math.abs(card.width / sidebar.width - 2))
          .toBeLessThan(0.01);
        expect
          .soft(Math.abs(sidebar.x + sidebar.width - grid.x - grid.width))
          .toBeLessThanOrEqual(1);
        const values = detail.locator(".device-sync-values > div");
        await expect(values).toHaveCount(8);
        const cells = await Promise.all(
          Array.from({ length: 8 }, (_, i) => box(values.nth(i))),
        );
        for (let i = 0; i < 8; i++) {
          expect.soft(cells[i].x).toBeGreaterThanOrEqual(card.x);
          expect
            .soft(cells[i].x + cells[i].width)
            .toBeLessThanOrEqual(card.x + card.width);
          expect
            .soft(cells[i].y + cells[i].height)
            .toBeLessThanOrEqual(card.y + card.height);
          expect.soft(cells[i].y).toBe(cells[i < 4 ? 0 : 4].y);
          if (i > 0 && i !== 4)
            expect.soft(cells[i].x).toBeGreaterThan(cells[i - 1].x);
        }
        expect.soft(cells[4].y).toBeGreaterThan(cells[0].y);
      } else {
        expect
          .soft(sidebar.y)
          .toBeGreaterThanOrEqual(tableCard.y + tableCard.height);
        expect.soft(Math.abs(sidebar.x - card.x)).toBeLessThanOrEqual(1);
        expect
          .soft(Math.abs(sidebar.width - card.width))
          .toBeLessThanOrEqual(1);
      }
      await expect(
        detail.locator(".device-detail-sidebar .networks-card > header h2"),
      ).toHaveText(["Origem no ERP", "Máquina", "Histórico da loja"]);
      const available = await page.locator(".qg-content").evaluate((el) => {
        const style = getComputedStyle(el);
        return (
          el.clientWidth -
          parseFloat(style.paddingLeft) -
          parseFloat(style.paddingRight)
        );
      });
      expect.soft(Math.abs(grid.width - available)).toBeLessThanOrEqual(1);
      expect.soft(Math.abs(heading.x - card.x)).toBeLessThanOrEqual(1);
      expect.soft(Math.abs(heading.width - grid.width)).toBeLessThanOrEqual(1);
      expect.soft(Math.abs(tableCard.x - card.x)).toBeLessThanOrEqual(1);
      expect
        .soft(Math.abs(tableCard.width - card.width))
        .toBeLessThanOrEqual(1);
      const actions = await box(
        detail.locator(".plans-heading .pairing-actions"),
      );
      expect
        .soft(Math.abs(actions.x + actions.width - grid.x - grid.width))
        .toBeLessThanOrEqual(1);
      const assertTracks = async () => {
        for (let i = 0; i < 2; i++) {
          const track = detail.locator(".sync-track").nth(i),
            rect = await box(track);
          const axis = await box(detail.locator(".sync-track-axis").nth(i));
          const first = await box(track.getByRole("button").first()),
            last = await box(track.getByRole("button").last());
          expect.soft(rect.width / card.width).toBeGreaterThanOrEqual(0.9);
          expect.soft(Math.abs(first.x - rect.x)).toBeLessThanOrEqual(1);
          expect
            .soft(Math.abs(last.x + last.width - rect.x - rect.width))
            .toBeLessThanOrEqual(1);
          expect.soft(Math.abs(axis.x - rect.x)).toBeLessThanOrEqual(1);
          expect
            .soft(Math.abs(axis.x + axis.width - rect.x - rect.width))
            .toBeLessThanOrEqual(1);
          // Flexible blocks must also keep touch/keyboard tooltips inside the track.
          const buttons = track.getByRole("button"),
            count = await buttons.count();
          for (const index of [0, Math.floor(count / 2), count - 1]) {
            await buttons.nth(index).focus();
            // Hover and keyboard focus can expose different tooltips at once.
            const tip = await box(
              buttons.nth(index).locator("..").getByRole("tooltip"),
            );
            expect.soft(tip.x).toBeGreaterThanOrEqual(rect.x - 1);
            expect
              .soft(tip.x + tip.width)
              .toBeLessThanOrEqual(rect.x + rect.width + 1);
            await page.keyboard.press("Escape");
          }
        }
      };
      await assertTracks();
      const legend = await box(detail.locator(".device-cycle-legend")),
        help = await box(detail.locator(".sync-help")),
        currentCard = await box(syncCard);
      expect
        .soft(Math.max(0, help.y - legend.y - legend.height))
        .toBeLessThanOrEqual(16);
      expect
        .soft(help.y + help.height)
        .toBeLessThanOrEqual(currentCard.y + currentCard.height);
      expect
        .soft(await page.evaluate(() => document.documentElement.scrollWidth))
        .toBeLessThanOrEqual(width);
      // A short heartbeat must expand its actual blocks, not leave 36 empty grid cells.
      model.sync.cycles = "aprf";
      await page.reload();
      await expect(
        detail.locator(".sync-track").first().getByRole("button"),
      ).toHaveCount(4);
      await assertTracks();
      expect
        .soft(await page.evaluate(() => document.documentElement.scrollWidth))
        .toBeLessThanOrEqual(width);
      expect(model.unexpected).toEqual([]);
      expect(model.writes).toEqual([]);
      expect(errors).toEqual([]);
    });
  }
