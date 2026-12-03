import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { expect, test, vi } from "vitest";
import { DeviceDetail, ago, deviceHealth } from "./DeviceDetail";
import type { HQStore } from "./stores-client";
import type {
  DeviceRegistration,
  DeviceSetupClient,
} from "./device-setup-client";
import type { DeviceClient } from "./device-client";

const store: HQStore = {
  id: "00000000-0000-7000-8000-000000000001",
  tenant_id: "00000000-0000-7000-8000-000000000002",
  code: "331",
  name: "HIPER 331",
  network_name: "Rede Farma Exemplo",
  network_slug: "farma-exemplo",
  cnpj: "00000000000191",
  city: "",
  uf: "",
  timezone: "America/Sao_Paulo",
  erp: "linx_big",
  status: "active",
  version: 1,
};
const now = Date.parse("2026-12-03T12:00:00Z");
const device: DeviceRegistration = {
  id: "00000000-0000-7000-8000-000000000003",
  store_id: store.id,
  name: "Servidor da loja",
  source_store: 12,
  status: "active",
  created_at: "2026-11-29T12:00:00Z",
  paired_at: "2026-11-29T12:30:00Z",
  agent_version: "0.2.1",
  last_contact_at: new Date(Date.now() - 60_000).toISOString(),
};

test("health follows heartbeat age and registration status", () => {
  expect(deviceHealth({ ...device, status: "pending" }, now).tone).toBe("warn");
  expect(deviceHealth({ ...device, status: "revoked" }, now).tone).toBe(
    "danger",
  );
  expect(
    deviceHealth({ ...device, last_contact_at: undefined }, now).text,
  ).toMatch(/sem heartbeat/);
  expect(
    deviceHealth(
      { ...device, last_contact_at: new Date(now - 4 * 60_000).toISOString() },
      now,
    ),
  ).toEqual({ tone: "ok", text: "Saudável. Último heartbeat há 4 min." });
  expect(
    deviceHealth(
      {
        ...device,
        last_contact_at: new Date(now - 2 * 3600_000).toISOString(),
      },
      now,
    ),
  ).toEqual({ tone: "danger", text: "Offline. Último heartbeat há 2 h." });
  expect(ago(new Date(now - 10_000).toISOString(), now)).toBe("agora");
});

function setup(writable = true) {
  const setupClient: DeviceSetupClient = {
    list: vi.fn(async () => ({ items: [device], email_available: false })),
    create: vi.fn(),
    profile: vi.fn(),
    pairing: vi.fn(),
    renewPairing: vi.fn(),
  };
  const devices: DeviceClient = {
    list: vi.fn(),
    revoke: vi.fn(async () => undefined),
  };
  render(
    <QueryClientProvider
      client={
        new QueryClient({
          defaultOptions: { queries: { retry: false, gcTime: 0 } },
        })
      }
    >
      <DeviceDetail
        store={store}
        deviceId={device.id}
        setup={setupClient}
        devices={devices}
        canWrite={writable}
        navigate={vi.fn()}
        onExpired={vi.fn()}
      />
    </QueryClientProvider>,
  );
  return devices;
}

test("shows the registered device with health, ERP store and agent version", async () => {
  setup();
  expect(
    await screen.findByRole("heading", { level: 1, name: "Servidor da loja" }),
  ).toBeVisible();
  expect(screen.getByText(/^Saudável\./)).toBeVisible();
  expect(screen.getByText("12")).toBeVisible();
  expect(screen.getByText("agente 0.2.1")).toBeVisible();
  expect(
    screen.getByText("Nenhum lote de vendas recebido ainda."),
  ).toBeVisible();
});

test("revocation requires typing the device name and calls the API once", async () => {
  const devices = setup();
  fireEvent.click(await screen.findByRole("button", { name: "Revogar" }));
  const confirm = screen.getByRole("button", { name: "Revogar dispositivo" });
  expect(confirm).toBeDisabled();
  fireEvent.change(screen.getByRole("textbox"), {
    target: { value: device.name },
  });
  fireEvent.click(confirm);
  await waitFor(() => expect(devices.revoke).toHaveBeenCalledTimes(1));
  expect(devices.revoke).toHaveBeenCalledWith(
    store.id,
    device.id,
    expect.any(AbortSignal),
  );
});

test("support cannot revoke", async () => {
  setup(false);
  await screen.findByRole("heading", { level: 1, name: "Servidor da loja" });
  expect(screen.queryByRole("button", { name: "Revogar" })).toBeNull();
});
