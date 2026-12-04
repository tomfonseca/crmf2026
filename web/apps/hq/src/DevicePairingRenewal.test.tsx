import { fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { expect, test, vi } from "vitest";
import { DeviceSetupPanel } from "./DeviceSetupPanel";
import type {
  DeviceSetupClient,
  DeviceRegistration,
} from "./device-setup-client";
import type { HQStore } from "./stores-client";
import { StoreFailure } from "./stores-client";

const store: HQStore = {
  id: "00000000-0000-7000-8000-000000000001",
  tenant_id: "00000000-0000-7000-8000-000000000002",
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
const device: DeviceRegistration = {
  id: "00000000-0000-7000-8000-000000000003",
  store_id: store.id,
  name: "Servidor sintético",
  status: "pending",
  created_at: "2026-11-29T12:00:00Z",
};
const previous = "00000000-0000-7000-8000-000000000004";
function setup(writable = true) {
  const client: DeviceSetupClient = {
    cancel: vi.fn(async () => undefined),
    list: vi.fn(async () => ({ items: [device], email_available: false })),
    create: vi.fn(),
    profile: vi.fn(),
    pairing: vi.fn(async () => ({
      device_id: device.id,
      pairing_id: previous,
      expires_at: "2026-12-02T12:00:00Z",
    })),
    renewPairing: vi.fn(async () => ({
      device: { ...device, pairing_expires_at: "2099-12-03T12:00:00Z" },
      code: "LLLLLLLL",
      delivery_status: "not_requested" as const,
    })),
  };
  render(
    <QueryClientProvider
      client={
        new QueryClient({
          defaultOptions: { queries: { retry: false, gcTime: 0 } },
        })
      }
    >
      <DeviceSetupPanel
        store={store}
        client={client}
        canWrite={writable}
        onExpired={vi.fn()}
      />
    </QueryClientProvider>,
  );
  return client;
}
async function openRenewal() {
  fireEvent.click(
    await screen.findByRole("button", { name: "Gerar novo código" }),
  );
  return screen.findByRole("button", { name: "Confirmar novo código" });
}
test("renews the observed invitation once without creating a device", async () => {
  const client = setup();
  const submit = await openRenewal();
  fireEvent.click(submit);
  fireEvent.click(submit);
  await screen.findByText("LLLL LLLL");
  expect(client.renewPairing).toHaveBeenCalledTimes(1);
  expect(client.renewPairing).toHaveBeenCalledWith(
    store.id,
    device.id,
    { previous_pairing_id: previous, store_version: 1 },
    expect.any(AbortSignal),
  );
  expect(client.create).not.toHaveBeenCalled();
});
test("an unconfirmed renewal cannot be resubmitted", async () => {
  const client = setup();
  vi.mocked(client.renewPairing).mockRejectedValue(new StoreFailure(0));
  fireEvent.click(await openRenewal());
  await screen.findByText(/Não deu para confirmar se o dispositivo/);
  expect(
    screen.getByRole("button", { name: "Confirmar novo código" }),
  ).toBeDisabled();
  expect(client.renewPairing).toHaveBeenCalledTimes(1);
  expect(client.create).not.toHaveBeenCalled();
});
test("support cannot renew", async () => {
  setup(false);
  await screen.findByText(
    "Perfil só consulta. Nenhuma ação de cadastro está disponível.",
  );
  expect(
    screen.queryByRole("button", { name: "Gerar novo código" }),
  ).toBeNull();
});
