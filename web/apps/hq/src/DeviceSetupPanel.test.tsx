import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, expect, test, vi } from "vitest";
afterEach(() => vi.restoreAllMocks());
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
  pairing_expires_at: "2099-11-29T12:15:00Z",
};
function setup(items: DeviceRegistration[] = [], writable = true) {
  const client: DeviceSetupClient = {
    cancel: vi.fn(async () => undefined),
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
  await screen.findByRole("heading", { name: "Passo 1 · Loja e filial" });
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
  fireEvent.click(screen.getByRole("button", { name: "Continuar" }));
  await screen.findByText("ABCD EFGH");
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
  expect(screen.getByText(/CRMF-Agente-x64\.msi/)).toBeVisible();
  expect(screen.queryByText(/perfil/i)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Voltar à lista" }));
  await waitFor(() => expect(screen.queryByText("ABCD EFGH")).toBeNull());
});
test("copies the exact eight case-sensitive characters", async () => {
  const client = setup();
  vi.mocked(client.create).mockResolvedValue({
    device,
    code: "Kq7Xm2Dp",
    delivery_status: "not_requested",
  });
  const copy = vi.fn(async () => {});
  Object.defineProperty(navigator, "clipboard", {
    value: { writeText: copy },
    configurable: true,
  });
  await openForm();
  fireEvent.change(screen.getByRole("textbox", { name: "Filial no ERP" }), {
    target: { value: "4" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Continuar" }));
  await screen.findByText("Kq7X m2Dp");
  fireEvent.click(screen.getByRole("button", { name: "Copiar código" }));
  await screen.findByRole("button", { name: "Código copiado" });
  expect(copy).toHaveBeenCalledWith("Kq7Xm2Dp");
});
test("sending disables duplicate creation", async () => {
  const client = setup();
  vi.mocked(client.create).mockReturnValue(new Promise(() => {}));
  await openForm();
  fireEvent.change(screen.getByRole("textbox", { name: "Filial no ERP" }), {
    target: { value: "4" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Continuar" }));
  expect(
    await screen.findByRole("button", { name: "Enviando…" }),
  ).toBeDisabled();
  expect(client.create).toHaveBeenCalledTimes(1);
});
test("409 reports a conflict without a duplicate submission", async () => {
  const client = setup();
  vi.mocked(client.create).mockRejectedValue(new StoreFailure(409));
  await openForm();
  fireEvent.change(screen.getByRole("textbox", { name: "Filial no ERP" }), {
    target: { value: "4" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Continuar" }));
  await screen.findByText(/Conflito de filial ou cadastro/);
  expect(client.create).toHaveBeenCalledTimes(1);
});
test("expired pairing hides the code and can only be renewed", async () => {
  setup([{ ...device, pairing_expires_at: "2000-01-01T00:00:00Z" }]);
  await screen.findByRole("heading", { name: "Código expirado" });
  expect(screen.queryByRole("button", { name: "Copiar código" })).toBeNull();
  expect(
    screen.getByRole("button", { name: "Gerar novo código" }),
  ).toBeVisible();
});
test("paired enrollment advances without creating another device", async () => {
  const client = setup([{ ...device, status: "paired" }]);
  await screen.findByRole("heading", { name: "Pareado" });
  expect(screen.getByRole("button", { name: "Ver dispositivo" })).toBeVisible();
  expect(client.create).not.toHaveBeenCalled();
});
test("the ERP store is required and must be a positive 32-bit number", async () => {
  const client = setup();
  await openForm();
  const submit = screen.getByRole("button", { name: "Continuar" });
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
  fireEvent.click(screen.getByRole("button", { name: "Continuar" }));
  await screen.findByText(/Não deu para confirmar se o dispositivo/);
  expect(screen.getByRole("button", { name: "Continuar" })).toBeDisabled();
  const reads = vi.mocked(client.list).mock.calls.length;
  fireEvent.click(screen.getByRole("button", { name: "Conferir agora" }));
  await waitFor(() =>
    expect(vi.mocked(client.list).mock.calls.length).toBeGreaterThan(reads),
  );
  expect(client.create).toHaveBeenCalledTimes(1);
});
test("a pending device blocks a second one; support cannot create", async () => {
  const client = setup([device], false);
  await screen.findByText(
    "Perfil só consulta. Nenhuma ação de cadastro está disponível.",
  );
  expect(screen.queryByRole("textbox")).toBeNull();
  expect(screen.queryByRole("button", { name: "Continuar" })).toBeNull();
  expect(
    screen.queryByRole("button", { name: "Gerar novo código" }),
  ).toBeNull();
  expect(client.create).not.toHaveBeenCalled();
});
