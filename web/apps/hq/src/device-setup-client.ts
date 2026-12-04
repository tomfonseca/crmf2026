import { createAppClient, type AppComponents } from "@crmf/api-client";
import { createAuthClient } from "@crmf/auth";
import { isStoreID, StoreFailure } from "./stores-client";
export type DeviceRegistration = AppComponents["schemas"]["DeviceRegistration"];
export type DeviceRegistrationPage =
  AppComponents["schemas"]["DeviceRegistrationPage"];
export type DeviceEnrollmentInput =
  AppComponents["schemas"]["DeviceEnrollmentInput"];
export type DeviceEnrollmentReceipt =
  AppComponents["schemas"]["DeviceEnrollmentReceipt"];
export type DeviceSetupProfile = AppComponents["schemas"]["DeviceSetupProfile"];
export type DevicePairingMetadata =
  AppComponents["schemas"]["DevicePairingMetadata"];
export type DevicePairingRenewalInput =
  AppComponents["schemas"]["DevicePairingRenewalInput"];
export interface DeviceSetupClient {
  cancel(store: string, device: string, signal: AbortSignal): Promise<void>;
  pairing(
    store: string,
    device: string,
    signal: AbortSignal,
  ): Promise<DevicePairingMetadata>;
  renewPairing(
    store: string,
    device: string,
    input: DevicePairingRenewalInput,
    signal: AbortSignal,
  ): Promise<DeviceEnrollmentReceipt>;
  list(
    store: string,
    after: string,
    signal: AbortSignal,
  ): Promise<DeviceRegistrationPage>;
  create(
    store: string,
    input: DeviceEnrollmentInput,
    signal: AbortSignal,
  ): Promise<DeviceEnrollmentReceipt>;
  profile(
    store: string,
    device: string,
    signal: AbortSignal,
  ): Promise<DeviceSetupProfile>;
}
function integer(
  value: unknown,
  min: number,
  max = Number.MAX_SAFE_INTEGER,
): value is number {
  return (
    typeof value === "number" &&
    Number.isSafeInteger(value) &&
    value >= min &&
    value <= max
  );
}
function inventoryValid(v: AppComponents["schemas"]["MachineInventory"]) {
  if (
    !v ||
    v.schema_version !== 1 ||
    !(v.memory_bytes === null || integer(v.memory_bytes, 1))
  )
    return false;
  if (
    v.os !== null &&
    (!v.os ||
      typeof v.os.name !== "string" ||
      !v.os.name ||
      v.os.name.length > 100 ||
      typeof v.os.version !== "string" ||
      !v.os.version ||
      v.os.version.length > 64 ||
      !["amd64", "386"].includes(v.os.architecture))
  )
    return false;
  if (
    v.processor !== null &&
    (!v.processor ||
      !(
        v.processor.model === null ||
        (typeof v.processor.model === "string" &&
          v.processor.model.length > 0 &&
          v.processor.model.length <= 100)
      ) ||
      !integer(v.processor.logical_processors, 1, 4096) ||
      !(
        v.processor.physical_cores === null ||
        integer(v.processor.physical_cores, 1, v.processor.logical_processors)
      ))
  )
    return false;
  if (v.volumes === null) return true;
  if (!Array.isArray(v.volumes) || v.volumes.length > 26) return false;
  const units = new Set<string>();
  for (const volume of v.volumes) {
    if (
      !volume ||
      !/^[A-Z]:$/.test(volume.unit) ||
      units.has(volume.unit) ||
      !integer(volume.total_bytes, 1) ||
      !integer(volume.used_bytes, 0) ||
      !integer(volume.free_bytes, 0) ||
      volume.used_bytes !== volume.total_bytes - volume.free_bytes
    )
      return false;
    units.add(volume.unit);
  }
  return true;
}
function registration(d: DeviceRegistration, store: string) {
  return (
    !!d &&
    Object.keys(d).every((key) =>
      [
        "id",
        "store_id",
        "name",
        "source_store",
        "status",
        "created_at",
        "paired_at",
        "pairing_expires_at",
        "agent_version",
        "last_contact_at",
        "inventory",
      ].includes(key),
    ) &&
    isStoreID(d.id) &&
    d.store_id === store &&
    typeof d.name === "string" &&
    d.name.length > 0 &&
    [...d.name].length <= 100 &&
    ["pending", "paired", "active", "cancelled", "revoked"].includes(
      d.status,
    ) &&
    Number.isFinite(Date.parse(d.created_at)) &&
    (d.paired_at === undefined || Number.isFinite(Date.parse(d.paired_at))) &&
    (d.pairing_expires_at === undefined ||
      Number.isFinite(Date.parse(d.pairing_expires_at))) &&
    (d.last_contact_at === undefined ||
      Number.isFinite(Date.parse(d.last_contact_at))) &&
    (d.agent_version === undefined ||
      (typeof d.agent_version === "string" &&
        d.agent_version.length > 0 &&
        d.agent_version.length <= 96)) &&
    (d.inventory === undefined || inventoryValid(d.inventory)) &&
    (d.source_store === undefined || integer(d.source_store, 1, 2147483647))
  );
}
export function createDeviceSetupClient(
  base: string,
  development = false,
): DeviceSetupClient {
  createAuthClient(base, "platform", development);
  const api = createAppClient(new URL(base).origin);
  function opts(signal: AbortSignal) {
    return {
      credentials: "include" as const,
      cache: "no-store" as const,
      signal: AbortSignal.any([signal, AbortSignal.timeout(12000)]),
    };
  }
  function path(id: string) {
    if (!isStoreID(id)) throw new StoreFailure(400);
    return { id };
  }
  async function guard<T>(f: () => Promise<T>): Promise<T> {
    try {
      return await f();
    } catch (e) {
      if (e instanceof StoreFailure) throw e;
      throw new StoreFailure(0);
    }
  }
  return {
    cancel: (store, device, signal) =>
      guard(async () => {
        if (!isStoreID(device)) throw new StoreFailure(400);
        const r = await api.DELETE(
          "/v1/hq/stores/{id}/enrollments/{device_id}",
          {
            ...opts(signal),
            params: {
              path: { ...path(store), device_id: device },
              header: { "X-CRMF-Request": "1" },
            },
          },
        );
        if (r.response.status !== 204)
          throw new StoreFailure(r.response.status, r.error?.type);
      }),
    pairing: (store, device, signal) =>
      guard(async () => {
        if (!isStoreID(device)) throw new StoreFailure(400);
        const r = await api.GET(
          "/v1/hq/stores/{id}/enrollments/{device_id}/pairing",
          {
            ...opts(signal),
            params: { path: { ...path(store), device_id: device } },
          },
        );
        if (!r.response.ok)
          throw new StoreFailure(r.response.status, r.error?.type);
        const p = r.data;
        if (
          !p ||
          Object.keys(p).some(
            (k) => !["device_id", "pairing_id", "expires_at"].includes(k),
          ) ||
          p.device_id !== device ||
          !isStoreID(p.pairing_id) ||
          !Number.isFinite(Date.parse(p.expires_at))
        )
          throw new StoreFailure(502);
        return p;
      }),
    renewPairing: (store, device, input, signal) =>
      guard(async () => {
        if (
          !isStoreID(device) ||
          !isStoreID(input.previous_pairing_id) ||
          !integer(input.store_version, 1, 2147483647)
        )
          throw new StoreFailure(400);
        const r = await api.POST(
          "/v1/hq/stores/{id}/enrollments/{device_id}/pairing",
          {
            ...opts(signal),
            params: {
              path: { ...path(store), device_id: device },
              header: { "X-CRMF-Request": "1" },
            },
            body: input,
          },
        );
        if (r.response.status !== 201)
          throw new StoreFailure(r.response.status, r.error?.type);
        const p = r.data;
        if (
          !p ||
          Object.keys(p).some(
            (k) => !["device", "code", "delivery_status"].includes(k),
          ) ||
          !registration(p.device, store) ||
          p.device.id !== device ||
          p.device.status !== "pending" ||
          !p.device.pairing_expires_at ||
          !/^[A-Za-z0-9]{8}$/.test(p.code) ||
          p.delivery_status !== "not_requested"
        )
          throw new StoreFailure(502);
        return p;
      }),
    list: (store, after, signal) =>
      guard(async () => {
        if (after && !isStoreID(after)) throw new StoreFailure(400);
        const r = await api.GET("/v1/hq/stores/{id}/enrollments", {
          ...opts(signal),
          params: { path: path(store), query: after ? { after } : undefined },
        });
        if (!r.response.ok)
          throw new StoreFailure(r.response.status, r.error?.type);
        const p = r.data;
        if (
          !p ||
          !Array.isArray(p.items) ||
          p.items.length > 100 ||
          typeof p.email_available !== "boolean" ||
          Object.keys(p).some(
            (key) => !["items", "next_cursor", "email_available"].includes(key),
          )
        )
          throw new StoreFailure(502);
        let previous = after;
        for (const d of p.items) {
          if (!registration(d, store) || d.id <= previous)
            throw new StoreFailure(502);
          previous = d.id;
        }
        if (
          p.next_cursor !== undefined &&
          (p.items.length !== 100 || p.next_cursor !== previous)
        )
          throw new StoreFailure(502);
        return p;
      }),
    create: (store, input, signal) =>
      guard(async () => {
        const r = await api.POST("/v1/hq/stores/{id}/enrollments", {
          ...opts(signal),
          params: { path: path(store), header: { "X-CRMF-Request": "1" } },
          body: input,
        });
        if (r.response.status !== 201)
          throw new StoreFailure(
            r.response.status,
            r.error?.type,
            r.error && "conflict" in r.error ? r.error.conflict : undefined,
          );
        const p = r.data;
        if (
          !p ||
          !registration(p.device, store) ||
          p.device.status !== "pending" ||
          !/^[A-Za-z0-9]{8}$/.test(p.code) ||
          !["not_requested", "accepted", "unconfirmed"].includes(
            p.delivery_status,
          )
        )
          throw new StoreFailure(502);
        return p;
      }),
    profile: (store, device, signal) =>
      guard(async () => {
        if (!isStoreID(device)) throw new StoreFailure(400);
        const r = await api.GET(
          "/v1/hq/stores/{id}/enrollments/{device_id}/profile",
          {
            ...opts(signal),
            params: { path: { ...path(store), device_id: device } },
          },
        );
        if (!r.response.ok)
          throw new StoreFailure(r.response.status, r.error?.type);
        const p = r.data;
        if (
          !p ||
          !(
            (p.schema_version === 1 && p.source_store === undefined) ||
            (p.schema_version === 2 && integer(p.source_store, 1, 2147483647))
          ) ||
          p.expected_device_id !== device ||
          p.expected_store_id !== store ||
          !isStoreID(p.expected_tenant_id) ||
          p.erp !== "linx_big" ||
          !Number.isInteger(p.interval_seconds) ||
          p.interval_seconds < 60 ||
          p.interval_seconds > 86400
        )
          throw new StoreFailure(502);
        for (const raw of [
          p.origin,
          ...(p.download_url !== undefined ? [p.download_url] : []),
        ]) {
          if (typeof raw !== "string" || !raw) throw new StoreFailure(502);
          const url = new URL(raw);
          if (
            url.protocol !== "https:" ||
            url.username ||
            url.password ||
            url.search ||
            url.hash
          )
            throw new StoreFailure(502);
        }
        return p;
      }),
  };
}
