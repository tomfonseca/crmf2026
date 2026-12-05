// Imported only by the development preview and tests, never by the workspace.
import type { NetworkClient } from "./networks-client";
import type { StoreClient, HQStore } from "./stores-client";
import type { DeviceClient } from "./device-client";
import type { DeviceRegistration } from "./device-setup-client";
import type {
  DeviceOverview,
  DeviceSync,
  DeviceSyncClient,
  SyncState,
} from "./device-sync-client";
export const developmentStore: HQStore = {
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
export const developmentDevice: DeviceRegistration = {
  id: "00000000-0000-7000-8000-000000000003",
  store_id: developmentStore.id,
  name: "Servidor da loja",
  source_store: 12,
  status: "active",
  created_at: "2026-11-12T19:40:00Z",
  paired_at: "2026-11-12T19:40:00Z",
  agent_version: "1.4.2",
  last_contact_at: new Date().toISOString(),
  inventory: {
    schema_version: 1,
    os: { name: "Windows Server", version: "2019", architecture: "amd64" },
    memory_bytes: 16e9,
    processor: {
      model: "Intel Xeon E-2236",
      physical_cores: 6,
      logical_processors: 12,
    },
    volumes: [
      { unit: "C:", total_bytes: 100e9, used_bytes: 52e9, free_bytes: 48e9 },
    ],
  },
};
export function developmentOverview(): DeviceOverview {
  return {
    counters: {
      ok: 38,
      late: 3,
      no_contact: 1,
      pending: 2,
      inspection: 1,
      all: 44,
      attention: 5,
      revoked: 3,
    },
    items: (
      [
        "ok",
        "late",
        "no_contact",
        "initial",
        "inspection",
        "pending",
        "none",
      ] as SyncState[]
    ).map((state, i) => ({
      store: {
        id:
          i === 0
            ? developmentStore.id
            : `00000000-0000-7000-8000-${String(i + 10).padStart(12, "0")}`,
        code: String(i === 0 ? 331 : i),
        name: i === 0 ? "HIPER 331" : `Loja ${String(i).padStart(4, "0")}`,
        timezone: "America/Sao_Paulo",
      },
      source_store: i + 12,
      device:
        state === "none"
          ? { status: "none" }
          : {
              id: developmentDevice.id,
              name: i === 0 ? developmentDevice.name : `Servidor da loja ${i}`,
              status: state === "pending" ? "pending" : "active",
              agent_version: "1.4.2",
              os: "Windows Server 2019",
              last_contact_at: new Date(Date.now() - 9000).toISOString(),
            },
      revoked_count: i === 0 ? 1 : 0,
      sync_state: state,
      data_age_seconds:
        state === "late" ? 120 : state === "ok" ? 14 : undefined,
      interval_seconds: 30,
      realtime: true,
      history_percent: state === "initial" ? 62 : undefined,
      inspection_count: state === "inspection" ? 1 : 0,
    })),
  };
}
export function developmentSync(): DeviceSync {
  const date = (seconds: number) =>
    new Date(Date.now() - seconds * 1000).toISOString();
  return {
    sync_state: "ok",
    plan_name: "Plano B",
    realtime: true,
    inspection_count: 0,
    interval_seconds: 30,
    mode: "delta",
    last_cycle_at: date(9),
    last_cycle_ms: 1200,
    next_cycle_at: date(-21),
    data_age_seconds: 14,
    data_through: date(14),
    hour_check: { state: "ok", hour: date(3600) },
    cycles: "paapaapaapaapaapaapaapaapaapaapaapaapaap",
    spool_volume: "C:",
    erp_last_read_at: date(9),
    batches: [
      {
        id: "batch-1",
        received_at: date(9),
        type: "delta",
        window_from: date(69).slice(0, 10),
        window_to: date(9).slice(0, 10),
        rows: 12,
        status: "applied",
      },
    ],
  };
}
export function createDevelopmentDevices() {
  let items = [structuredClone(developmentDevice)];
  const syncClient: DeviceSyncClient = {
    overview: async (input) => {
      const p = developmentOverview();
      p.items = p.items.filter(
        (r) =>
          (!input.q ||
            `${r.store.name} ${r.store.code}`
              .toLowerCase()
              .includes(input.q.toLowerCase())) &&
          (input.status !== "attention" ||
            ["late", "inspection", "no_contact"].includes(r.sync_state)) &&
          (input.status !== "pending" || r.sync_state === "pending") &&
          (input.status !== "revoked" || r.revoked_count > 0),
      );
      return p;
    },
    sync: async () => ({
      ...developmentSync(),
      revoked_at:
        items[0]?.status === "revoked" ? new Date().toISOString() : undefined,
    }),
    batch: async () => {
      throw new Error("Batch detail is not configured in this preview");
    },
    history: async () => items,
  };
  const devices: DeviceClient = {
    list: async () => ({ items: [] }),
    revoke: async () => {
      items = items.map((d) => ({ ...d, status: "revoked" }));
    },
    setup: {
      cancel: async (_store, device) => {
        items = items.map((d) =>
          d.id === device ? { ...d, status: "cancelled" } : d,
        );
      },
      list: async (store) => ({
        items: items.filter((d) => d.store_id === store),
        email_available: false,
      }),
      create: async (store, input) => {
        const d: DeviceRegistration = {
          ...developmentDevice,
          store_id: store,
          name: input.name,
          source_store: input.source_store,
          status: "pending",
          inventory: undefined,
          pairing_expires_at: new Date(Date.now() + 86400000).toISOString(),
        };
        items = [d];
        return {
          device: d,
          code: "Kq7Xm2Dp",
          delivery_status: "not_requested",
        };
      },
      profile: async () => {
        throw new Error("Installer distribution is not configured");
      },
      pairing: async () => ({
        device_id: developmentDevice.id,
        pairing_id: developmentStore.id,
        expires_at: new Date(Date.now() + 86400000).toISOString(),
      }),
      renewPairing: async () => ({
        device: items[0],
        code: "Kq7Xm2Dp",
        delivery_status: "not_requested",
      }),
    },
  };
  const stores: StoreClient = {
    list: async () => ({ items: [developmentStore] }),
    get: async (id) => ({
      ...developmentStore,
      id,
      name:
        developmentOverview().items.find((r) => r.store.id === id)?.store
          .name ?? developmentStore.name,
    }),
    create: async () => {
      throw new Error("Development only");
    },
    update: async () => {
      throw new Error("Development only");
    },
  };
  const networks: NetworkClient = {
    list: async () => ({
      items: [
        {
          id: developmentStore.tenant_id,
          plan_id: developmentStore.id,
          plan_name: "Plano B",
          slug: "farma-exemplo",
          legal_name: developmentStore.network_name,
          cnpj: "00000000000191",
          generation: 1,
          provision_status: "ready",
          schema_version: 1,
          status: "active",
        },
      ],
    }),
    create: async () => {
      throw new Error("Development only");
    },
    retry: async () => {
      throw new Error("Development only");
    },
    lookup: async () => {
      throw new Error("Development only");
    },
    updateProfile: async () => {
      throw new Error("Development only");
    },
  };
  return { devices, stores, networks, syncClient };
}
