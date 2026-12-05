import { decimalPattern, type DashGoal, type DashReport } from "./live-client";

export function scaled(value: string): bigint {
  if (!decimalPattern.test(value)) throw new Error("Invalid decimal");
  const negative = value.startsWith("-");
  const [whole, fraction = ""] = (negative ? value.slice(1) : value).split(".");
  return BigInt(whole + fraction.padEnd(4, "0")) * (negative ? -1n : 1n);
}
export function numberText(
  value: string | null | undefined,
  digits = 0,
): string {
  if (value == null) return "Indisponível";
  const n = scaled(value),
    negative = n < 0n,
    absolute = negative ? -n : n;
  const divisor = 10n ** BigInt(4 - digits);
  const rounded = (absolute + divisor / 2n) / divisor,
    unit = 10n ** BigInt(digits);
  return `${negative && rounded !== 0n ? "-" : ""}${(rounded / unit).toLocaleString("pt-BR")}${digits ? "," + (rounded % unit).toString().padStart(digits, "0") : ""}`;
}
export const moneyText = (v: string | null | undefined) => {
  if (v == null) return "Indisponível";
  const text = numberText(v, 2);
  return text.startsWith("-") ? `-R$\u00a0${text.slice(1)}` : `R$\u00a0${text}`;
};
export const percentText = (v: string | null | undefined) =>
  v == null ? "Indisponível" : `${numberText(v, 1)}%`;
export function monthRange(year: number, month: number) {
  return {
    from: `${year}-${String(month).padStart(2, "0")}-01`,
    to: new Date(Date.UTC(year, month, 0)).toISOString().slice(0, 10),
  };
}
export const civilTodayUTC = () => new Date().toISOString().slice(0, 10);
export function validRange(from: string, to: string): boolean {
  const f = Date.parse(from),
    t = Date.parse(to);
  return (
    /^\d{4}-\d{2}-\d{2}$/.test(from) &&
    /^\d{4}-\d{2}-\d{2}$/.test(to) &&
    Number.isFinite(f) &&
    Number.isFinite(t) &&
    new Date(f).toISOString().slice(0, 10) === from &&
    new Date(t).toISOString().slice(0, 10) === to &&
    from >= "2000-01-01" &&
    to <= "2100-12-31" &&
    t >= f &&
    t - f <= 365 * 86400000
  );
}
export function reportNotice(r: DashReport): string {
  if (!r.stores.length) return "Nenhuma loja está disponível para este acesso.";
  if (r.metric_basis === "store") {
    if (r.stores.some((s) => s.status === "invalid"))
      return "Não foi possível consultar todas as lojas. Os valores disponíveis são parciais; falha de consulta não significa venda zero.";
    const coverage =
      r.metrics.status === "complete"
        ? "Cobertura completa"
        : r.metrics.status === "partial"
          ? "Dados parciais"
          : "Fora do histórico disponível ou do calendário da loja";
    const absence =
      r.metrics.net === null
        ? " Não há totais disponíveis neste período; ausência não significa zero."
        : "";
    return `Loja · ${coverage}.${absence} Pessoal indisponível: ${r.personal_unavailable_reason ?? "Vendedor ainda não vem do ERP"}. Metas pessoais indisponíveis.`;
  }
  if (r.stores.every((s) => s.status === "seller_link_missing"))
    return "Seu usuário ainda não tem vínculo de vendedor ERP nas lojas selecionadas. Contate o administrador.";
  if (r.stores.some((s) => s.status === "invalid"))
    return "Há dados recebidos que precisam de correção. Valores inválidos não são apresentados.";
  if (r.stores.some((s) => s.status === "unvalidated"))
    return "Há dados recebidos ainda não homologados. Eles não são tratados como vendas confirmadas.";
  if (r.stores.every((s) => s.from > s.to))
    return "O recorte está fora do histórico disponível ou ainda é futuro. Nenhuma venda foi presumida.";
  if (r.metrics.status === "not_received")
    return "Ainda não recebemos dados de vendas para este período. Isso não significa venda zero nem loja offline.";
  if (r.metrics.status === "partial")
    return "Dados parciais: valores limitados às janelas recebidas. Não representam o período completo.";
  return "Cobertura completa para o período e as lojas selecionadas.";
}
export const goalKey = (g: DashGoal) =>
  `${g.store_id}/${g.group_key === null ? "" : encodeURIComponent(g.group_key)}`;
export function goalStatus(g: DashGoal): string {
  if (g.status === "unavailable" || g.net === null) return "Base indisponível";
  if (g.status === "partial") return "Parcial";
  if (g.target === null || g.attainment === null) return "Meta indisponível";
  return scaled(g.attainment) >= 1000000n ? "Atingida" : "Em acompanhamento";
}
export function compareDecimal(
  a: string | null,
  b: string | null,
  descending: boolean,
): number {
  if (a === null) return b === null ? 0 : 1;
  if (b === null) return -1;
  const x = scaled(a),
    y = scaled(b),
    result = x < y ? -1 : x > y ? 1 : 0;
  return descending ? -result : result;
}
function csvText(s: string): string {
  const safe =
    /^[\s\uFEFF]*[=+@-]/u.test(s) || /^[\t\r\n]/u.test(s) ? "'" + s : s;
  return '"' + safe.replaceAll('"', '""') + '"';
}
export function goalsCSV(rows: readonly DashGoal[]): string {
  const header = [
    "Filial",
    "Grupo",
    "Meta validada",
    "Líquido recebido",
    "Participação %",
    "Falta confirmada",
    "Realizado %",
    "Projeção líquida",
    "Projeção %",
    "Necessário/dia",
    "Qualidade",
  ];
  const numeric = (v: string | null) => {
    if (v === null) return csvText("Indisponível");
    if (!decimalPattern.test(v)) throw new Error("Invalid CSV amount");
    return v.replace(".", ",");
  };
  return (
    "\ufeff" +
    [
      header.map(csvText).join(";"),
      ...rows.map((g) =>
        [
          csvText(g.store_name),
          csvText(
            g.label ??
              (g.group_key === null
                ? "Sem grupo identificado"
                : "Grupo sem descrição"),
          ),
          numeric(g.target),
          numeric(g.net),
          numeric(g.share),
          numeric(g.remaining),
          numeric(g.attainment),
          csvText("Calendário não homologado"),
          csvText("Calendário não homologado"),
          csvText("Calendário não homologado"),
          csvText(goalStatus(g)),
        ].join(";"),
      ),
    ].join("\r\n") +
    "\r\n"
  );
}
