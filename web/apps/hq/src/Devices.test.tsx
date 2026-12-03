import {
  render,
  screen,
  fireEvent,
  waitFor,
  act,
} from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { test, expect, vi } from "vitest";
import { Devices } from "./Devices";
import { StoreFailure, type HQStore, type StoreClient } from "./stores-client";
import type { DeviceClient } from "./device-client";
const a = "00000000-0000-7000-8000-000000000001",
  b = "00000000-0000-7000-8000-000000000002",
  device = "00000000-0000-7000-8000-000000000003";
const store: HQStore = {
  id: a,
  tenant_id: a,
  code: "S1",
  name: "Loja sintética",
  network_name: "Rede sintética",
  network_slug: "synthetic",
  cnpj: "00000000000191",
  city: "",
  uf: "",
  timezone: "America/Sao_Paulo",
  erp: "linx_big",
  status: "active",
  version: 1,
};
const row = {
  id: device,
  store_id: a,
  status: "active" as const,
  paired_at: "2026-11-27T12:00:00Z",
};
function setup(
  list: DeviceClient["list"],
  initial = false,
  onExpired = vi.fn(),
) {
  const stores: StoreClient = {
    list: vi.fn(async () => ({
      items: [store, { ...store, id: b, code: "S2", name: "Outra loja" }],
    })),
    get: vi.fn(),
    create: vi.fn(),
    update: vi.fn(),
  };
  const devices: DeviceClient = { list: vi.fn(list), revoke: vi.fn() };
  const query = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  });
  render(
    <QueryClientProvider client={query}>
      <Devices
        stores={stores}
        client={devices}
        initialStore={initial ? store : undefined}
        navigate={vi.fn()}
        onExpired={onExpired}
      />
    </QueryClientProvider>,
  );
  return { stores, devices, onExpired };
}
test("queries only the selected store and shows registration without inventing telemetry or write actions", async () => {
  const { devices } = setup(async () => ({ items: [row] }));
  // Allow initial query/render readiness on a loaded Windows host.
  await screen.findByRole("option", { name: /S1/ }, { timeout: 3000 });
  expect(devices.list).not.toHaveBeenCalled();
  fireEvent.change(
    screen.getByRole("combobox", { name: "Loja dos dispositivos" }),
    { target: { value: a } },
  );
  await screen.findByText(device);
  expect(screen.getByText("Ativo no cadastro")).toBeVisible();
  expect(screen.getAllByText("Não informado")).toHaveLength(2);
  expect(
    screen.queryByRole("button", { name: /Revogar|Parear|Instalar/ }),
  ).toBeNull();
  expect(devices.list).toHaveBeenCalledWith(a, "", expect.any(AbortSignal));
  expect(devices.revoke).not.toHaveBeenCalled();
});
test("a late response from the previous store cannot populate the selected store", async () => {
  let finish!: (v: { items: (typeof row)[] }) => void;
  const { devices } = setup(async (id) =>
    id === a
      ? new Promise((r) => {
          finish = r;
        })
      : { items: [] },
  );
  await screen.findByRole("option", { name: /S1/ });
  const select = screen.getByRole("combobox", {
    name: "Loja dos dispositivos",
  });
  fireEvent.change(select, { target: { value: a } });
  await waitFor(() => expect(devices.list).toHaveBeenCalledTimes(1));
  fireEvent.change(select, { target: { value: b } });
  await screen.findByText("Nenhum dispositivo cadastrado nesta loja.");
  await act(async () => finish({ items: [row] }));
  expect(screen.queryByText(device)).toBeNull();
});
test("distinguishes a failed lookup from an empty list and handles session expiry", async () => {
  const expired = vi.fn();
  setup(
    async () => {
      throw new StoreFailure(401);
    },
    true,
    expired,
  );
  await screen.findByRole("alert");
  await waitFor(() => expect(expired).toHaveBeenCalled());
  expect(
    screen.queryByText("Nenhum dispositivo cadastrado nesta loja."),
  ).toBeNull();
});
test("scrubs device metadata on pagehide and requires an explicit refresh", async () => {
  const { devices } = setup(async () => ({ items: [row] }), true);
  await screen.findByText(device);
  act(() => window.dispatchEvent(new Event("pagehide")));
  expect(screen.queryByText(device)).toBeNull();
  expect(screen.getByRole("status")).toHaveTextContent(/Tela inativa/);
  fireEvent.click(
    screen.getByRole("button", { name: "Atualizar dispositivos" }),
  );
  await screen.findByText(device);
  expect(devices.list).toHaveBeenCalledTimes(2);
});
