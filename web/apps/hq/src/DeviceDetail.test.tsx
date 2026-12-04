import {
  fireEvent,
  render,
  screen,
  waitFor,
  act,
} from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, expect, test, vi } from "vitest";
import { DeviceDetail } from "./DeviceDetail";
import {
  createDevelopmentDevices,
  developmentDevice,
  developmentStore,
  developmentSync,
} from "./device-development";
import type { DeviceSync } from "./device-sync-client";
afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});
function setup({
  writable = true,
  data = developmentSync(),
  hardware = true,
  contact = true,
  revoked = false,
}: {
  writable?: boolean;
  data?: DeviceSync;
  hardware?: boolean;
  contact?: boolean;
  revoked?: boolean;
} = {}) {
  const clients = createDevelopmentDevices();
  const device = {
    ...developmentDevice,
    inventory: hardware ? developmentDevice.inventory : undefined,
    last_contact_at: contact ? developmentDevice.last_contact_at : undefined,
    status: revoked ? ("revoked" as const) : ("active" as const),
  };
  const sync = vi.spyOn(clients.syncClient, "sync").mockResolvedValue(data);
  const history = vi
    .spyOn(clients.syncClient, "history")
    .mockResolvedValue([device]);
  const revoke = vi
    .spyOn(clients.devices, "revoke")
    .mockImplementation(async () => {
      history.mockResolvedValue([{ ...device, status: "revoked" }]);
      sync.mockResolvedValue({ ...data, revoked_at: new Date().toISOString() });
    });
  const navigate = vi.fn();
  render(
    <QueryClientProvider
      client={
        new QueryClient({
          defaultOptions: { queries: { retry: false, gcTime: 0 } },
        })
      }
    >
      <DeviceDetail
        store={developmentStore}
        deviceId={device.id}
        setup={clients.devices.setup!}
        devices={clients.devices}
        syncClient={clients.syncClient}
        canWrite={writable}
        navigate={navigate}
        onExpired={vi.fn()}
      />
    </QueryClientProvider>,
  );
  return { revoke, history, sync, navigate };
}
test.each(["ok", "late", "no_contact", "initial", "inspection"] as const)(
  "renders server synchronization state %s",
  async (state) => {
    const data = developmentSync();
    data.sync_state = state;
    if (state === "initial")
      data.history = { months_done: 7, months_target: 12, percent: 62 };
    if (state === "inspection") data.inspection_count = 1;
    setup({ data });
    await screen.findByRole("heading", {
      name: developmentDevice.name,
      level: 1,
    });
    expect(
      await screen.findByRole("heading", { name: "Sincronização" }),
    ).toBeVisible();
    expect(screen.getByText("Somente leitura")).toBeVisible();
    expect(screen.getByRole("columnheader", { name: "Período" })).toBeVisible();
    expect(screen.queryByText(/Resumo/)).toBeNull();
    expect(screen.getAllByLabelText(/^Ciclo /)).toHaveLength(
      data.cycles!.length,
    );
  },
);
test("revocation requires exact name and only calls the API once", async () => {
  const { revoke, navigate } = setup();
  fireEvent.click(await screen.findByRole("button", { name: "Revogar" }));
  const button = screen.getByRole("button", { name: "Revogar dispositivo" });
  expect(button).toBeDisabled();
  fireEvent.change(screen.getByRole("textbox"), {
    target: { value: developmentDevice.name },
  });
  fireEvent.click(button);
  fireEvent.click(button);
  await waitFor(() => expect(revoke).toHaveBeenCalledTimes(1));
  fireEvent.click(
    await screen.findByRole("button", {
      name: "Cadastrar o novo servidor agora",
    }),
  );
  expect(navigate).toHaveBeenCalledWith(expect.stringContaining("?replace="));
});
test("support cannot mutate", async () => {
  setup({ writable: false });
  await screen.findByRole("heading", { level: 1 });
  expect(
    screen.queryByRole("button", { name: /Revogar|Trocar servidor/ }),
  ).toBeNull();
});
test("missing heartbeat and hardware remain unknown", async () => {
  setup({
    hardware: false,
    contact: false,
    data: { sync_state: "ok", inspection_count: 0, batches: [] },
  });
  await screen.findByRole("heading", { level: 1 });
  expect(screen.getByText(/ainda sem heartbeat/)).toBeVisible();
  expect(
    screen.getByText("Inventário do servidor ainda não informado."),
  ).toBeVisible();
  expect(
    screen.getByText("Nenhum lote de vendas recebido ainda."),
  ).toBeVisible();
});
test("revoked snapshot does not poll or advertise automatic updates", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const data = { ...developmentSync(), revoked_at: new Date().toISOString() };
  const { sync, history } = setup({ revoked: true, data });
  await screen.findByRole("heading", { name: "Sincronização" });
  expect(screen.queryByText("Atualiza sozinho a cada 15 s")).toBeNull();
  await act(async () => {
    await vi.advanceTimersByTimeAsync(45000);
  });
  expect(sync).toHaveBeenCalledTimes(1);
  expect(history).toHaveBeenCalledTimes(1);
});
test("active detail pauses polling with a hidden tab", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  const { sync } = setup();
  await screen.findByRole("heading", { name: "Sincronização" });
  await act(async () => {
    await vi.advanceTimersByTimeAsync(15000);
  });
  expect(sync).toHaveBeenCalledTimes(2);
  vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
  act(() => document.dispatchEvent(new Event("visibilitychange")));
  await act(async () => {
    await vi.advanceTimersByTimeAsync(30000);
  });
  expect(sync).toHaveBeenCalledTimes(2);
});
