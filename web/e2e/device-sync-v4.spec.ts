import { test, expect } from "@playwright/test";
import { deviceOrigin, installDeviceFixture, storeId } from "./device-fixture";
import type { AppComponents } from "../packages/api-client/src/index";

// Lab shape only: no ERP payload or production identities. v4 cycles, central
// cold-generation receipts (including old nullable metadata), no v5 telemetry.
const now = new Date("2026-12-05T12:00:00Z");
const evidence = process.env.F10D_EVIDENCE_DIR ?? "test-results/f10d";
for (const width of [1440, 390])
  for (const theme of ["light", "dark"]) {
    test(`F10D v4 central cold history ${width}px ${theme}`, async ({
      page,
    }) => {
      await page.setViewportSize({ width, height: width === 390 ? 900 : 1069 });
      await page.clock.install({ time: now });
      await page.addInitScript(
        (theme) => localStorage.setItem("crmf.auth.theme", theme),
        theme,
      );
      const errors: string[] = [];
      page.on("pageerror", (e) => errors.push(e.message));
      const model = await installDeviceFixture(page, {
        active: true,
        support: true,
        agentVersion: "0.4.3",
        sourceStore: 4,
        observedAt: now.toISOString(),
      });
      const at = now.toISOString();
      const ids = [5, 6, 7, 8].map(
        (n) => `00000000-0000-7000-8000-${String(n).padStart(12, "0")}`,
      );
      const base: AppComponents["schemas"]["DeviceBatchDetail"] = {
        id: ids[0],
        type: "history",
        day: "2026-08-03",
        window_from: "2026-08-03",
        window_to: "2026-08-03",
        rows: 12800,
        created_at: at,
        applied_at: at,
        status: "applied",
        generation: storeId,
        part: 1,
        parts: 2,
        events_truncated: false,
        events: [
          {
            at,
            stage: "cold",
            outcome: "applied",
            reason: "applied",
            ms: 0,
            scope: "generation",
          },
        ],
      };
      model.batches = {
        [ids[0]]: base,
        [ids[1]]: {
          ...base,
          id: ids[1],
          day: "2026-08-10",
          window_from: "2026-08-10",
          window_to: "2026-08-10",
          status: "rejected",
          applied_at: undefined,
          reason: "day_still_hot",
          events: [
            {
              at,
              stage: "cold",
              outcome: "rejected",
              reason: "day_still_hot",
              ms: 0,
              scope: "generation",
            },
          ],
        },
        [ids[2]]: {
          ...base,
          id: ids[2],
          type: "initial",
          day: "2026-08-04",
          window_from: "2026-08-04",
          window_to: "2026-08-04",
          created_at: "2026-08-05T12:00:00Z",
          applied_at: "2026-08-05T12:00:00Z",
          events: [
            {
              at: "2026-08-05T12:00:00Z",
              stage: "cold",
              outcome: "applied",
              reason: "applied",
              ms: 0,
              scope: "generation",
            },
          ],
        },
        [ids[3]]: {
          ...base,
          id: ids[3],
          type: "delta",
          generation: undefined,
          part: undefined,
          parts: undefined,
          day: "2026-08-09",
          window_from: "2026-08-09",
          window_to: "2026-08-09",
          created_at: "2026-08-09T12:00:00Z",
          received_at: "2026-08-09T12:00:00Z",
          applied_at: "2026-08-09T12:00:00Z",
          events: [
            {
              at: "2026-08-09T12:00:00Z",
              stage: "complete",
              outcome: "ok",
              reason: "ok",
              ms: 12,
              scope: "batch",
            },
          ],
        },
      };
      model.sync = {
        sync_state: "initial",
        last_cycle_at: at,
        next_cycle_at: new Date(now.getTime() + 30_000).toISOString(),
        cycles: "paapaapaapaapaapaapaapaapaapaarpfapaapaap".slice(0, 40),
        cycle_log: undefined,
        failures: undefined,
        history: { months_done: 7, months_target: 12, percent: 62 },
        history_days: Array.from({ length: 40 }, (_, i) => {
          const day = new Date(Date.UTC(2026, 6, 2 + i))
            .toISOString()
            .slice(0, 10);
          return i < 4
            ? { day, result: "missing" }
            : i === 39
              ? {
                  day,
                  result: "failed",
                  at,
                  rows: 12800,
                  reason: "day_still_hot",
                }
              : i === 7
                ? { day, result: "empty", at, rows: 0 }
                : { day, result: "applied", at, rows: 12800 };
        }),
        batches: ids.map((id) => ({
          id,
          type: model.batches[id].type,
          received_at:
            model.batches[id].received_at ?? model.batches[id].created_at,
          window_from: model.batches[id].window_from,
          window_to: model.batches[id].window_to,
          rows: model.batches[id].rows,
          status:
            model.batches[id].status === "rejected" ? "rejected" : "applied",
        })),
      };
      await page.goto(
        `${deviceOrigin}/stores/${storeId}/devices/00000000-0000-7000-8000-000000000002`,
      );
      await expect(page.getByText("0.4.3", { exact: true })).toBeVisible();
      await expect(
        page.locator(".sync-track").first().getByRole("button"),
      ).toHaveCount(40);
      await expect(
        page.locator(".sync-track").nth(1).getByRole("button"),
      ).toHaveCount(40);
      const daily = page.locator(".sync-track").first();
      const color = (selector: string) =>
        daily
          .locator(selector)
          .first()
          .evaluate((el) => getComputedStyle(el).backgroundColor);
      expect(await color(".cycle-p")).not.toBe(await color(".cycle-a"));
      expect(await color(".cycle-f")).not.toBe(await color(".cycle-a"));
      expect(
        await page.evaluate(() => document.documentElement.scrollWidth),
      ).toBeLessThanOrEqual(width);
      await expect(
        page.getByText("Histórico com erro", { exact: true }),
      ).toBeVisible();
      await page.screenshot({
        path: `${evidence}/092-v4-${width}-${theme}.png`,
      });
      await page
        .getByRole("button", {
          name: "Ciclo 1: OK / lote aplicado",
          exact: true,
        })
        .focus();
      await expect(page.getByRole("tooltip")).toContainText(
        "Horário não informado",
      );
      await expect(page.getByRole("tooltip")).toContainText(
        "Duração não informada",
      );
      await page.keyboard.press("Escape");
      for (const index of [1, 0, 2, 3]) {
        await page.locator(".sync-batch-link").nth(index).click();
        const dialog = page.getByRole("dialog");
        await expect(
          dialog.getByRole("heading", { name: "Resumo" }),
        ).toBeVisible();
        await expect(
          dialog.getByText("Não foi possível carregar o lote"),
        ).toHaveCount(0);
        if (index === 1) {
          await expect(dialog).toContainText("Dia ainda em atualização");
          await page.screenshot({
            path: `${evidence}/${width === 390 ? "106" : "098"}-v4-${width}-${theme}.png`,
          });
        }
        await page.keyboard.press("Escape");
        await expect(dialog).toHaveCount(0);
      }
      // The central hot receipt remains usable even with an empty v4 strip.
      model.sync.cycles = "";
      await page.reload();
      const received = page.getByRole("button", {
        name: "Lote 1: OK / lote aplicado",
        exact: true,
      });
      await expect(received).toBeVisible();
      await received.click();
      await expect(page.getByRole("dialog")).toContainText("Incremental");
      await page.keyboard.press("Escape");
      expect(model.unexpected).toEqual([]);
      expect(model.writes).toEqual([]);
      expect(errors).toEqual([]);
    });
  }
