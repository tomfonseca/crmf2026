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
      delivery_status: "accepted",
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
test("creates one named device with optional server-resolved mail copy and hides the code after acknowledgement", async () => {
  const client = setup();
  await screen.findByText("Nenhum dispositivo cadastrado nesta loja.");
  fireEvent.click(screen.getByRole("button", { name: "Novo dispositivo" }));
  fireEvent.change(
    screen.getByRole("textbox", { name: "Nome do dispositivo" }),
    { target: { value: device.name } },
  );
  expect(screen.getByRole("checkbox", { name: /Enviar cópia/ })).toBeDisabled();
  fireEvent.click(screen.getByRole("checkbox", { name: /Enviar instruções/ }));
  fireEvent.click(screen.getByRole("checkbox", { name: /Enviar cópia/ }));
  fireEvent.click(screen.getByRole("button", { name: "Criar dispositivo" }));
  await screen.findByText("ABCDEFGH");
  expect(client.create).toHaveBeenCalledWith(
    store.id,
    {
      name: device.name,
      store_version: 1,
      send_email: true,
      copy_network: true,
    },
    expect.any(AbortSignal),
  );
  expect(client.create).toHaveBeenCalledTimes(1);
  expect(screen.getByText(/não confirma entrega na caixa/)).toBeVisible();
  fireEvent.click(
    screen.getByRole("button", { name: "Concluir e ocultar código" }),
  );
  await waitFor(() => expect(screen.queryByText("ABCDEFGH")).toBeNull());
});
test.each([undefined, "https://setup.synthetic.invalid/setup.exe"])(
  "manual setup does not invent a distribution link: %s",
  async (download_url) => {
    const client = setup();
    vi.mocked(client.profile).mockResolvedValue({
      schema_version: 2,
      source_store: 17,
      expected_device_id: device.id,
      expected_tenant_id: store.tenant_id,
      expected_store_id: store.id,
      device_name: device.name,
      store_name: store.name,
      network_name: store.network_name,
      origin: "https://api.synthetic.invalid",
      timezone: "America/Sao_Paulo",
      erp: "linx_big",
      interval_seconds: 5400,
      ...(download_url ? { download_url } : {}),
    });
    const create = URL.createObjectURL,
      revoke = URL.revokeObjectURL;
    URL.createObjectURL = vi.fn(() => "blob:synthetic");
    URL.revokeObjectURL = vi.fn();
    const click = vi
      .spyOn(HTMLAnchorElement.prototype, "click")
      .mockImplementation(() => {});
    try {
      await screen.findByText("Nenhum dispositivo cadastrado nesta loja.");
      fireEvent.click(screen.getByRole("button", { name: "Novo dispositivo" }));
      fireEvent.change(
        screen.getByRole("textbox", { name: "Nome do dispositivo" }),
        { target: { value: device.name } },
      );
      fireEvent.click(
        screen.getByRole("button", { name: "Criar dispositivo" }),
      );
      await screen.findByText("ABCDEFGH");
      fireEvent.click(
        screen.getByRole("button", { name: "Baixar perfil de instalação" }),
      );
      if (download_url)
        expect(
          await screen.findByRole("link", { name: "Baixar instalador .exe" }),
        ).toHaveAttribute("href", download_url);
      else {
        await screen.findByText(/não há instalador disponível para download/);
        expect(
          screen.queryByRole("link", { name: "Baixar instalador .exe" }),
        ).toBeNull();
      }
      await new Promise((resolve) => setTimeout(resolve, 1100));
    } finally {
      URL.createObjectURL = create;
      URL.revokeObjectURL = revoke;
      click.mockRestore();
    }
  },
);
test("ERP binding is explicit, bounded and not inferred from the store code", async () => {
  const client = setup();
  await screen.findByText("Nenhum dispositivo cadastrado nesta loja.");
  fireEvent.click(screen.getByRole("button", { name: "Novo dispositivo" }));
  fireEvent.change(
    screen.getByRole("textbox", { name: "Nome do dispositivo" }),
    { target: { value: device.name } },
  );
  const filial = screen.getByRole("textbox", { name: /Filial no ERP/ });
  expect(filial).toHaveValue("");
  for (const value of ["0", "-1", "01", "1.5", "2147483648"]) {
    fireEvent.change(filial, { target: { value } });
    expect(
      screen.getByRole("button", { name: "Criar dispositivo" }),
    ).toBeDisabled();
  }
  expect(client.create).not.toHaveBeenCalled();
  fireEvent.change(filial, { target: { value: "17" } });
  fireEvent.click(screen.getByRole("button", { name: "Criar dispositivo" }));
  await screen.findByText("ABCDEFGH");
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
});
test("an uncertain registration cannot be blindly resubmitted", async () => {
  const client = setup();
  vi.mocked(client.create).mockRejectedValue(new StoreFailure(0));
  await screen.findByText("Nenhum dispositivo cadastrado nesta loja.");
  fireEvent.click(screen.getByRole("button", { name: "Novo dispositivo" }));
  fireEvent.change(
    screen.getByRole("textbox", { name: "Nome do dispositivo" }),
    { target: { value: device.name } },
  );
  fireEvent.click(screen.getByRole("button", { name: "Criar dispositivo" }));
  await screen.findByText(/não repita a criação/);
  expect(
    screen.getByRole("button", { name: "Criar dispositivo" }),
  ).toBeDisabled();
  expect(client.create).toHaveBeenCalledTimes(1);
});
test("pending device prevents a second extractor; support cannot write and unknown is not zero", async () => {
  const client = setup([device], false);
  await screen.findByText(device.name);
  expect(screen.getByText("Aguardando pareamento")).toBeVisible();
  expect(screen.queryByRole("button", { name: "Novo dispositivo" })).toBeNull();
  expect(screen.getAllByText("Não informado")).toHaveLength(2);
  expect(
    screen.getByText("Inventário do servidor ainda não informado."),
  ).toBeVisible();
  expect(client.create).not.toHaveBeenCalled();
});
