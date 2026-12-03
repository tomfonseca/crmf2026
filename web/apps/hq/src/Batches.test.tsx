import { fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { expect, test, vi } from "vitest";
import {
  SalesBatchDetail,
  SalesMonitor,
  buildTimeline,
  dataWindow,
  size,
} from "./Batches";
import {
  checkedBatch,
  type BatchClient,
  type SalesBatch,
} from "./batches-client";

const now = Date.parse("2026-12-03T12:00:00Z");
const base: SalesBatch = {
  id: "a1000000-0000-7000-8000-000000000001",
  tenant_id: "00000000-0000-7000-8000-000000000001",
  network_name: "Rede Farma Exemplo",
  store_id: "00000000-0000-7000-8000-000000000002",
  store_code: "331",
  store_name: "HIPER 331",
  device_id: "00000000-0000-7000-8000-000000000003",
  device_name: "Servidor HIPER 331",
  attempts: [],
  state: "processed",
  received_at: "2026-12-03T11:10:00Z",
  processed_at: "2026-12-03T11:10:05Z",
  window_from: "2026-12-03",
  window_to: "2026-12-03",
  size_bytes: 184000,
  row_count: 1204,
  connector_version: "1.4.2",
  sha256: "7c41" + "0".repeat(56) + "e09a",
};
const received: SalesBatch = {
  ...base,
  id: "b2000000-0000-7000-8000-000000000002",
  state: "received",
  received_at: "2026-12-03T11:40:00Z",
};
delete (received as Partial<SalesBatch>).processed_at;

function wrap(node: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  });
  return render(
    <QueryClientProvider client={client}>{node}</QueryClientProvider>,
  );
}

test("timeline keeps the most pending state per bucket", () => {
  const rows = buildTimeline([base, received], now - 24 * 3600e3, now, 24);
  expect(rows).toHaveLength(1);
  expect(rows[0].cells[23]).toBe("received");
  expect(rows[0].cells.filter(Boolean)).toHaveLength(1);
  expect(
    buildTimeline([base], now - 3600e3, now, 24)[0].cells.filter(Boolean),
  ).toEqual(["processed"]);
});

test("formats sizes and data windows", () => {
  expect(size(184000)).toBe("184 KB");
  expect(dataWindow(base)).toBe("03/12/2026");
  expect(dataWindow({ ...base, window_to: "2026-12-04" })).toBe(
    "03/12/2026 – 04/12/2026",
  );
  expect(dataWindow({ ...base, window_from: "" })).toBe("—");
});

test("rejects batches with unexpected fields or inconsistent state", () => {
  expect(checkedBatch(base)).toBe(base);
  expect(() => checkedBatch({ ...base, rows: [] } as never)).toThrow();
  expect(() => checkedBatch({ ...base, processed_at: undefined })).toThrow();
  expect(() => checkedBatch({ ...base, sha256: "x" })).toThrow();
  const attempt = {
    step: "upload" as const,
    outcome: "refused" as const,
    code: "future_code",
    occurred_at: base.received_at,
    duration_ms: 12,
  };
  expect(
    checkedBatch({
      ...received,
      state: "failed",
      attempts: [attempt],
      last_error_code: "future_code",
    }).state,
  ).toBe("failed");
  for (const value of [
    null,
    { ...attempt, secret: "x" },
    { ...attempt, step: "bad" },
    { ...attempt, outcome: "bad" },
    { ...attempt, duration_ms: -1 },
    { ...attempt, occurred_at: "x" },
  ]) {
    expect(() =>
      checkedBatch({ ...received, attempts: [value] } as never),
    ).toThrow();
  }
  expect(() =>
    checkedBatch({ ...received, attempts: Array(21).fill(attempt) }),
  ).toThrow();
});

test("monitor lists batches and filters by situation", async () => {
  const client: BatchClient = {
    list: vi
      .fn()
      .mockResolvedValue({ items: [base, received], truncated: false }),
    freshness: vi.fn().mockResolvedValue({ items: [], truncated: false }),
    get: vi.fn(),
  };
  const navigate = vi.fn();
  wrap(
    <SalesMonitor
      client={client}
      navigate={navigate}
      onExpired={() => {}}
      now={() => now}
    />,
  );
  const table = await screen.findByRole("table", { name: "Lotes" });
  expect(table.textContent).toContain("Processado");
  expect(table.textContent).toContain("Recebido");
  expect(client.list).toHaveBeenCalledWith(
    expect.objectContaining({
      from: "2026-12-02T12:00:00.000Z",
      to: "2026-12-03T12:00:00.000Z",
    }),
    expect.anything(),
  );
  fireEvent.change(screen.getByLabelText("Situação"), {
    target: { value: "processed" },
  });
  expect(
    screen.getByRole("table", { name: "Lotes" }).textContent,
  ).not.toContain("Recebido");
  fireEvent.click(screen.getByRole("link", { name: "#a1000000" }));
  expect(navigate).toHaveBeenCalledWith(`/batches/${base.id}`);
});

test("detail shows steps and an honest pending banner", async () => {
  const client: BatchClient = {
    freshness: vi.fn(),
    list: vi.fn(),
    get: vi.fn().mockResolvedValue(received),
  };
  wrap(
    <SalesBatchDetail
      client={client}
      id={received.id}
      navigate={() => {}}
      onExpired={() => {}}
    />,
  );
  expect(
    await screen.findByRole("heading", { level: 1, name: "Lote #b2000000" }),
  ).toBeTruthy();
  expect(screen.getByRole("status").textContent).toMatch(
    /ainda não processado/,
  );
  expect(screen.getByText("sha256:7c41…e09a")).toBeTruthy();
  expect(screen.getByRole("list", { name: "Etapas" }).textContent).toContain(
    "Aguardando",
  );
});

test("freshness highlights only known overdue intervals and supports failed/stalled filters", async () => {
  const failed: SalesBatch = {
    ...received,
    state: "failed",
    attempts: [],
    last_error_code: "hash_mismatch",
  };
  const stalled: SalesBatch = { ...received, id: base.id, state: "stalled" };
  const store = {
    store_id: base.store_id,
    tenant_id: base.tenant_id,
    store_code: "1",
    store_name: "Atrasada",
    interval_seconds: 60,
    last_sent_at: new Date(now - 181000).toISOString(),
  };
  const client: BatchClient = {
    list: vi
      .fn()
      .mockResolvedValue({ items: [failed, stalled], truncated: false }),
    get: vi.fn(),
    freshness: vi.fn().mockResolvedValue({
      items: [
        store,
        {
          ...store,
          store_id: base.id,
          store_name: "Sem intervalo",
          interval_seconds: 0,
        },
      ],
      truncated: false,
    }),
  };
  wrap(
    <SalesMonitor
      client={client}
      navigate={() => {}}
      onExpired={() => {}}
      now={() => now}
    />,
  );
  const table = await screen.findByRole("table", { name: "Lotes" });
  expect(table.textContent).toContain("Falhou");
  expect(table.textContent).toContain("Parado");
  expect(await screen.findByText("Envio atrasado")).toBeTruthy();
  expect(screen.getAllByText("Envio atrasado")).toHaveLength(1);
  fireEvent.change(screen.getByLabelText("Situação"), {
    target: { value: "failed" },
  });
  expect(table.textContent).not.toContain("Parado");
});

test("detail displays unknown event codes and honest failed stage", async () => {
  const client: BatchClient = {
    list: vi.fn(),
    freshness: vi.fn(),
    get: vi.fn().mockResolvedValue({
      ...received,
      state: "failed",
      last_error_code: "future_code",
      attempts: [
        {
          step: "upload",
          outcome: "error",
          code: "future_code",
          occurred_at: received.received_at,
          duration_ms: 42,
        },
      ],
    }),
  };
  wrap(
    <SalesBatchDetail
      client={client}
      id={received.id}
      navigate={() => {}}
      onExpired={() => {}}
    />,
  );
  expect(
    (await screen.findByRole("list", { name: "Tentativas" })).textContent,
  ).toContain("future_code");
  expect(screen.getByRole("status").textContent).toContain("Falhou");
  expect(screen.getByRole("list", { name: "Etapas" }).textContent).toContain(
    "Recebimento não concluído",
  );
});
