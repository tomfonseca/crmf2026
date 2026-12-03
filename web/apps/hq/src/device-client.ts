import { createAppClient, type AppComponents } from "@crmf/api-client";
import { createAuthClient } from "@crmf/auth";
import { isStoreID, StoreFailure } from "./stores-client";
import {
  createDeviceSetupClient,
  type DeviceSetupClient,
} from "./device-setup-client";
export type StoreDevice = AppComponents["schemas"]["StoreDevice"];
export type DevicePage = { items: StoreDevice[]; next_cursor?: string };
export interface DeviceClient {
  setup?: DeviceSetupClient;
  list(id: string, after: string, signal: AbortSignal): Promise<DevicePage>;
  revoke(id: string, device: string, signal: AbortSignal): Promise<void>;
}
export function deviceMessage(e: unknown) {
  if (e instanceof StoreFailure) {
    if (e.status === 401) return "Sua sessão expirou. Entre novamente.";
    if (e.status === 403)
      return "Seu papel não permite esta operação com dispositivos.";
    if (e.status === 409)
      return "O dispositivo mudou ou já foi revogado. Atualize antes de continuar.";
  }
  return "Não foi possível confirmar a operação. Atualize os dispositivos antes de tentar novamente.";
}
function checked(
  value: DevicePage | undefined,
  id: string,
  after: string,
): DevicePage {
  if (
    !value ||
    Object.keys(value).some((k) => k !== "items" && k !== "next_cursor") ||
    !Array.isArray(value.items) ||
    value.items.length > 100
  )
    throw new StoreFailure(502);
  let previous = after;
  for (const d of value.items) {
    if (
      !d ||
      Object.keys(d).some(
        (k) =>
          !["id", "store_id", "status", "paired_at", "revoked_at"].includes(k),
      ) ||
      !isStoreID(d.id) ||
      d.store_id !== id ||
      d.id <= previous ||
      !["active", "revoked"].includes(d.status) ||
      typeof d.paired_at !== "string" ||
      !Number.isFinite(Date.parse(d.paired_at)) ||
      (d.revoked_at !== undefined &&
        (typeof d.revoked_at !== "string" ||
          !Number.isFinite(Date.parse(d.revoked_at)))) ||
      (d.status === "active" && d.revoked_at !== undefined)
    )
      throw new StoreFailure(502);
    previous = d.id;
  }
  if (
    value.next_cursor !== undefined &&
    (!isStoreID(value.next_cursor) ||
      value.items.length !== 100 ||
      value.next_cursor !== previous)
  )
    throw new StoreFailure(502);
  return value;
}
export function createDeviceClient(
  base: string,
  development = false,
  // The only pairing flow: on unless a build explicitly turns it off.
  setupEnabled = import.meta.env.VITE_DEVICE_SETUP_ENABLED !== "0",
): DeviceClient {
  createAuthClient(base, "platform", development);
  const api = createAppClient(new URL(base).origin);
  const opts = (signal: AbortSignal) => ({
    credentials: "include" as const,
    cache: "no-store" as const,
    signal: AbortSignal.any([signal, AbortSignal.timeout(12000)]),
  });
  const path = (id: string) => {
    if (!isStoreID(id)) throw new StoreFailure(400);
    return { id };
  };
  async function guard<T>(f: () => Promise<T>): Promise<T> {
    try {
      return await f();
    } catch (e) {
      if (e instanceof StoreFailure) throw e;
      throw new StoreFailure(0);
    }
  }
  return {
    setup: setupEnabled
      ? createDeviceSetupClient(base, development)
      : undefined,
    list: (id, after, signal) =>
      guard(async () => {
        if (after && !isStoreID(after)) throw new StoreFailure(400);
        const r = await api.GET("/v1/hq/stores/{id}/devices", {
          ...opts(signal),
          params: { path: path(id), query: after ? { after } : undefined },
        });
        if (!r.response.ok)
          throw new StoreFailure(r.response.status, r.error?.type);
        return checked(r.data, id, after);
      }),
    revoke: (id, device, signal) =>
      guard(async () => {
        if (!isStoreID(device)) throw new StoreFailure(400);
        const r = await api.DELETE("/v1/hq/stores/{id}/devices/{device_id}", {
          ...opts(signal),
          params: {
            path: { ...path(id), device_id: device },
            header: { "X-CRMF-Request": "1" },
          },
        });
        if (r.response.status !== 204)
          throw new StoreFailure(r.response.status, r.error?.type);
      }),
  };
}
