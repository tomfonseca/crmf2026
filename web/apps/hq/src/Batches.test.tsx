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
});

test("monitor lists batches and filters by situation", async () => {
  const client: BatchClient = {
    list: vi
      .fn()
      .mockResolvedValue({ items: [base, received], truncated: false }),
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
