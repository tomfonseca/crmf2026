import type { AppComponents } from "@crmf/api-client";
import type { DeviceSync } from "./device-sync-client";
import { StoreFailure } from "./stores-client";

export type DeviceBatch = AppComponents["schemas"]["DeviceBatchDetail"];
export type SyncFailure = AppComponents["schemas"]["SyncFailure"];
export const batchTypes = {
  delta: "Incremental",
  repair: "Reparo da hora",
  initial: "Carga inicial",
  history: "Histórico",
};
export const batchStates = {
  reserved: "Reservado",
  uploading: "Enviando",
  raw_received: "Recebido",
  pending: "Pendente",
  applied: "Aplicado",
  rejected: "Recusado",
};
export const stageLabels: Record<string, string> = {
  ciclo: "Ciclo de sincronização",
  heartbeat: "Contato com a central",
  cold_send: "Envio do histórico",
  cold_receipt: "Conferência do histórico",
  cold_spool: "Fila local do histórico",
  cold_state: "Estado local do histórico",
  cold_read: "Leitura do histórico",
  capture_authorization: "Autorização de captura",
  reserve: "Reserva na central",
  upload: "Envio à central",
  complete: "Confirmação na central",
  inspect: "Consulta na central",
  apply: "Aplicação na central",
  finalize: "Conclusão da geração",
  cold: "Recepção do histórico",
};
const reasons: Record<string, string> = {
  ok: "Concluído",
  day_still_hot: "Dia ainda em atualização",
  checksum_mismatch: "Conferência do dia não bateu",
  invalid: "Dados inválidos",
  canceled: "Operação interrompida",
  timeout: "Tempo de espera esgotado",
  identity_mismatch: "Identidade do dispositivo não confere",
  denied: "Acesso negado",
  limited: "Limite de envios atingido",
  invalid_response: "Resposta da central inválida",
  unavailable: "Serviço indisponível",
  local_state: "Falha no estado local",
  prazo_ciclo: "Prazo do ciclo esgotado",
  http_429: "Limite de envios atingido",
  http_401: "Autenticação necessária",
  http_403: "Acesso negado",
  http_500: "Falha interna na central",
  http_503: "Central indisponível",
  hash_mismatch: "Conferência do arquivo não bateu",
  size_mismatch: "Tamanho do arquivo não confere",
  window_invalid: "Período inválido",
  policy_denied: "Envio não permitido pelo plano",
  storage_uncertain: "Armazenamento não confirmado",
  conflict: "Conflito no recebimento",
  not_found: "Recebimento não encontrado",
  internal: "Falha interna",
  upload_missing: "Arquivo não recebido",
  received: "Recebido",
  applied: "Aplicado",
  superseded: "Substituído por uma geração mais recente",
};
// Never render server-supplied free text or unknown codes as an explanation.
export const reasonLabel = (code?: string) =>
  code
    ? (reasons[code] ?? "Motivo não detalhado pela central")
    : "Motivo não informado";
export const stageLabel = (code: string) =>
  stageLabels[code] ?? "Etapa não detalhada";
export const civilDay = (day?: string) =>
  day ? day.split("-").reverse().join("/") : "—";
export function batchClock(at: string, timezone: string, seconds = true) {
  return new Date(at).toLocaleTimeString("pt-BR", {
    timeZone: timezone,
    hour: "2-digit",
    minute: "2-digit",
    ...(seconds ? { second: "2-digit" } : {}),
  });
}
export function batchPeriod(
  b: { type?: DeviceBatch["type"]; window_from: string; window_to: string },
  timezone: string,
) {
  if (!b.window_from || !b.window_to) return undefined;
  if (b.type === "history" || b.type === "initial")
    return b.window_from === b.window_to
      ? civilDay(b.window_from)
      : `${civilDay(b.window_from)}–${civilDay(b.window_to)}`;
  // Date-only metadata cannot prove a time window. Never manufacture midnight.
  if (
    ![b.window_from, b.window_to].every(
      (v) => /^\d{4}-\d{2}-\d{2}T/.test(v) && Number.isFinite(Date.parse(v)),
    )
  )
    return undefined;
  return `${batchClock(b.window_from, timezone, false)}–${batchClock(b.window_to, timezone, false)}`;
}
export function batchSummary(
  summary?: DeviceSync["batches"][number]["summary"],
) {
  if (
    !summary ||
    ![summary.new_sales, summary.cancellations, summary.adjusted].every(
      (v) => Number.isSafeInteger(v) && v >= 0,
    )
  )
    return undefined;
  const parts: string[] = [];
  if (summary.new_sales > 0)
    parts.push(
      `${summary.new_sales.toLocaleString("pt-BR")} ${summary.new_sales === 1 ? "venda" : "vendas"}`,
    );
  if (summary.cancellations > 0)
    parts.push(
      `${summary.cancellations.toLocaleString("pt-BR")} ${summary.cancellations === 1 ? "cancelamento" : "cancelamentos"}`,
    );
  if (summary.adjusted > 0)
    parts.push(
      `${summary.adjusted.toLocaleString("pt-BR")} ${summary.adjusted === 1 ? "venda ajustada" : "vendas ajustadas"}`,
    );
  return parts.join(" · ") || "0 vendas";
}
const time = (v: unknown) =>
  typeof v === "string" && Number.isFinite(Date.parse(v));
const count = (v: unknown) =>
  typeof v === "number" && Number.isSafeInteger(v) && v >= 0;
const day = (v: unknown) =>
  typeof v === "string" &&
  /^\d{4}-\d{2}-\d{2}$/.test(v) &&
  time(v) &&
  new Date(v).toISOString().slice(0, 10) === v;
const code = (v: unknown) =>
  typeof v === "string" && /^[a-z0-9_]{1,64}$/.test(v);
const uuid = (v: unknown) =>
  typeof v === "string" &&
  /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/.test(v);
export function checkSyncDetails(p: DeviceSync) {
  if (
    (p.history_oldest_day !== undefined && !day(p.history_oldest_day)) ||
    (p.history_last_error !== undefined &&
      (!p.history_last_error ||
        !day(p.history_last_error.day) ||
        !time(p.history_last_error.at) ||
        !code(p.history_last_error.reason) ||
        !uuid(p.history_last_error.batch_id))) ||
    (p.failures !== undefined &&
      (!Array.isArray(p.failures) ||
        p.failures.length > 5 ||
        p.failures.some(
          (f) =>
            !f ||
            !time(f.at) ||
            !["hot", "cold"].includes(f.track) ||
            !code(f.stage) ||
            !code(f.reason) ||
            (f.day !== undefined && !day(f.day)),
        ))) ||
    (p.cycle_log !== undefined &&
      (!Array.isArray(p.cycle_log) ||
        p.cycle_log.length > 40 ||
        (p.cycle_log.length > 0 && p.cycle_log.length !== p.cycles?.length) ||
        p.cycle_log.some(
          (c, i) =>
            !c ||
            !time(c.at) ||
            !count(c.ms) ||
            !/^[aprf]$/.test(c.result) ||
            c.result !== p.cycles?.[i],
        ))) ||
    (p.history_days !== undefined &&
      (!Array.isArray(p.history_days) ||
        p.history_days.length > 40 ||
        new Set(p.history_days.map((d) => d?.day)).size !==
          p.history_days.length ||
        p.history_days.some(
          (d) =>
            !d ||
            !day(d.day) ||
            (d.at !== undefined && !time(d.at)) ||
            (d.rows !== undefined && !count(d.rows)) ||
            (d.reason !== undefined && !code(d.reason)) ||
            !["applied", "empty", "failed", "pending", "missing"].includes(
              d.result,
            ),
        )))
  )
    throw new StoreFailure(502);
}
export function checkedDeviceBatch(
  b: DeviceBatch | undefined,
  id: string,
): DeviceBatch {
  if (
    !b ||
    b.id !== id ||
    !(b.status in batchStates) ||
    (b.type !== undefined && !(b.type in batchTypes)) ||
    (b.window_from !== "" && !day(b.window_from)) ||
    (b.window_to !== "" && !day(b.window_to)) ||
    (b.day !== undefined && !day(b.day)) ||
    !count(b.rows) ||
    !time(b.created_at) ||
    (b.received_at !== undefined && !time(b.received_at)) ||
    (b.applied_at !== undefined && !time(b.applied_at)) ||
    (b.part !== undefined && (!count(b.part) || b.part < 1)) ||
    (b.parts !== undefined && (!count(b.parts) || b.parts < 1)) ||
    (b.part !== undefined && b.parts !== undefined && b.part > b.parts) ||
    (b.reason !== undefined && !code(b.reason)) ||
    (b.validation !== undefined &&
      (!b.validation ||
        !code(b.validation.code) ||
        typeof b.validation.field !== "string" ||
        !/^[a-z_,]{1,80}$/.test(b.validation.field) ||
        !count(b.validation.part) ||
        b.validation.part > 100000 ||
        !count(b.validation.row) ||
        b.validation.row > 5000)) ||
    typeof b.events_truncated !== "boolean" ||
    !Array.isArray(b.events) ||
    b.events.length > 200 ||
    b.events.some(
      (e) =>
        !e ||
        !time(e.at) ||
        !count(e.ms) ||
        !code(e.stage) ||
        (e.reason !== "" && !code(e.reason)) ||
        ![
          "ok",
          "refused",
          "error",
          "received",
          "conflict",
          "invalid",
          "applied",
          "rejected",
        ].includes(e.outcome) ||
        !["batch", "generation"].includes(e.scope),
    )
  )
    throw new StoreFailure(502);
  return b;
}
// Only exact timestamp/track matches: neither array position nor proximity proves a link.
export function cycleFailure(data: DeviceSync, at?: string) {
  return at
    ? data.failures?.find((f) => f.track === "hot" && f.at === at)
    : undefined;
}
export function historyFailure(data: DeviceSync, day: string) {
  const central = data.history_days?.find((d) => d.day === day);
  if (central?.reason && central.at)
    return {
      at: central.at,
      track: "cold",
      stage: "cold_receipt",
      reason: central.reason,
      day,
    } satisfies SyncFailure;
  return data.failures?.find((f) => f.track === "cold" && f.day === day);
}

// No timestamps/durations can be inferred from the position of a v4 cycle.
export function dailyActivity(data: DeviceSync) {
  if (data.cycles)
    return [...data.cycles].map((result, i) => ({
      result,
      at: data.cycle_log?.[i]?.at,
      ms: data.cycle_log?.[i]?.ms,
      source: "cycle" as const,
      batch: undefined,
    }));
  return data.batches
    .filter((b) => b.type === "delta" || b.type === "repair")
    .slice(0, 40)
    .reverse()
    .map((b) => ({
      result:
        b.status === "applied" ? "p" : b.status === "rejected" ? "f" : "r",
      at: b.received_at,
      ms: undefined,
      source: "batch" as const,
      batch: b.id,
    }));
}
