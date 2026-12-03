import { fireEvent, render, screen, waitFor } from "@testing-library/react";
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
    list: vi.fn(async () => ({ items: [device], email_available: false })),
    create: vi.fn(),
    profile: vi.fn(),
    pairing: vi.fn(async () => ({
      device_id: device.id,
      pairing_id: previous,
      expires_at: "2026-12-02T12:00:00Z",
    })),
    renewPairing: vi.fn(async () => ({
      device: { ...device, pairing_expires_at: "2026-12-03T12:00:00Z" },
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
async function confirmRenewal() {
  fireEvent.click(
    await screen.findByRole("button", { name: "Gerar novo código" }),
  );
  const checkbox = await screen.findByRole("checkbox", {
    name: /Conferi que o agente/,
  });
  const submit = screen.getByRole("button", {
    name: "Invalidar anterior e emitir novo código",
  });
  expect(submit).toBeDisabled();
  fireEvent.click(checkbox);
  fireEvent.change(
    screen.getByRole("textbox", { name: /Para confirmar a invalidação/ }),
    { target: { value: device.name } },
  );
  return submit;
}
test("renews exactly the observed invitation without creating a device, accepts canonical L and hides receipt on pagehide", async () => {
  const client = setup();
  const submit = await confirmRenewal();
  fireEvent.click(submit);
  fireEvent.click(submit);
  await screen.findByText("LLLLLLLL");
  expect(client.renewPairing).toHaveBeenCalledTimes(1);
  expect(client.renewPairing).toHaveBeenCalledWith(
    store.id,
    device.id,
    { previous_pairing_id: previous, store_version: 1 },
    expect.any(AbortSignal),
  );
  expect(client.create).not.toHaveBeenCalled();
  fireEvent(window, new Event("pagehide"));
  expect(screen.queryByText("LLLLLLLL")).toBeNull();
});
test("uncertain renewal cannot be resubmitted using the same observation", async () => {
  const client = setup();
  vi.mocked(client.renewPairing).mockRejectedValue(new StoreFailure(0));
  fireEvent.click(await confirmRenewal());
  await screen.findByText(/Renovação não confirmada/);
  fireEvent.click(
    screen.getByRole("button", {
      name: "Invalidar anterior e emitir novo código",
    }),
  );
  expect(client.renewPairing).toHaveBeenCalledTimes(1);
  expect(client.create).not.toHaveBeenCalled();
});
test("support cannot renew", async () => {
  setup(false);
  await waitFor(() =>
    expect(screen.getByText(device.name)).toBeInTheDocument(),
  );
  expect(
    screen.queryByRole("button", { name: "Gerar novo código" }),
  ).toBeNull();
});
