import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { expect, test, vi } from "vitest";
import { DeviceSetupPanel } from "./DeviceSetupPanel";
import type { HQStore } from "./stores-client";
import { StoreFailure } from "./stores-client";
import type {
  DeviceRegistration,
  DeviceSetupClient,
} from "./device-setup-client";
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
  pairing_expires_at: "2026-11-29T12:15:00Z",
};
function setup(items: DeviceRegistration[] = [], writable = true) {
  const client: DeviceSetupClient = {
    list: vi.fn(async () => ({ items, email_available: true })),
    create: vi.fn<DeviceSetupClient["create"]>(async () => ({
      device,
      code: "ABCDEFGH",
      delivery_status: "not_requested",
    })),
    profile: vi.fn(),
    pairing: vi.fn(async () => ({
      device_id: device.id,
      pairing_id: "00000000-0000-7000-8000-000000000004",
      expires_at: device.pairing_expires_at ?? "2026-12-02T12:00:00Z",
    })),
    renewPairing: vi.fn(async () => ({
      device,
      code: "LLLLLLLL",
      delivery_status: "not_requested" as const,
    })),
  };
  const query = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  });
  render(
    <QueryClientProvider client={query}>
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
async function openForm() {
  await screen.findByText("Nenhum dispositivo cadastrado nesta loja.");
  fireEvent.click(screen.getByRole("button", { name: "Novo dispositivo" }));
  fireEvent.change(
    screen.getByRole("textbox", { name: "Nome do dispositivo" }),
    { target: { value: device.name } },
  );
}
test("creates a device with the ERP store and shows the code with MSI instructions", async () => {
  const client = setup();
  await openForm();
  fireEvent.change(screen.getByRole("textbox", { name: "Filial no ERP" }), {
    target: { value: "17" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Criar dispositivo" }));
  await screen.findByText("ABCDEFGH");
  expect(client.create).toHaveBeenCalledTimes(1);
  expect(client.create).toHaveBeenCalledWith(
    store.id,
    {
      name: device.name,
      store_version: 1,
      send_email: false,
      copy_network: false,
      source_store: 17,
    },
    expect.any(AbortSignal),
  );
  expect(screen.getByText(/CRMF-Agente.msi/)).toBeVisible();
  expect(screen.queryByText(/perfil/i)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Concluir" }));
  await waitFor(() => expect(screen.queryByText("ABCDEFGH")).toBeNull());
});
test("the ERP store is required and must be a positive 32-bit number", async () => {
  const client = setup();
  await openForm();
  const submit = screen.getByRole("button", { name: "Criar dispositivo" });
  expect(submit).toBeDisabled();
  const filial = screen.getByRole("textbox", { name: "Filial no ERP" });
  for (const value of ["0", "-1", "01", "1.5", "2147483648"]) {
    fireEvent.change(filial, { target: { value } });
    expect(submit).toBeDisabled();
  }
  fireEvent.change(filial, { target: { value: "4" } });
  expect(submit).toBeEnabled();
  expect(client.create).not.toHaveBeenCalled();
});
test("an unconfirmed creation asks for a refresh instead of a blind retry", async () => {
  const client = setup();
  vi.mocked(client.create).mockRejectedValue(new StoreFailure(0));
  await openForm();
  fireEvent.change(screen.getByRole("textbox", { name: "Filial no ERP" }), {
    target: { value: "4" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Criar dispositivo" }));
  await screen.findByText(/Atualizar lista antes de tentar de novo/);
  expect(
    screen.getByRole("button", { name: "Criar dispositivo" }),
  ).toBeDisabled();
  expect(client.create).toHaveBeenCalledTimes(1);
});
test("a pending device blocks a second one; support cannot create", async () => {
  const client = setup([device], false);
  await screen.findByText(device.name);
  expect(screen.getByText("Aguardando instalação")).toBeVisible();
  expect(screen.queryByRole("button", { name: "Novo dispositivo" })).toBeNull();
  expect(
    screen.getByText("Inventário do servidor ainda não informado."),
  ).toBeVisible();
  expect(client.create).not.toHaveBeenCalled();
});
