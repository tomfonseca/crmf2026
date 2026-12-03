import { createAppClient, type AppComponents } from "@crmf/api-client";
import { createAuthClient } from "@crmf/auth";
import { isStoreID, StoreFailure } from "./stores-client";

export type SalesBatch = AppComponents["schemas"]["HQSalesBatch"];
export type SalesBatchPage = { items: SalesBatch[]; truncated: boolean };
export type SalesBatchFilter = {
  from: string;
  to: string;
  tenantId?: string;
  storeId?: string;
};
export interface BatchClient {
  list(filter: SalesBatchFilter, signal: AbortSignal): Promise<SalesBatchPage>;
  get(id: string, signal: AbortSignal): Promise<SalesBatch>;
}

const keys = [
  "id",
  "tenant_id",
  "network_name",
  "store_id",
  "store_code",
  "store_name",
  "device_id",
  "device_name",
  "state",
  "received_at",
  "processed_at",
  "window_from",
  "window_to",
  "size_bytes",
  "row_count",
  "connector_version",
  "sha256",
];
const day = /^\d{4}-\d{2}-\d{2}$/;
const time = (v: unknown) =>
  typeof v === "string" && Number.isFinite(Date.parse(v));
const count = (v: unknown) =>
  typeof v === "number" && Number.isSafeInteger(v) && v >= 0;

export function checkedBatch(b: SalesBatch | undefined): SalesBatch {
  if (
    !b ||
    typeof b !== "object" ||
    Object.keys(b).some((k) => !keys.includes(k)) ||
    ![b.id, b.tenant_id, b.store_id, b.device_id].every(
      (id) => typeof id === "string" && isStoreID(id),
    ) ||
    ![
      b.network_name,
      b.store_code,
      b.store_name,
      b.device_name,
      b.connector_version,
    ].every((s) => typeof s === "string") ||
    !["receiving", "received", "processed"].includes(b.state) ||
    !time(b.received_at) ||
    (b.processed_at !== undefined && !time(b.processed_at)) ||
    (b.state === "processed") !== (b.processed_at !== undefined) ||
    !(b.window_from === "" || day.test(b.window_from)) ||
    !(b.window_to === "" || day.test(b.window_to)) ||
    !count(b.size_bytes) ||
    !count(b.row_count) ||
    typeof b.sha256 !== "string" ||
    !/^[0-9a-f]{64}$/.test(b.sha256)
  )
    throw new StoreFailure(502);
  return b;
}

export function batchMessage(e: unknown) {
  if (e instanceof StoreFailure) {
    if (e.status === 401) return "Sua sessão expirou. Entre novamente.";
    if (e.status === 403) return "Seu papel não permite consultar os envios.";
    if (e.status === 404) return "Lote não encontrado.";
    if (e.status === 400) return "Período inválido. Use no máximo 31 dias.";
  }
  return "Não foi possível carregar os envios. Tente atualizar em instantes.";
}

export function createBatchClient(
  base: string,
  development = false,
): BatchClient {
  createAuthClient(base, "platform", development);
  const api = createAppClient(new URL(base).origin);
  const opts = (signal: AbortSignal) => ({
    credentials: "include" as const,
    cache: "no-store" as const,
    signal: AbortSignal.any([signal, AbortSignal.timeout(15000)]),
  });
  async function guard<T>(f: () => Promise<T>): Promise<T> {
    try {
      return await f();
    } catch (e) {
      if (e instanceof StoreFailure) throw e;
      throw new StoreFailure(0);
    }
  }
  return {
    list: (f, signal) =>
      guard(async () => {
        if (
          !time(f.from) ||
          !time(f.to) ||
          (f.tenantId && !isStoreID(f.tenantId)) ||
          (f.storeId && !isStoreID(f.storeId))
        )
          throw new StoreFailure(400);
        const r = await api.GET("/v1/hq/batches", {
          ...opts(signal),
          params: {
            query: {
              from: f.from,
              to: f.to,
              ...(f.tenantId ? { tenant_id: f.tenantId } : {}),
              ...(f.storeId ? { store_id: f.storeId } : {}),
            },
          },
        });
        if (!r.response.ok)
          throw new StoreFailure(r.response.status, r.error?.type);
        const v = r.data;
        if (
          !v ||
          Object.keys(v).some((k) => k !== "items" && k !== "truncated") ||
          !Array.isArray(v.items) ||
          v.items.length > 500 ||
          typeof v.truncated !== "boolean"
        )
          throw new StoreFailure(502);
        v.items.forEach(checkedBatch);
        return v;
      }),
    get: (id, signal) =>
      guard(async () => {
        if (!isStoreID(id)) throw new StoreFailure(400);
        const r = await api.GET("/v1/hq/batches/{id}", {
          ...opts(signal),
          params: { path: { id } },
        });
        if (!r.response.ok)
          throw new StoreFailure(r.response.status, r.error?.type);
        const b = checkedBatch(r.data);
        if (b.id !== id) throw new StoreFailure(502);
        return b;
      }),
  };
}
