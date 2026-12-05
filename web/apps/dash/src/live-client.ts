import { createAppClient, type AppComponents } from "@crmf/api-client";
import { AuthFailure, createAuthClient, type Identity } from "@crmf/auth";

export type DashReport = AppComponents["schemas"]["DashReport"];
export type DashMetrics = AppComponents["schemas"]["DashMetrics"];
export type DashGoal = AppComponents["schemas"]["DashGoal"];
export type DashMonth = AppComponents["schemas"]["DashMonth"];
export interface DashClient {
  read(
    scope: Pick<Identity, "user_id" | "store_ids">,
    from: string,
    to: string,
    store: string | undefined,
    signal: AbortSignal,
  ): Promise<DashReport>;
}
export const decimalPattern = /^-?\d{1,24}(?:\.\d{1,4})?$/;
const datePattern = /^\d{4}-\d{2}-\d{2}$/;
const uuidPattern =
  /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/;
function record(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}
function calendarDate(v: unknown): v is string {
  if (typeof v !== "string" || !datePattern.test(v)) return false;
  const parsed = Date.parse(v);
  return (
    Number.isFinite(parsed) && new Date(parsed).toISOString().slice(0, 10) === v
  );
}
function timezone(v: unknown): boolean {
  if (typeof v !== "string" || !v || v === "Local") return false;
  try {
    new Intl.DateTimeFormat("pt-BR", { timeZone: v });
    return true;
  } catch {
    return false;
  }
}
const nullableDecimal = (v: unknown) =>
  v === null || (typeof v === "string" && decimalPattern.test(v));
function metrics(v: unknown): boolean {
  return (
    record(v) &&
    ["not_received", "partial", "complete"].includes(String(v.status)) &&
    (v.status !== "not_received" || v.net === null) &&
    [
      "net",
      "store_net",
      "coupons",
      "store_coupons",
      "store_ticket",
      "coupon_share",
      "quantity",
      "ticket",
      "units_per_coupon",
      "share",
      "cmv",
      "target",
      "attainment",
      "remaining",
    ].every((k) => nullableDecimal(v[k])) &&
    (v.data_as_of === null ||
      (typeof v.data_as_of === "string" &&
        Number.isFinite(Date.parse(v.data_as_of))))
  );
}
function validReport(v: unknown): v is DashReport {
  if (
    !record(v) ||
    typeof v.user_id !== "string" ||
    !uuidPattern.test(v.user_id) ||
    !calendarDate(v.from) ||
    !calendarDate(v.to) ||
    (v.history_from !== undefined &&
      (!calendarDate(v.history_from) || !v.history_from.endsWith("-01"))) ||
    (v.metric_basis !== undefined && v.metric_basis !== "store") ||
    (v.personal_unavailable_reason !== undefined &&
      typeof v.personal_unavailable_reason !== "string") ||
    (v.previous_metrics !== undefined &&
      (!metrics(v.previous_metrics) ||
        !record(v.previous_metrics) ||
        v.previous_metrics.status !== "complete")) ||
    (v.net_change !== undefined && !nullableDecimal(v.net_change)) ||
    v.projection_status !== "unvalidated" ||
    typeof v.export_allowed !== "boolean" ||
    !metrics(v.metrics) ||
    !Array.isArray(v.store_options) ||
    v.store_options.length > 100 ||
    !Array.isArray(v.stores) ||
    v.stores.length > 100 ||
    !Array.isArray(v.series) ||
    v.series.length > 13 ||
    !Array.isArray(v.goals) ||
    v.goals.length > 10000
  )
    return false;
  const optionIds = new Set<string>();
  for (const s of v.store_options) {
    if (
      !record(s) ||
      typeof s.id !== "string" ||
      !uuidPattern.test(s.id) ||
      optionIds.has(s.id) ||
      typeof s.name !== "string" ||
      !timezone(s.timezone) ||
      !calendarDate(s.today)
    )
      return false;
    optionIds.add(s.id);
  }
  const ids = new Set<string>();
  for (const s of v.stores) {
    if (
      !record(s) ||
      typeof s.id !== "string" ||
      !uuidPattern.test(s.id) ||
      ids.has(s.id) ||
      !optionIds.has(s.id) ||
      typeof s.name !== "string" ||
      typeof s.timezone !== "string" ||
      typeof s.seller_linked !== "boolean" ||
      ![
        "not_received",
        "seller_link_missing",
        "unvalidated",
        "invalid",
        "partial",
        "complete",
      ].includes(String(s.status)) ||
      ![s.from, s.to, s.today].every(calendarDate)
    )
      return false;
    if (!timezone(s.timezone)) return false;
    ids.add(s.id);
  }
  return (
    v.series.every(
      (s) =>
        record(s) &&
        /^\d{4}-\d{2}$/.test(String(s.month)) &&
        calendarDate(String(s.month) + "-01") &&
        metrics(s),
    ) &&
    v.goals.every(
      (g) =>
        record(g) &&
        typeof g.store_id === "string" &&
        ids.has(g.store_id) &&
        typeof g.store_name === "string" &&
        (g.group_key === null || typeof g.group_key === "string") &&
        (g.label === null || typeof g.label === "string") &&
        ["not_received", "unavailable", "partial", "complete"].includes(
          String(g.status),
        ) &&
        ["net", "quantity", "target", "attainment", "remaining", "share"].every(
          (k) => nullableDecimal(g[k]),
        ),
    )
  );
}
export function createDashClient(
  base: string,
  development = false,
): DashClient {
  createAuthClient(base, "tenant", development); // canonical endpoint validation, no I/O
  const api = createAppClient(new URL(base).origin);
  return {
    async read(scope, from, to, store, signal) {
      try {
        const result = await api.GET("/v1/dash/report", {
          credentials: "include",
          cache: "no-store",
          signal: AbortSignal.any([signal, AbortSignal.timeout(12000)]),
          params: { query: { from, to, ...(store ? { store } : {}) } },
        });
        if (result.response.status !== 200)
          throw new AuthFailure(result.response.status, result.error?.type);
        if (
          !validReport(result.data) ||
          result.data.from !== from ||
          result.data.to !== to ||
          (store &&
            (result.data.stores.length !== 1 ||
              result.data.stores[0].id !== store))
        )
          throw new AuthFailure(502);
        if (
          result.data.user_id !== scope.user_id ||
          result.data.store_options.some((s) => !scope.store_ids.includes(s.id))
        )
          throw new AuthFailure(401);
        return result.data;
      } catch (error) {
        if (error instanceof AuthFailure) throw error;
        throw new AuthFailure(0);
      }
    },
  };
}
export function dashError(error: unknown): string {
  if (error instanceof AuthFailure) {
    if (error.status === 400)
      return "Revise o período. Use até 366 dias ou reduza o recorte solicitado.";
    if (error.status === 401)
      return "Sua sessão expirou. Verificando seu acesso…";
    if (error.status === 402 || error.status === 403)
      return "Seu acesso a estes indicadores está indisponível. Contate o administrador.";
    if (error.status === 404)
      return "Esta loja não está disponível para o seu acesso. Atualize suas permissões.";
    if (error.status === 502)
      return "A API retornou dados incompatíveis. Nenhum valor foi apresentado.";
  }
  return "Não foi possível carregar os indicadores. Nenhum dado de demonstração foi usado.";
}
