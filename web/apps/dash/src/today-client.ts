import { createAppClient, type AppComponents } from "@crmf/api-client";
import { AuthFailure, createAuthClient, type Identity } from "@crmf/auth";
import { decimalPattern } from "./live-client";

export type TodayReport = AppComponents["schemas"]["DashToday"];
export type TodayStore = AppComponents["schemas"]["DashTodayStore"];
export interface TodayClient {
  read(
    scope: Pick<Identity, "store_ids">,
    store: string | undefined,
    signal: AbortSignal,
  ): Promise<TodayReport>;
}
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/;
const record = (v: unknown): v is Record<string, unknown> =>
  typeof v === "object" && v !== null && !Array.isArray(v);
const decimal = (v: unknown) =>
  v === null || (typeof v === "string" && decimalPattern.test(v));
const count = (v: unknown) =>
  v === null || (typeof v === "string" && /^\d{1,24}$/.test(v));
const stamp = (v: unknown) =>
  typeof v === "string" &&
  /^\d{4}-\d{2}-\d{2}T/.test(v) &&
  Number.isFinite(Date.parse(v));
const nullableStamp = (v: unknown) => v === null || stamp(v);
const date = (v: unknown) =>
  typeof v === "string" &&
  /^\d{4}-\d{2}-\d{2}$/.test(v) &&
  Number.isFinite(Date.parse(v)) &&
  new Date(v).toISOString().slice(0, 10) === v;
const integer = (v: unknown) =>
  typeof v === "number" && Number.isSafeInteger(v) && v >= 0;
function metrics(v: unknown) {
  return (
    record(v) &&
    [
      "net",
      "ticket",
      "previous_net",
      "previous_ticket",
      "net_change",
      "coupons_change",
      "ticket_change",
    ].every((k) => decimal(v[k])) &&
    count(v.coupons) &&
    count(v.previous_coupons) &&
    nullableStamp(v.last_sale_at)
  );
}
function hours(v: unknown) {
  return (
    Array.isArray(v) &&
    v.length === 16 &&
    v.every(
      (h: unknown, i) =>
        record(h) &&
        h.hour === i + 7 &&
        decimal(h.net) &&
        decimal(h.previous_net) &&
        typeof h.in_progress === "boolean",
    )
  );
}
function validStore(v: unknown) {
  if (
    !record(v) ||
    typeof v.id !== "string" ||
    !uuid.test(v.id) ||
    typeof v.name !== "string" ||
    typeof v.timezone !== "string" ||
    !v.timezone ||
    v.timezone === "Local"
  )
    return false;
  try {
    new Intl.DateTimeFormat("pt-BR", { timeZone: v.timezone });
  } catch {
    return false;
  }
  const f = v.freshness;
  return (
    date(v.today) &&
    date(v.previous) &&
    ["none", "partial", "complete", "outside_plan"].includes(
      String(v.previous_coverage),
    ) &&
    stamp(v.as_of) &&
    metrics(v.kpis) &&
    hours(v.hours) &&
    decimal(v.outside_window_net) &&
    record(f) &&
    ["ok", "stale", "no_data"].includes(String(f.state)) &&
    nullableStamp(f.last_received_at) &&
    nullableStamp(f.data_as_of) &&
    (f.age_seconds === null || integer(f.age_seconds)) &&
    integer(f.stale_after_seconds)
  );
}
function validReport(v: unknown): v is TodayReport {
  if (
    !record(v) ||
    v.realtime !== false ||
    !Array.isArray(v.stores) ||
    v.stores.length > 100 ||
    !v.stores.every(validStore)
  )
    return false;
  const n = v.network;
  const last = record(n) ? n.last_sale : undefined;
  return (
    n === undefined ||
    (record(n) &&
      metrics(n.kpis) &&
      hours(n.hours) &&
      integer(n.stores_total) &&
      n.stores_total === v.stores.length &&
      integer(n.stores_with_data) &&
      Number(n.stores_with_data) <= Number(n.stores_total) &&
      integer(n.stores_stale) &&
      Number(n.stores_stale) <= Number(n.stores_total) &&
      (last === undefined ||
        (record(last) &&
          stamp(last.at) &&
          typeof last.store_id === "string" &&
          typeof last.store_name === "string" &&
          v.stores.some((s) => record(s) && s.id === last.store_id))))
  );
}
export function createTodayClient(
  base: string,
  development = false,
): TodayClient {
  createAuthClient(base, "tenant", development);
  const api = createAppClient(new URL(base).origin);
  return {
    async read(scope, store, signal) {
      if (store && (!uuid.test(store) || !scope.store_ids.includes(store)))
        throw new AuthFailure(404);
      try {
        const result = await api.GET("/v1/dash/today", {
          credentials: "include",
          cache: "no-store",
          signal: AbortSignal.any([signal, AbortSignal.timeout(12000)]),
          params: { query: store ? { store } : {} },
        });
        if (result.response.status !== 200)
          throw new AuthFailure(result.response.status, result.error?.type);
        const data: unknown = result.data;
        if (!validReport(data)) throw new AuthFailure(502);
        if (data.stores.some((s) => !scope.store_ids.includes(s.id)))
          throw new AuthFailure(401);
        if (
          new Set(data.stores.map((s) => s.id)).size !== data.stores.length ||
          (store
            ? data.network !== undefined ||
              data.stores.length !== 1 ||
              data.stores[0].id !== store
            : data.network === undefined)
        )
          throw new AuthFailure(502);
        return data;
      } catch (error) {
        if (error instanceof AuthFailure) throw error;
        throw new AuthFailure(0);
      }
    },
  };
}
