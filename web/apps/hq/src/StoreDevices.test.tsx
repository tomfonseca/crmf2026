import { StrictMode } from "react";
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { expect, test, vi } from "vitest";
import { StoreDevices } from "./StoreDevices";
import type { DeviceClient } from "./device-client";
import type { HQStore } from "./stores-client";
const id = "00000000-0000-7000-8000-000000000001",
  device = "00000000-0000-7000-8000-000000000002";
const store: HQStore = {
  id,
  tenant_id: id,
  network_name: "Rede sintética",
  network_slug: "synthetic",
  name: "Loja sintética",
  code: "S",
  cnpj: "00000000000191",
  city: "",
  uf: "",
  timezone: "America/Sao_Paulo",
  erp: "linx_big",
  status: "inactive",
  version: 1,
};
const page = {
  items: [
    {
      id: device,
      store_id: id,
      status: "active" as const,
      paired_at: "2026-11-27T12:00:00Z",
    },
  ],
};
test("revocation requires exact confirmation and explicit reload after uncertain write", async () => {
  const client: DeviceClient = {
    list: vi.fn(async () => page),
    revoke: vi.fn(async () => {
      throw Error("synthetic uncertainty");
    }),
  };
  render(
    <StrictMode>
      <StoreDevices
        store={store}
        client={client}
        canWrite
        navigate={vi.fn()}
        onExpired={vi.fn()}
      />
    </StrictMode>,
  );
  await screen.findByText(device);
  fireEvent.click(screen.getByRole("button", { name: "Revogar dispositivo" }));
  expect(client.revoke).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Confirmar revogação" }));
  await screen.findByRole("alert");
  expect(client.revoke).toHaveBeenCalledTimes(1);
  expect(client.revoke).toHaveBeenCalledWith(
    id,
    device,
    expect.any(AbortSignal),
  );
  expect(
    screen.queryByRole("button", { name: "Confirmar revogação" }),
  ).toBeNull();
  expect(
    screen.getByRole("button", { name: "Revogar dispositivo" }),
  ).toBeDisabled();
  fireEvent.click(
    screen.getByRole("button", { name: "Atualizar dispositivos" }),
  );
  await waitFor(() =>
    expect(
      screen.getByRole("button", { name: "Revogar dispositivo" }),
    ).toBeEnabled(),
  );
});
test("support reads registration without inferring heartbeat or collection", async () => {
  const client: DeviceClient = {
    list: vi.fn(async () => page),
    revoke: vi.fn(),
  };
  render(
    <StoreDevices
      store={store}
      client={client}
      canWrite={false}
      navigate={vi.fn()}
      onExpired={vi.fn()}
    />,
  );
  await screen.findByText(device);
  expect(
    screen.queryByRole("button", { name: "Revogar dispositivo" }),
  ).toBeNull();
  expect(screen.getByText(/não comprova instalação/i)).toBeInTheDocument();
});
test("pagehide scrubs metadata and ignores late responses", async () => {
  let finish!: (v: typeof page) => void;
  const client: DeviceClient = {
    list: vi.fn(
      () =>
        new Promise<typeof page>((r) => {
          finish = r;
        }),
    ),
    revoke: vi.fn(),
  };
  render(
    <StoreDevices
      store={store}
      client={client}
      canWrite
      navigate={vi.fn()}
      onExpired={vi.fn()}
    />,
  );
  await act(async () => {
    window.dispatchEvent(new Event("pagehide"));
    finish(page);
  });
  expect(screen.queryByText(device)).toBeNull();
  expect(client.revoke).not.toHaveBeenCalled();
});
