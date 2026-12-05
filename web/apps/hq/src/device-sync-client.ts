import { createAppClient, type AppComponents } from "@crmf/api-client";
import { createAuthClient } from "@crmf/auth";
import {
  createDeviceSetupClient,
  type DeviceRegistration,
} from "./device-setup-client";
import { StoreFailure, isStoreID } from "./stores-client";

import {
  checkSyncDetails,
  checkedDeviceBatch,
  type DeviceBatch,
} from "./device-sync-details";

export type SyncState = AppComponents["schemas"]["DeviceSyncState"];
export type DeviceOverviewRow = AppComponents["schemas"]["DeviceOverviewRow"];
export type DeviceOverview = AppComponents["schemas"]["DeviceOverview"];
export type DeviceSync = AppComponents["schemas"]["DeviceSyncDetail"];
export type DeviceFilter = "all" | "attention" | "pending" | "revoked";
export interface DeviceSyncClient {
  overview(
    input: {
      tenant_id: string;
      q: string;
      status: DeviceFilter;
      cursor: string;
    },
    signal: AbortSignal,
  ): Promise<DeviceOverview>;
  sync(store: string, device: string, signal: AbortSignal): Promise<DeviceSync>;
  batch(
    store: string,
    device: string,
    batch: string,
    signal: AbortSignal,
  ): Promise<DeviceBatch>;
  history(
    store: string,
    signal: AbortSignal,
  ): Promise<(DeviceRegistration & { revoked_at?: string })[]>;
}
export function createDeviceSyncClient(
  base: string,
  development = false,
): DeviceSyncClient {
  createAuthClient(base, "platform", development);
  const api = createAppClient(new URL(base).origin);
  const app = createAppClient(new URL(base).origin);
  const setup = createDeviceSetupClient(base, development);
  const opts = (signal: AbortSignal) => ({
    credentials: "include" as const,
    cache: "no-store" as const,
    signal: AbortSignal.any([signal, AbortSignal.timeout(12000)]),
  });
  function ids(...values: string[]) {
    if (values.some((v) => !isStoreID(v))) throw new StoreFailure(400);
  }
  async function guard<T>(action: () => Promise<T>) {
    try {
      return await action();
    } catch (e) {
      if (e instanceof StoreFailure) throw e;
      throw new StoreFailure(0);
    }
  }
  return {
    overview: (input, signal) =>
      guard(async () => {
        ids(input.tenant_id);
        const r = await api.GET("/v1/hq/devices/overview", {
          ...opts(signal),
          params: { query: input },
        });
        if (!r.response.ok) throw new StoreFailure(r.response.status);
        const p = r.data;
        if (
          !p ||
          !Array.isArray(p.items) ||
          p.items.length > 50 ||
          !p.counters ||
          Object.values(p.counters).some(
            (n) => !Number.isSafeInteger(n) || n < 0,
          ) ||
          p.items.some(
            (row) =>
              !row.store ||
              !isStoreID(row.store.id) ||
              !(row.sync_state in syncLabels) ||
              !row.device ||
              !["none", "active", "pending"].includes(row.device.status) ||
              (row.device.status !== "none" && !isStoreID(row.device.id ?? "")),
          )
        )
          throw new StoreFailure(502);
        return p;
      }),
    batch: (store, device, batch, signal) =>
      guard(async () => {
        ids(store, device, batch);
        const r = await api.GET(
          "/v1/hq/stores/{id}/devices/{device_id}/batches/{batch_id}",
          {
            ...opts(signal),
            params: { path: { id: store, device_id: device, batch_id: batch } },
          },
        );
        if (!r.response.ok) throw new StoreFailure(r.response.status);
        return checkedDeviceBatch(r.data, batch);
      }),
    sync: (store, device, signal) =>
      guard(async () => {
        ids(store, device);
        const r = await api.GET("/v1/hq/stores/{id}/devices/{device_id}/sync", {
          ...opts(signal),
          params: { path: { id: store, device_id: device } },
        });
        if (!r.response.ok) throw new StoreFailure(r.response.status);
        const p = r.data;
        if (
          !p ||
          !(p.sync_state in syncLabels) ||
          !Array.isArray(p.batches) ||
          p.batches.length > 10 ||
          (p.cycles !== undefined && !/^[aprf]{0,40}$/.test(p.cycles))
        )
          throw new StoreFailure(502);
        checkSyncDetails(p);
        return p;
      }),
    history: (store, signal) =>
      guard(async () => {
        ids(store);
        const registrations: DeviceRegistration[] = [];
        let cursor = "";
        do {
          const p = await setup.list(store, cursor, signal);
          registrations.push(...p.items);
          if (p.next_cursor && p.next_cursor === cursor)
            throw new StoreFailure(502);
          cursor = p.next_cursor ?? "";
        } while (cursor);
        cursor = "";
        do {
          const r = await app.GET("/v1/hq/stores/{id}/devices", {
            ...opts(signal),
            params: {
              path: { id: store },
              query: cursor ? { after: cursor } : undefined,
            },
          });
          if (!r.response.ok) throw new StoreFailure(r.response.status);
          if (!r.data || !Array.isArray(r.data.items))
            throw new StoreFailure(502);
          for (const raw of r.data.items) {
            const d: AppComponents["schemas"]["StoreDevice"] = raw;
            if (d.store_id !== store || !isStoreID(d.id))
              throw new StoreFailure(502);
            const existing = registrations.find((x) => x.id === d.id);
            const normalized = {
              ...existing,
              ...d,
              name: d.name ?? existing?.name ?? d.id,
              created_at: existing?.created_at ?? d.paired_at,
            };
            if (existing) Object.assign(existing, normalized);
            else registrations.push(normalized);
          }
          if (r.data.next_cursor && r.data.next_cursor === cursor)
            throw new StoreFailure(502);
          cursor = r.data.next_cursor ?? "";
        } while (cursor);
        return registrations;
      }),
  };
}
export const syncLabels: Record<SyncState, [string, string]> = {
  none: ["—", "neutral"],
  pending: ["—", "neutral"],
  ok: ["Em dia", "ok"],
  late: ["Atrasado", "warn"],
  no_contact: ["Sem contato", "danger"],
  inspection: ["Em inspeção", "warn"],
  initial: ["Carga inicial", "neutral"],
};
export function duration(seconds?: number) {
  if (seconds === undefined) return "—";
  if (seconds < 60) return `${Math.floor(seconds)} s`;
  if (seconds < 3600) return `${Math.floor(seconds / 60)} min`;
  return `${Math.floor(seconds / 3600)} h`;
}
export function relative(value?: string) {
  return value
    ? `há ${duration(Math.max(0, (Date.now() - Date.parse(value)) / 1000))}`
    : "nunca";
}
