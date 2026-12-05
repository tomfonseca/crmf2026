import { fireEvent, render, screen, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { DeviceBatchPanel } from "./DeviceBatchPanel";
import { DeviceSyncPanel } from "./DeviceSyncPanel";
import {
  createDevelopmentDevices,
  developmentSync,
} from "./device-development";
import {
  batchClock,
  batchPeriod,
  batchSummary,
  type DeviceBatch,
} from "./device-sync-details";
const at = "2026-12-04T17:40:09Z";
const id = "00000000-0000-7000-8000-000000000005";
const tz = "America/Sao_Paulo";
const base: DeviceBatch = {
  id,
  type: "delta",
  created_at: at,
  received_at: at,
  rows: 3,
  window_from: "2026-12-04",
  window_to: "2026-12-04",
  status: "rejected",
  reason: "checksum_mismatch",
  events_truncated: true,
  events: [
    {
      at,
      stage: "complete",
      outcome: "refused",
      reason: "checksum_mismatch",
      ms: 1200,
      scope: "batch",
    },
  ],
};
const original = Object.getOwnPropertyDescriptor(
  HTMLDialogElement.prototype,
  "showModal",
);
beforeEach(() =>
  Object.defineProperty(HTMLDialogElement.prototype, "showModal", {
    configurable: true,
    value() {
      this.setAttribute("open", "");
    },
  }),
);
afterEach(() => {
  if (original)
    Object.defineProperty(HTMLDialogElement.prototype, "showModal", original);
  else Reflect.deleteProperty(HTMLDialogElement.prototype, "showModal");
  vi.unstubAllGlobals();
});
function renderBatch(batch: DeviceBatch) {
  const { syncClient } = createDevelopmentDevices();
  vi.spyOn(syncClient, "batch").mockResolvedValue(batch);
  render(
    <QueryClientProvider
      client={
        new QueryClient({
          defaultOptions: { queries: { retry: false, gcTime: 0 } },
        })
      }
    >
      <DeviceBatchPanel
        selection={{ batch: id }}
        client={syncClient}
        store={id}
        device={id}
        timezone={tz}
        onClose={vi.fn()}
        onExpired={vi.fn()}
      />
    </QueryClientProvider>,
  );
}
test("batch times use store timezone and date-only windows never become midnight", () => {
  expect(batchClock(at, tz)).toBe("14:40:09");
  expect(batchPeriod(base, tz)).toBeUndefined();
  expect(
    batchPeriod(
      {
        ...base,
        type: "repair",
        window_from: "2026-12-04T17:39:00Z",
        window_to: "2026-12-04T17:40:00Z",
      },
      tz,
    ),
  ).toBe("14:39–14:40");
  expect(batchPeriod({ ...base, type: "history" }, tz)).toBe("04/12/2026");
});
test("summary uses semantic counts only when provided", () => {
  expect(batchSummary()).toBeUndefined();
  expect(batchSummary({ new_sales: 12, cancellations: 1, adjusted: 2 })).toBe(
    "12 vendas · 1 cancelamento · 2 vendas ajustadas",
  );
  expect(
    batchSummary({ new_sales: -1, cancellations: 0, adjusted: 0 }),
  ).toBeUndefined();
});
test("batch table shows clocks for incremental/repair, dates for history, and supplied summaries", () => {
  const sync = developmentSync();
  sync.batches = [
    {
      id,
      type: "delta",
      received_at: at,
      window_from: "2026-12-04",
      window_to: "2026-12-04",
      rows: 100,
      summary: { new_sales: 12, cancellations: 1, adjusted: 0 },
      status: "applied",
    },
    {
      id: "repair",
      type: "repair",
      received_at: "2026-12-04T17:00:41Z",
      window_from: "2026-12-04",
      window_to: "2026-12-04",
      rows: 412,
      status: "applied",
    },
    {
      id: "history",
      type: "history",
      received_at: at,
      window_from: "2026-07-01",
      window_to: "2026-07-31",
      rows: 12800,
      status: "applied",
    },
  ];
  render(<DeviceSyncPanel data={sync} timezone={tz} />);
  expect(screen.getByRole("button", { name: "14:40:09" })).toBeVisible();
  expect(screen.getByRole("button", { name: "14:00:41" })).toBeVisible();
  expect(screen.getByRole("button", { name: /04\/12\/2026/ })).toBeVisible();
  expect(screen.getByText("12 vendas · 1 cancelamento")).toBeVisible();
  expect(screen.queryByText("100 vendas")).toBeNull();
});
test("rejected batch uses reason key/value, compact header and one timestamp/status line per event", async () => {
  const writeText = vi.fn().mockResolvedValue(undefined);
  vi.stubGlobal("navigator", { clipboard: { writeText } });
  renderBatch(base);
  await screen.findByRole("heading", { name: "Resumo" });
  expect(
    screen.getByRole("heading", { name: "14:40:09 · Incremental" }),
  ).toBeVisible();
  expect(screen.getByText("00000000…")).toBeVisible();
  fireEvent.click(
    screen.getByRole("button", { name: "Copiar identificador do lote" }),
  );
  expect(writeText).toHaveBeenCalledWith(id);
  const reasonSection = screen.getByRole("heading", {
    name: "Motivo",
  }).parentElement!;
  expect(
    within(reasonSection).getByText("Etapa", { selector: "dt" }),
  ).toBeVisible();
  expect(
    within(reasonSection).getByText("Conferência do dia não bateu"),
  ).toBeVisible();
  expect(screen.getByText("Lote recusado pela central.").tagName).toBe(
    "STRONG",
  );
  expect(screen.getByText("14:40:09 · Recusado")).toBeVisible();
  expect(screen.getByRole("status")).toHaveClass("sync-timeline-note");
  for (const name of ["Tentativas", "Aplicado", "Período", "Geração", "Partes"])
    expect(screen.queryByText(name, { selector: "dt" })).toBeNull();
  expect(
    screen.queryByText(/não informado|não detalhada|Evento do lote/),
  ).toBeNull();
});
test("no reason or events produces no empty sections or invented fields", async () => {
  renderBatch({
    ...base,
    type: undefined,
    received_at: undefined,
    status: "reserved",
    reason: undefined,
    events: [],
    events_truncated: false,
  });
  await screen.findByRole("heading", { name: "Resumo" });
  expect(screen.queryByRole("heading", { name: "Motivo" })).toBeNull();
  expect(
    screen.queryByRole("heading", { name: "Eventos da central" }),
  ).toBeNull();
  expect(screen.queryByText("Recebido", { selector: "dt" })).toBeNull();
  expect(screen.queryByText("Tipo", { selector: "dt" })).toBeNull();
});
