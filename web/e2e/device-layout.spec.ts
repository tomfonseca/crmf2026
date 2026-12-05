import { test, expect, type Locator } from "@playwright/test";
import {
  deviceOrigin,
  deviceTime,
  installDeviceFixture,
  storeId,
} from "./device-fixture";

const evidence = process.env.F10E_EVIDENCE_DIR ?? "test-results/f10e";
async function box(locator: Locator) {
  await expect(locator).toBeVisible();
  const value = await locator.boundingBox();
  expect(value).not.toBeNull();
  return value!;
}
for (const width of [1440, 1920, 2560, 390])
  for (const theme of ["light", "dark"]) {
    test(`F10E device layout ${width}px ${theme}`, async ({ page }) => {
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
        agentVersion: "0.4.3",
      });
      const id = "00000000-0000-7000-8000-000000000005",
        at = deviceTime.toISOString();
      model.batches[id] = {
        id,
        type: "history",
        window_from: "2026-08-10",
        window_to: "2026-08-10",
        day: "2026-08-10",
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
        history_days: Array.from({ length: 40 }, (_, i) => ({
          day: new Date(Date.UTC(2026, 6, 2 + i)).toISOString().slice(0, 10),
          result: i === 39 ? "failed" : i < 3 ? "missing" : "applied",
          ...(i < 3 ? {} : { at, rows: 12800 }),
          ...(i === 39 ? { reason: "checksum_mismatch" } : {}),
        })),
        batches: [
          {
            id,
            type: "history",
            window_from: "2026-08-10",
            window_to: "2026-08-10",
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
      await page.screenshot({ path: `${evidence}/092-${width}-${theme}.png` });
      await page.locator(".sync-batch-link").first().click();
      await expect(page.getByRole("dialog")).toContainText(
        "Conferência do dia não bateu",
      );
      const dialog = await box(page.getByRole("dialog"));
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
      expect.soft(card.width).toBeLessThanOrEqual(1101);
      const available = await page.locator(".qg-content").evaluate((el) => {
        const style = getComputedStyle(el);
        return (
          el.clientWidth -
          parseFloat(style.paddingLeft) -
          parseFloat(style.paddingRight)
        );
      });
      expect
        .soft(Math.abs(card.width - Math.min(available, 1100)))
        .toBeLessThanOrEqual(1);
      expect.soft(Math.abs(heading.x - card.x)).toBeLessThanOrEqual(1);
      expect.soft(Math.abs(heading.width - card.width)).toBeLessThanOrEqual(1);
      expect.soft(Math.abs(tableCard.x - card.x)).toBeLessThanOrEqual(1);
      expect
        .soft(Math.abs(tableCard.width - card.width))
        .toBeLessThanOrEqual(1);
      const actions = await box(
        detail.locator(".plans-heading .pairing-actions"),
      );
      expect
        .soft(Math.abs(actions.x + actions.width - card.x - card.width))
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
            const tip = await box(page.getByRole("tooltip"));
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
        help = await box(detail.locator(".sync-help"));
      expect
        .soft(Math.max(0, help.y - legend.y - legend.height))
        .toBeLessThanOrEqual(16);
      expect
        .soft(help.y + help.height)
        .toBeLessThanOrEqual(card.y + card.height);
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
