import { test, expect } from "@playwright/test";
import {
  deviceOrigin,
  deviceTime,
  installDeviceFixture,
  storeId,
} from "./device-fixture";
import type { AppComponents } from "../packages/api-client/src/index";
const at = deviceTime.toISOString();
const ids = [5, 6, 7].map(
  (n) => `00000000-0000-7000-8000-${String(n).padStart(12, "0")}`,
);
const evidence = process.env.F10C_EVIDENCE_DIR ?? "test-results/f10c";
for (const width of [1440, 390])
  test(`F10C tracks, tooltips, batch panels and errors at ${width}px`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: width === 390 ? 900 : 1069 });
    await page.clock.install({ time: deviceTime });
    const errors: string[] = [];
    page.on("pageerror", (e) => errors.push(e.message));
    const model = await installDeviceFixture(page, {
      active: true,
      support: true,
    });
    const base: AppComponents["schemas"]["DeviceBatchDetail"] = {
      id: ids[0],
      type: "delta",
      window_from: "2026-12-01",
      window_to: "2026-12-01",
      day: "2026-12-01",
      rows: 12,
      created_at: at,
      received_at: at,
      applied_at: at,
      status: "applied",
      events_truncated: false,
      events: [
        {
          at,
          stage: "reserve",
          outcome: "ok",
          reason: "ok",
          ms: 200,
          scope: "batch",
        },
        {
          at,
          stage: "complete",
          outcome: "ok",
          reason: "ok",
          ms: 600,
          scope: "batch",
        },
      ],
    };
    model.batches = {
      [ids[0]]: base,
      [ids[1]]: {
        ...base,
        id: ids[1],
        status: "rejected",
        applied_at: undefined,
        reason: "checksum_mismatch",
        events: [
          {
            at,
            stage: "cold",
            outcome: "rejected",
            reason: "checksum_mismatch",
            ms: 0,
            scope: "generation",
          },
        ],
        events_truncated: true,
      },
      [ids[2]]: {
        ...base,
        id: ids[2],
        type: "history",
        generation: storeId,
        part: 3,
        parts: 4,
        rows: 12800,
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
      },
    };
    const cycles = "paapaapaapaapaapaapaapaapaapaarpfapaapaap".slice(0, 40);
    model.sync = {
      cycles,
      cycle_log: [...cycles].map((result, i) => ({
        at: new Date(deviceTime.getTime() - (39 - i) * 60000).toISOString(),
        ms: 1200,
        result: result as "a" | "p" | "r" | "f",
      })),
      history: { months_done: 7, months_target: 12, percent: 62 },
      history_days: Array.from({ length: 40 }, (_, i) => ({
        day: new Date(Date.UTC(2026, 9, 23 + i)).toISOString().slice(0, 10),
        at: new Date(deviceTime.getTime() - (39 - i) * 60000).toISOString(),
        rows: i < 3 ? 0 : 12,
        result:
          i < 3
            ? "empty"
            : i === 34
              ? "failed"
              : i === 39
                ? "pending"
                : "applied",
      })),
      batches: ids.map((id) => ({
        id,
        received_at: at,
        type: model.batches[id].type,
        window_from: "2026-12-01",
        window_to: "2026-12-01",
        rows: model.batches[id].rows,
        summary:
          id === ids[0]
            ? { new_sales: 12, cancellations: 1, adjusted: 0 }
            : undefined,
        status: id === ids[1] ? "rejected" : "applied",
      })),
    };
    const failAt = model.sync.cycle_log![cycles.indexOf("f")].at;
    model.sync.failures = [
      { at: failAt, track: "hot", stage: "ciclo", reason: "timeout" },
      {
        at: failAt,
        track: "cold",
        stage: "cold_receipt",
        reason: "checksum_mismatch",
        day: model.sync.history_days![34].day,
      },
    ];
    await page.goto(
      `${deviceOrigin}/stores/${storeId}/devices/00000000-0000-7000-8000-000000000002`,
    );
    await expect(
      page.getByText("Histórico em andamento", { exact: true }),
    ).toBeVisible();
    const shot = async (name: string) => {
      await page.screenshot({ path: `${evidence}/${name}-${width}.png` });
    };
    await expect(page.locator(".sync-batch-link").first()).toContainText(
      "01/12/2026",
    );
    await expect(page.locator(".sync-batch-link").first()).toContainText(
      "09:00",
    );
    await expect(page.locator(".sync-batch-row").first()).toContainText(
      "12 vendas · 1 cancelamento",
    );
    await expect(page.locator(".sync-batch-link").nth(2)).toContainText(
      "01/12/2026",
    );
    await shot("tracks");
    const ok = page.getByRole("button", {
      name: "Ciclo 1: OK / lote aplicado",
      exact: true,
    });
    await expect(ok).toHaveCSS("background-color", "rgb(26, 122, 44)");
    await expect(ok).toHaveCSS("height", "16px");
    await expect(
      page.getByRole("button", { name: /Ciclo \d+: Falhou/ }),
    ).toHaveCSS("height", "32px");
    await ok.focus();
    await expect(page.getByRole("tooltip")).toContainText("Duração: 1.2 s");
    await shot("tooltip-ok");
    await page.keyboard.press("Escape");
    await expect(page.getByRole("tooltip")).toHaveCount(0);
    await page
      .getByRole("button", { name: "Ciclo 2: Sem novidades", exact: true })
      .click();
    await expect(page.getByRole("tooltip")).toContainText("Sem novidades");
    await shot("tooltip-empty");
    const fail = page.getByRole("button", { name: /Ciclo \d+: Falhou/ });
    await fail.focus();
    await expect(page.getByRole("tooltip")).toContainText(
      "Tempo de espera esgotado",
    );
    await shot("tooltip-failure");
    await fail.click();
    await expect(page.getByRole("dialog")).toContainText(
      "não informa o identificador do lote",
    );
    await shot("failure");
    await page.keyboard.press("Escape");
    await expect(fail).toBeFocused();
    for (const [i, name] of ["applied", "rejected", "history"].entries()) {
      await page.locator(".sync-batch-link").nth(i).click();
      const dialog = page.getByRole("dialog");
      await expect(
        dialog.getByRole("heading", { name: "Resumo", exact: true }),
      ).toBeVisible();
      if (name === "history")
        await expect(dialog).toContainText("Parte 3 de 4");
      if (name === "rejected") {
        await expect(dialog).toContainText("Conferência do dia não bateu");
        await expect(
          dialog.locator("dt").filter({ hasText: /^Etapa$/ }),
        ).toBeVisible();
        await expect(
          dialog
            .locator("dt")
            .filter({ hasText: /^Aplicado$|^Tentativas$|^Período$/ }),
        ).toHaveCount(0);
        await expect(dialog.locator(".sync-batch-id code")).toHaveText(
          "00000000…",
        );
        await expect(
          dialog.getByRole("button", { name: "Copiar identificador do lote" }),
        ).toHaveText("");
        await expect(dialog.locator(".sync-batch-notice strong")).toHaveText(
          "Lote recusado pela central.",
        );
        await expect(dialog.locator(".sync-event-meta")).toHaveText(
          "09:00:00 · Recusado",
        );
        const geometry = await dialog.evaluate((el) => {
          const box = (selector: string) =>
            el.querySelector(selector)!.getBoundingClientRect();
          return {
            headerBottom: box("header").bottom,
            sectionTop: box("section").top,
            closeLeft: box(".sync-panel-close").left,
            titleLeft: box("h2").left,
            titleTop: box("h2").top,
            badgeTop: box(".sync-panel-title .qg-pill").top,
            valueAlign: getComputedStyle(el.querySelector("dd")!).textAlign,
          };
        });
        expect(
          Math.abs(geometry.headerBottom - geometry.sectionTop),
        ).toBeLessThan(2);
        expect(Math.abs(geometry.titleTop - geometry.badgeTop)).toBeLessThan(4);
        if (width === 390) {
          expect(geometry.closeLeft).toBeLessThan(geometry.titleLeft);
          expect(geometry.valueAlign).toBe("right");
        }
        await expect(dialog).toContainText("linha do tempo está incompleta");
      }
      await expect(dialog).not.toContainText(
        /Tentativas|cancelamento|vendas ajustadas/,
      );
      await expect
        .poll(() => dialog.evaluate((el) => el.getBoundingClientRect().width))
        .toBe(width === 390 ? 390 : 440);
      await shot(`batch-${name}`);
      await page
        .getByRole("button", { name: "Fechar detalhe", exact: true })
        .click();
    }
    for (const status of [403, 404, 503]) {
      model.batchStatus = status;
      await page.locator(".sync-batch-link").first().click();
      await expect(page.getByRole("dialog").getByRole("alert")).toBeVisible();
      model.batchStatus = 200;
      await page
        .getByRole("button", { name: "Tentar de novo", exact: true })
        .click();
      await expect(
        page
          .getByRole("dialog")
          .getByRole("heading", { name: "Resumo", exact: true }),
      ).toBeVisible();
      await page.keyboard.press("Escape");
    }
    model.sync.history = { months_done: 12, months_target: 12, percent: 100 };
    await page.reload();
    await expect(
      page.getByText("Histórico concluído", { exact: true }),
    ).toBeVisible();
    await shot("history-completed");
    model.sync.history_days![39].result = "failed";
    model.sync.history_days![39].at = at;
    await page.reload();
    await expect(
      page.getByText("Histórico com erro", { exact: true }),
    ).toBeVisible();
    await shot("history-error");
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
    expect(model.unexpected).toEqual([]);
    expect(model.writes).toEqual([]);
    expect(errors).toEqual([]);
  });
