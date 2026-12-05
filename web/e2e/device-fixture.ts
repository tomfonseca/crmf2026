import { expect, type Page } from "@playwright/test";
import type { AppComponents } from "../packages/api-client/src/index";

type Schema = AppComponents["schemas"];
export const deviceOrigin = "http://localhost:5177";
export const deviceTime = new Date("2026-12-01T12:00:00Z");
export const storeId = "00000000-0000-7000-8000-000000000001";
export const spareNetworkId = "00000000-0000-7000-8000-000000000004";
export const store = {
  id: storeId,
  tenant_id: storeId,
  network_slug: "synthetic",
  network_name: "Rede sintética",
  cnpj: "00000000000191",
  code: "S1",
  name: "Loja sintética",
  city: "",
  uf: "",
  timezone: "America/Sao_Paulo",
  erp: "linx_big",
  status: "active",
  version: 1,
};
export const deviceName = "Servidor sintético";
export const pairingCode = "Kq7Xm2Dp";
const inventory: Schema["MachineInventory"] = {
  schema_version: 1,
  os: {
    name: "Windows sintético",
    version: "10.0.12345",
    architecture: "amd64",
  },
  processor: {
    model: "CPU sintética",
    physical_cores: 4,
    logical_processors: 8,
  },
  memory_bytes: 8_000_000_000,
  volumes: [
    {
      unit: "C:",
      total_bytes: 100_000_000_000,
      used_bytes: 40_000_000_000,
      free_bytes: 60_000_000_000,
    },
  ],
};
const network: Schema["Network"] = {
  id: storeId,
  slug: "synthetic",
  legal_name: store.network_name,
  cnpj: store.cnpj,
  plan_id: storeId,
  plan_name: "Plano sintético",
  status: "active",
  provision_status: "ready",
  schema_version: 1,
  generation: 1,
};

/** Closed HTTP model shared by the device specs, never a production fallback. */
export async function installDeviceFixture(
  page: Page,
  {
    support = false,
    active = false,
    agentVersion = "1.4.2",
    sourceStore = 12,
    observedAt = deviceTime.toISOString(),
  } = {},
) {
  let current: Schema["DeviceRegistration"] | undefined;
  const history: Schema["DeviceRegistration"][] = [];
  const requests: string[] = [],
    writes: string[] = [],
    unexpected: string[] = [];
  let issued = 0,
    source: number | undefined;
  const model = {
    requests,
    writes,
    unexpected,
    failOverview: false,
    sync: {} as Partial<Schema["DeviceSyncDetail"]>,
    batches: {} as Record<string, Schema["DeviceBatchDetail"]>,
    batchStatus: 200,
    pair() {
      expect(current?.status).toBe("pending");
      current = {
        ...current!,
        status: "active",
        paired_at: observedAt,
        last_contact_at: observedAt,
        agent_version: agentVersion,
        inventory,
      };
    },
  };
  function reserve(): Schema["DeviceRegistration"] {
    issued++;
    source = sourceStore;
    return {
      id: `00000000-0000-7000-8000-${String(issued + 1).padStart(12, "0")}`,
      store_id: storeId,
      name: deviceName,
      source_store: source,
      status: "pending",
      created_at: observedAt,
      pairing_expires_at: "2026-12-04T12:00:00Z",
    };
  }
  if (active) {
    current = reserve();
    model.pair();
  }
  await page.route("**/v1/**", async (route) => {
    const request = route.request(),
      url = new URL(request.url()),
      path = url.pathname,
      method = request.method();
    const enrollment = `/v1/hq/stores/${storeId}/enrollments`;
    const devices = `/v1/hq/stores/${storeId}/devices`;
    const methods = new Map<string, string[]>([
      ["/v1/hq/me", ["GET"]],
      ["/v1/hq/tenants", ["GET"]],
      ["/v1/hq/devices/overview", ["GET"]],
      [`/v1/hq/stores/${storeId}`, ["GET"]],
      [enrollment, support ? ["GET"] : ["GET", "POST"]],
      [devices, ["GET"]],
    ]);
    if (current) {
      methods.set(`${devices}/${current.id}/sync`, ["GET"]);
      for (const id of Object.keys(model.batches))
        methods.set(`${devices}/${current.id}/batches/${id}`, ["GET"]);
      if (!support) methods.set(`${enrollment}/${current.id}`, ["DELETE"]);
    }
    const intended =
      method === "OPTIONS"
        ? request.headers()["access-control-request-method"]
        : method;
    requests.push(`${method} ${path}`);
    if (
      url.origin !== "http://localhost:8080" ||
      !methods.get(path)?.includes(intended)
    ) {
      unexpected.push(`${method} ${url.href}`);
      throw new Error(
        "Unexpected synthetic request: " + method + " " + url.href,
      );
    }
    if (path !== "/v1/hq/devices/overview") expect(url.search).toBe("");
    const headers = {
      "Access-Control-Allow-Origin": deviceOrigin,
      "Access-Control-Allow-Credentials": "true",
      "Access-Control-Allow-Methods": methods.get(path)!.join(", "),
      "Access-Control-Allow-Headers": "Content-Type, X-CRMF-Request",
      "Cache-Control": "no-store",
    };
    if (method === "OPTIONS") return route.fulfill({ status: 204, headers });
    const json = (body: unknown, status = 200) =>
      route.fulfill({ status, headers, json: body });
    if (method !== "GET") {
      writes.push(`${method} ${path}`);
      expect(request.headers()["x-crmf-request"]).toBe("1");
    }
    if (path === "/v1/hq/me")
      return json({
        user_id: storeId,
        realm: "platform",
        store_ids: [],
        grants: [{ role: support ? "platform_support" : "platform_admin" }],
      });
    if (path === "/v1/hq/tenants") {
      expect([...url.searchParams.keys()].every((k) => k === "after")).toBe(
        true,
      );
      return json({
        items: [
          network,
          {
            ...network,
            id: spareNetworkId,
            slug: "spare",
            legal_name: "Rede sem lojas",
          },
        ],
      });
    }
    if (path === "/v1/hq/devices/overview") {
      expect(
        [...url.searchParams.keys()].every((k) =>
          ["tenant_id", "q", "status", "cursor"].includes(k),
        ),
      ).toBe(true);
      const tenant = url.searchParams.get("tenant_id"),
        status = url.searchParams.get("status");
      expect([storeId, spareNetworkId]).toContain(tenant);
      expect(["all", "attention", "pending", "revoked"]).toContain(status);
      expect(url.searchParams.get("cursor")).toBe("");
      if (model.failOverview) return json({ type: "store_unavailable" }, 503);
      const paired = current?.status === "active";
      const row: Schema["DeviceOverviewRow"] = {
        store: { id: storeId, code: store.code, name: store.name },
        source_store: source,
        device: current
          ? {
              id: current.id,
              name: current.name,
              status: paired ? "active" : "pending",
              agent_version: current.agent_version,
              last_contact_at: current.last_contact_at,
              os: paired ? inventory.os!.name : undefined,
            }
          : { status: "none" },
        revoked_count: 0,
        sync_state: paired ? "ok" : current ? "pending" : "none",
        inspection_count: 0,
        pairing_expires_at: current?.pairing_expires_at,
        interval_seconds: paired ? 30 : undefined,
        realtime: paired,
        data_age_seconds: paired ? 14 : undefined,
      };
      const matching =
        tenant === storeId &&
        (!url.searchParams.get("q") ||
          `${store.name} ${deviceName} 12`
            .toLowerCase()
            .includes(url.searchParams.get("q")!.toLowerCase())) &&
        (status === "all" ||
          (status === "pending" && current?.status === "pending"));
      return json({
        items: matching ? [row] : [],
        counters: {
          ok: tenant === storeId && paired ? 1 : 0,
          late: 0,
          no_contact: 0,
          pending: tenant === storeId && current?.status === "pending" ? 1 : 0,
          inspection: 0,
          all: tenant === storeId ? 1 : 0,
          attention: 0,
          revoked: 0,
        },
      } satisfies Schema["DeviceOverview"]);
    }
    if (path === `/v1/hq/stores/${storeId}`) return json(store);
    if (path === enrollment && method === "GET")
      return json({
        // Enrollment pages are ordered by identity, including cancelled reservations.
        items: [...(current ? [current] : []), ...history].sort((a, b) =>
          a.id.localeCompare(b.id),
        ),
        email_available: false,
      } satisfies Schema["DeviceRegistrationPage"]);
    if (path === enrollment && method === "POST") {
      expect(current).toBeUndefined();
      expect(request.postDataJSON()).toEqual({
        name: deviceName,
        source_store: 12,
        store_version: 1,
        send_email: false,
        copy_network: false,
      });
      current = reserve();
      return json(
        {
          device: current,
          code: pairingCode,
          delivery_status: "not_requested",
        } satisfies Schema["DeviceEnrollmentReceipt"],
        201,
      );
    }
    if (method === "DELETE") {
      expect(current?.status).toBe("pending");
      expect(request.postData()).toBeNull();
      history.unshift({ ...current!, status: "cancelled" });
      current = undefined;
      return route.fulfill({ status: 204, headers });
    }
    if (path === devices)
      return json({
        items:
          current?.status === "active"
            ? [
                {
                  id: current.id,
                  store_id: storeId,
                  name: current.name,
                  status: "active",
                  paired_at: current.paired_at!,
                } satisfies Schema["StoreDevice"],
              ]
            : [],
      });
    const batch = Object.values(model.batches).find(
      (b) => path === `${devices}/${current?.id}/batches/${b.id}`,
    );
    if (batch)
      return json(
        model.batchStatus === 200 ? batch : { type: "store_unavailable" },
        model.batchStatus,
      );
    if (path === `${devices}/${current?.id}/sync`) {
      expect(current?.status).toBe("active");
      return json({
        sync_state: "ok",
        inspection_count: 0,
        plan_name: network.plan_name,
        realtime: true,
        interval_seconds: 30,
        data_age_seconds: 14,
        mode: "delta",
        cycles: "aapap",
        last_cycle_at: deviceTime.toISOString(),
        last_cycle_ms: 1200,
        next_cycle_at: "2026-12-01T12:00:30Z",
        spool_volume: "C:",
        batches: [
          {
            id: "synthetic-batch",
            received_at: deviceTime.toISOString(),
            type: "delta",
            window_from: "2026-12-01",
            window_to: "2026-12-01",
            rows: 12,
            status: "applied",
          },
        ],
        ...model.sync,
      } satisfies Schema["DeviceSyncDetail"]);
    }
    throw new Error("Unhandled declared route: " + method + " " + path);
  });
  return model;
}
