import { createAppClient, type AppComponents } from "@crmf/api-client";
import { AuthFailure, createAuthClient, type Identity } from "@crmf/auth";
import { decimalPattern } from "./live-client";
import { validRange } from "./live-data";
export type OverviewReport = AppComponents["schemas"]["DashOverview"];
export type OverviewMetrics = AppComponents["schemas"]["OverviewMetrics"];
export interface OverviewClient {
  read(
    scope: Identity,
    from: string,
    to: string,
    stores: string[],
    signal: AbortSignal,
  ): Promise<OverviewReport>;
}
export const canOverview = (scope: Pick<Identity, "grants">) =>
  scope.grants.some(
    (g) => g.role === "network_admin" || g.role === "store_manager",
  );
export const overviewStoreIDs = (scope: Identity) =>
  scope.grants.some((g) => g.role === "network_admin")
    ? scope.store_ids
    : scope.store_ids.filter((id) =>
        scope.grants.some(
          (g) => g.role === "store_manager" && g.store_id === id,
        ),
      );
const rec = (v: unknown): v is Record<string, unknown> =>
  typeof v === "object" && v !== null && !Array.isArray(v);
const decimal = (v: unknown) =>
  v === null || (typeof v === "string" && decimalPattern.test(v));
const date = (v: unknown) =>
  typeof v === "string" &&
  /^\d{4}-\d{2}-\d{2}$/.test(v) &&
  Number.isFinite(Date.parse(v)) &&
  new Date(v).toISOString().slice(0, 10) === v;
const stamp = (v: unknown) =>
  typeof v === "string" && v.includes("T") && Number.isFinite(Date.parse(v));
const metrics = (v: unknown) =>
  rec(v) &&
  ["net_sales", "coupons", "ticket", "items_per_coupon"].every((k) =>
    decimal(v[k]),
  );
const coverage = (v: unknown) =>
  ["none", "partial", "complete"].includes(String(v));
const count = (v: unknown) =>
  typeof v === "number" && Number.isSafeInteger(v) && v >= 0 && v <= 100;
function valid(v: unknown): v is OverviewReport {
  if (
    !rec(v) ||
    !date(v.from) ||
    !date(v.to) ||
    !date(v.history_from) ||
    !stamp(v.as_of) ||
    !(v.data_through === null || stamp(v.data_through)) ||
    !coverage(v.coverage) ||
    !count(v.stores_total) ||
    !count(v.stores_ok) ||
    !count(v.stores_with_data) ||
    Number(v.stores_ok) > Number(v.stores_total) ||
    Number(v.stores_with_data) > Number(v.stores_total) ||
    !metrics(v.totals) ||
    !rec(v.totals) ||
    !(v.totals.prev === null || metrics(v.totals.prev)) ||
    !(v.changes === null || metrics(v.changes)) ||
    !Array.isArray(v.daily) ||
    v.daily.length > 31 ||
    !Array.isArray(v.stores) ||
    v.stores.length !== v.stores_total ||
    !Array.isArray(v.store_options) ||
    v.store_options.length > 100 ||
    !["margin", "cmv", "actions", "categories"].every((k) => v[k] === null) ||
    !decimal(v.average_day) ||
    !count(v.complete_days)
  )
    return false;
  if (
    !v.daily.every(
      (d) =>
        rec(d) &&
        date(d.day) &&
        typeof d.day === "string" &&
        d.day >= String(v.from) &&
        d.day <= String(v.to) &&
        decimal(d.net_sales) &&
        decimal(d.prev_net_sales) &&
        coverage(d.coverage) &&
        count(d.stores_with_data) &&
        Number(d.stores_with_data) <= Number(v.stores_total),
    )
  )
    return false;
  if (
    new Set(v.daily.map((d) => d.day)).size !== v.daily.length ||
    v.daily.length !==
      Math.round(
        (Date.parse(String(v.to)) - Date.parse(String(v.from))) / 86400000,
      ) +
        1
  )
    return false;
  const fullDays = v.daily.filter(
    (d) =>
      d.coverage === "complete" &&
      d.net_sales !== null &&
      d.stores_with_data === v.stores_total,
  );
  if (
    v.complete_days !== fullDays.length ||
    (v.complete_days === 0) !== (v.average_day === null) ||
    (v.complete_days === 0) !== (v.best_day === null)
  )
    return false;
  if (!(
    v.best_day === null ||
    (rec(v.best_day) &&
      fullDays.some(
        (d) =>
          d.day === (rec(v.best_day) ? v.best_day.day : null) &&
          d.net_sales === (rec(v.best_day) ? v.best_day.net_sales : null),
      ))
  ))
    return false;
  for (const s of [...v.stores, ...v.store_options]) {
    if (
      !rec(s) ||
      typeof s.id !== "string" ||
      !/^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$/.test(s.id) ||
      typeof s.name !== "string" ||
      typeof s.timezone !== "string" ||
      !s.timezone ||
      s.timezone === "Local" ||
      !date(s.today)
    )
      return false;
    try {
      new Intl.DateTimeFormat("pt-BR", { timeZone: s.timezone });
    } catch {
      return false;
    }
  }
  return v.stores.every(
    (s) =>
      rec(s) &&
      metrics(s) &&
      s.margin === null &&
      coverage(s.coverage) &&
      date(s.from) &&
      date(s.to) &&
      (s.locality === null || typeof s.locality === "string") &&
      (s.prev === null || metrics(s.prev)) &&
      (s.changes === null || metrics(s.changes)) &&
      [
        "ok",
        "late",
        "no_contact",
        "inspection",
        "initial",
        "pending",
        "none",
      ].includes(String(s.sync_state)),
  );
}
export function createOverviewClient(
  base: string,
  development = false,
): OverviewClient {
  createAuthClient(base, "tenant", development);
  const api = createAppClient(new URL(base).origin);
  return {
    async read(scope, from, to, stores, signal) {
      if (!canOverview(scope)) throw new AuthFailure(403);
      if (
        !validRange(from, to) ||
        from.slice(0, 7) !== to.slice(0, 7) ||
        stores.length > 100 ||
        new Set(stores).size !== stores.length
      )
        throw new AuthFailure(400);
      const permitted = overviewStoreIDs(scope);
      if (stores.some((s) => !permitted.includes(s)))
        throw new AuthFailure(404);
      try {
        const result = await api.GET("/v1/dash/overview", {
          credentials: "include",
          cache: "no-store",
          signal: AbortSignal.any([signal, AbortSignal.timeout(12000)]),
          params: {
            query: {
              from,
              to,
              ...(stores.length ? { stores: stores.join(",") } : {}),
            },
          },
        });
        if (result.response.status !== 200)
          throw new AuthFailure(result.response.status, result.error?.type);
        const v: unknown = result.data;
        if (!valid(v) || v.from !== from || v.to !== to)
          throw new AuthFailure(502);
        if (
          v.store_options.some((s) => !permitted.includes(s.id)) ||
          v.stores.some((s) => !permitted.includes(s.id))
        )
          throw new AuthFailure(401);
        const ids = v.stores.map((s) => s.id),
          options = v.store_options.map((s) => s.id);
        if (
          new Set(ids).size !== ids.length ||
          new Set(options).size !== options.length ||
          ids.some((id) => !options.includes(id)) ||
          (stores.length > 0 &&
            (ids.length !== stores.length ||
              ids.some((id) => !stores.includes(id))))
        )
          throw new AuthFailure(502);
        return v;
      } catch (e) {
        if (e instanceof AuthFailure) throw e;
        throw new AuthFailure(0);
      }
    },
  };
}
