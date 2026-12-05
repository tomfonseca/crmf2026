import { useMemo, useState } from "react";
import { Badge, EmptyState, Icon, KpiCard, Panel, Progress } from "@crmf/ui";
import { BarChart } from "@crmf/charts";
import type { DashGoal, DashMonth, DashReport } from "./live-client";
import {
  compareDecimal,
  goalKey,
  goalStatus,
  goalsCSV,
  moneyText,
  numberText,
  percentText,
} from "./live-data";

type Theme = "dark" | "light";
type Metric = "net" | "coupons" | "ticket";
const valueText = (v: string | null | undefined, metric: Metric) =>
  metric === "coupons" ? numberText(v) : moneyText(v);
const monthLabel = (value: string) =>
  new Date(`${value}-01T00:00:00Z`).toLocaleDateString("pt-BR", {
    month: "short",
    year: "numeric",
    timeZone: "UTC",
  });
export function LivePerformance({
  report,
  annual,
  annualError,
  theme,
  year,
  onGoals,
}: {
  report: DashReport;
  annual?: DashReport;
  annualError?: string;
  theme: Theme;
  year: number;
  onGoals: () => void;
}) {
  const [metric, setMetric] = useState<Metric>("net");
  const storeBasis = report.metric_basis === "store";
  const m = report.metrics,
    hint =
      m.status === "partial"
        ? "Valor recebido · parcial"
        : "Base do período selecionado";
  const points =
    annual?.series.map((s) => ({
      label: monthLabel(s.month),
      value: s[metric] === null ? null : Number(s[metric]),
    })) ?? [];
  const completeMonths =
    annual?.series.filter(
      (s) => s.status === "complete" && s[metric] !== null,
    ) ?? [];
  const best = completeMonths.reduce<DashMonth | undefined>(
    (best, s) =>
      !best || compareDecimal(s[metric], best[metric], false) > 0 ? s : best,
    undefined,
  );
  return (
    <>
      <div className="kpi-grid performance-kpis">
        <KpiCard
          label="Venda líquida"
          value={moneyText(m.net)}
          hint={`Loja: ${moneyText(m.store_net)} · ${hint}`}
          icon="cash"
        />
        <KpiCard
          label="Clientes atendidos"
          value={numberText(m.coupons)}
          hint={`Cupons, não pessoas únicas · loja: ${numberText(m.store_coupons)}`}
          icon="users"
        />
        <KpiCard
          label="Ticket médio"
          value={moneyText(m.ticket)}
          hint="Venda líquida ÷ cupons da mesma base"
          icon="cart"
        />
        <KpiCard
          label="Itens por cupom"
          value={numberText(m.units_per_coupon, 1)}
          hint="Quantidade ÷ cupons da mesma base"
          icon="box"
        />
        <KpiCard
          label="Participação na loja"
          value={percentText(m.share)}
          hint={
            storeBasis
              ? "Vendedor ainda não vem do ERP"
              : `Cupons: ${percentText(m.coupon_share)} · ${hint}`
          }
          icon="store"
        />
        <KpiCard
          label="Hoje na loja"
          value="Indisponível"
          hint="Total do dia não disponibilizado pela API"
          icon="dashboard"
        />
      </div>
      <div className="two-columns">
        <Panel
          title="Leitura do mês"
          subtitle="Ritmo e tendência no mesmo período"
        >
          <div className="reading">
            <Progress
              label="Vendido até hoje"
              value={m.attainment === null ? null : Number(m.attainment)}
            />
            <Progress
              label="Esperado até hoje (ritmo linear)"
              value={null}
              muted
            />
            <p>
              Venda líquida recebida: <b>{moneyText(m.net)}</b>, com ticket
              médio de <b>{moneyText(m.ticket)}</b>.
            </p>
            <p className="small muted">
              Comparação com o mesmo intervalo do mês anterior:{" "}
              {report.net_change == null
                ? "Sem base"
                : percentText(report.net_change)}
              . Lacunas não viram zero.
            </p>
          </div>
        </Panel>
        <Panel
          title="Onde agir hoje"
          subtitle="Prioridades dependem de metas e calendário válidos"
        >
          <EmptyState title="Prioridades indisponíveis">
            Não foi presumida uma necessidade diária nem ausência de pendências.
          </EmptyState>
          <button className="text-button" onClick={onGoals}>
            Ver minhas metas <Icon name="arrow" size={16} />
          </button>
        </Panel>
      </div>
      <Panel
        title="Desempenho no ano"
        subtitle={`Meses de ${year}; lacunas e meses futuros ficam sem base`}
        action={
          <label className="inline-label">
            Indicador
            <select
              aria-label="Indicador do gráfico"
              value={metric}
              onChange={(e) => setMetric(e.target.value as Metric)}
            >
              <option value="net">Venda líquida</option>
              <option value="coupons">Clientes atendidos</option>
              <option value="ticket">Ticket médio</option>
            </select>
          </label>
        }
      >
        {annualError ? (
          <p role="alert">{annualError}</p>
        ) : !annual ? (
          <p role="status">Carregando série anual da API…</p>
        ) : (
          <>
            <div className="annual-stats">
              <div>
                <span>
                  {metric === "ticket"
                    ? "Ticket recebido no ano"
                    : "Acumulado recebido"}
                </span>
                <strong>{valueText(annual.metrics[metric], metric)}</strong>
              </div>
              <div>
                <span>Média mensal</span>
                <strong>Indisponível</strong>
                <span className="muted small">
                  Base mensal ainda não homologada
                </span>
              </div>
              <div>
                <span>Melhor mês com cobertura completa</span>
                <strong>
                  {best
                    ? `${monthLabel(best.month)} · ${valueText(best[metric], metric)}`
                    : "Indisponível"}
                </strong>
              </div>
            </div>
            {points.some((p) => p.value !== null) ? (
              <div className="annual-bars">
                <p className="chart-legend">
                  <span aria-hidden="true" />
                  {metric === "net"
                    ? storeBasis
                      ? "Venda líquida da loja"
                      : "Sua venda líquida"
                    : metric === "coupons"
                      ? storeBasis
                        ? "Cupons da loja"
                        : "Seus cupons"
                      : storeBasis
                        ? "Ticket médio da loja"
                        : "Seu ticket médio"}{" "}
                  · Contorno tracejado: sem dados recebidos
                </p>
                <BarChart
                  data={points}
                  formattedValues={annual.series.map((s) =>
                    valueText(s[metric], metric),
                  )}
                  currency={metric !== "coupons"}
                  theme={theme}
                  label={
                    storeBasis
                      ? "Desempenho mensal da loja. Valores exatos na tabela alternativa."
                      : "Desempenho pessoal mensal. Valores exatos na tabela alternativa."
                  }
                />
              </div>
            ) : (
              <EmptyState title="Série anual sem dados confirmados">
                Nenhum mês foi preenchido com zero ou valores de demonstração.
              </EmptyState>
            )}
            <details className="data-alternative">
              <summary>Ver dados do gráfico em tabela</summary>
              <div className="table-scroll">
                <table>
                  <caption>
                    Indicador {storeBasis ? "da loja" : "pessoal"} por mês ·{" "}
                    {year}
                  </caption>
                  <thead>
                    <tr>
                      <th scope="col">Mês</th>
                      <th scope="col">Valor recebido</th>
                      <th scope="col">Cobertura</th>
                    </tr>
                  </thead>
                  <tbody>
                    {annual.series.map((s) => (
                      <tr key={s.month}>
                        <th scope="row">{monthLabel(s.month)}</th>
                        <td>{valueText(s[metric], metric)}</td>
                        <td>
                          {s.status === "complete"
                            ? "Completa"
                            : s.status === "partial"
                              ? "Parcial"
                              : "Não recebida"}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </details>
          </>
        )}
      </Panel>
      <Panel
        title="Eu × Loja"
        className="comparison-panel"
        subtitle={
          storeBasis
            ? "Pessoal indisponível: vendedor ainda não vem do ERP"
            : "Totais autorizados da mesma base recebida; não expõe colegas"
        }
      >
        <div className="table-scroll">
          <table aria-label="Comparativo pessoal e loja">
            <thead>
              <tr>
                <th scope="col">Indicador</th>
                <th scope="col">Eu</th>
                <th scope="col">Loja</th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <th scope="row">Venda líquida</th>
                <td>{moneyText(storeBasis ? null : m.net)}</td>
                <td>{moneyText(m.store_net)}</td>
              </tr>
              <tr>
                <th scope="row">Clientes atendidos (cupons)</th>
                <td>{numberText(storeBasis ? null : m.coupons)}</td>
                <td>{numberText(m.store_coupons)}</td>
              </tr>
              <tr>
                <th scope="row">Ticket médio</th>
                <td>{moneyText(storeBasis ? null : m.ticket)}</td>
                <td>{moneyText(m.store_ticket)}</td>
              </tr>
              <tr>
                <th scope="row">Média por vendedor</th>
                <td colSpan={2}>
                  Indisponível: população de comparação não homologada.
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </Panel>
    </>
  );
}
export function LiveGoals({ report }: { report: DashReport; theme: Theme }) {
  const m = report.metrics;
  const [search, setSearch] = useState(""),
    [page, setPage] = useState(0),
    [sort, setSort] = useState<{
      key: "label" | "target" | "net";
      descending: boolean;
    }>({ key: "label", descending: false });
  const rows = useMemo(() => {
    const needle = search
      .normalize("NFD")
      .replace(/\p{M}/gu, "")
      .toLocaleLowerCase("pt-BR");
    return report.goals
      .filter((g) =>
        `${g.label ?? ""} ${g.store_name}`
          .normalize("NFD")
          .replace(/\p{M}/gu, "")
          .toLocaleLowerCase("pt-BR")
          .includes(needle),
      )
      .sort((a, b) => {
        const compare =
          sort.key === "label"
            ? (a.label ?? "").localeCompare(b.label ?? "", "pt-BR") *
              (sort.descending ? -1 : 1)
            : compareDecimal(a[sort.key], b[sort.key], sort.descending);
        return compare || goalKey(a).localeCompare(goalKey(b));
      });
  }, [report.goals, search, sort]);
  if (report.metric_basis === "store") {
    return (
      <EmptyState title="Metas pessoais indisponíveis">
        Vendedor ainda não vem do ERP.
      </EmptyState>
    );
  }
  const pages = Math.max(1, Math.ceil(rows.length / 6)),
    currentPage = Math.min(page, pages - 1),
    visible = rows.slice(currentPage * 6, (currentPage + 1) * 6);
  function changeSort(key: typeof sort.key) {
    setSort({ key, descending: sort.key === key ? !sort.descending : false });
    setPage(0);
  }
  function exportCSV() {
    if (!report.export_allowed || !rows.length) return;
    const blob = new Blob([goalsCSV(rows)], { type: "text/csv;charset=utf-8" });
    const url = URL.createObjectURL(blob),
      a = document.createElement("a");
    a.href = url;
    a.download = `metas-${report.from}-${report.to}.csv`;
    a.click();
    URL.revokeObjectURL(url);
  }
  return (
    <>
      <section className="today-plan" aria-label="Plano de hoje">
        <div className="plan-intro">
          <span className="eyebrow">Plano de hoje</span>
          <strong>
            {m.target === null
              ? "Meta do ciclo ainda indisponível"
              : "Confira o realizado recebido para o ciclo validado"}
          </strong>
          <span className="plan-status">
            <Badge tone="neutral">
              {m.status === "partial"
                ? "Base parcial"
                : m.status === "complete"
                  ? "Base completa"
                  : "Aguardando dados"}
            </Badge>
          </span>
        </div>
        <div className="plan-stat">
          <span className="eyebrow">Precisa vender/dia</span>
          <strong>Indisponível</strong>
          <span className="muted small">Calendário não homologado</span>
        </div>
        <div className="plan-stat">
          <span className="eyebrow">Média atual/dia</span>
          <strong>Indisponível</strong>
          <span className="muted small">Sem regra de dias presumida</span>
        </div>
        <div className="plan-stat">
          <span className="eyebrow">Ação nº 1</span>
          <strong className="plan-action">Aguardar homologação</strong>
          <span className="muted small">Sem prioridade inventada</span>
        </div>
      </section>
      <div className="kpi-grid goals-kpis">
        <KpiCard
          label="Meta do mês"
          icon="target"
          value={moneyText(m.target)}
          hint="Ciclo exato e validado"
        />
        <KpiCard
          label="Total vendido"
          icon="cash"
          value={moneyText(m.net)}
          hint={
            m.status === "partial"
              ? "Valor recebido · parcial"
              : "Base recebida do período"
          }
        />
        <KpiCard
          label="Meta atingida"
          icon="check"
          value={percentText(m.attainment)}
          hint="Sobre o realizado recebido"
        />
        <KpiCard
          label="Falta"
          icon="box"
          value={moneyText(m.remaining)}
          hint="Exige base completa do período"
        />
        <KpiCard
          label="Projeção do mês"
          icon="dashboard"
          value="Indisponível"
          hint="Calendário não homologado"
        />
      </div>
      <div className="two-columns">
        <Panel
          title="Realizado × ritmo ideal"
          subtitle="O calendário do ciclo não foi presumido"
        >
          <div className="rhythm-content">
            <Progress
              label="Realizado recebido"
              value={m.attainment === null ? null : Number(m.attainment)}
            />
            <Progress label="Esperado até hoje" value={null} muted />
            <div className="rhythm-totals">
              <div>
                <span className="eyebrow">Ideal até hoje</span>
                <strong>Indisponível</strong>
              </div>
              <div>
                <span className="eyebrow">Diferença do ritmo</span>
                <strong>Indisponível</strong>
              </div>
            </div>
          </div>
        </Panel>
        <Panel
          title="Prioridades de hoje"
          subtitle="Grupos com maior necessidade diária"
        >
          <EmptyState title="Prioridades indisponíveis">
            Ciclo, metas e calendário precisam estar homologados. Isso não
            afirma ausência de pendências.
          </EmptyState>
        </Panel>
      </div>
      <Panel
        title="Por grupo"
        subtitle="Minha base autorizada · por loja e grupo"
        className="goals-table-panel"
        action={
          <div className="table-actions">
            <div className="input-icon">
              <Icon name="search" size={16} />
              <label className="sr-only" htmlFor="live-table-search">
                Buscar na tabela
              </label>
              <input
                id="live-table-search"
                type="search"
                placeholder="Buscar…"
                value={search}
                onChange={(e) => {
                  setSearch(e.target.value);
                  setPage(0);
                }}
              />
            </div>
            <button
              className="button"
              disabled={!report.export_allowed || !rows.length}
              onClick={exportCSV}
              title={
                !report.export_allowed
                  ? "Exportação não disponível no plano"
                  : "Exportar todos os resultados filtrados, não só esta página"
              }
            >
              <Icon name="download" size={16} />
              Exportar CSV
            </button>
          </div>
        }
      >
        <p className="comparison-note">
          Metas só são exibidas com ciclo exato e homologado, sem rateio.
          Projeções e ritmo permanecem indisponíveis sem calendário validado. O
          resumo pessoal não é a soma das metas de grupo e não muda com a busca.
        </p>
        <div
          className="table-scroll"
          tabIndex={0}
          role="region"
          aria-label="Tabela de metas, role horizontalmente para mais colunas"
        >
          <table className="goals-table goals-table--compact">
            <caption className="sr-only">
              Minhas metas por loja e grupo · valores da API
            </caption>
            <thead>
              <tr>
                <th scope="col">Filial</th>
                {(
                  [
                    { key: "label", label: "Grupo" },
                    { key: "target", label: "Meta" },
                    { key: "net", label: "Líquido" },
                  ] as const
                ).map((c) => (
                  <th
                    key={c.key}
                    scope="col"
                    aria-sort={
                      sort.key === c.key
                        ? sort.descending
                          ? "descending"
                          : "ascending"
                        : "none"
                    }
                  >
                    <button onClick={() => changeSort(c.key)}>
                      {c.label} ↕
                    </button>
                  </th>
                ))}
                {["Atingido", "R$/dia necessário", "Situação"].map((c) => (
                  <th scope="col" key={c}>
                    {c}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              <tr className="total-row">
                <th scope="row" colSpan={2}>
                  Total pessoal · todas as linhas
                </th>
                <td>{moneyText(m.target)}</td>
                <td>{moneyText(m.net)}</td>
                <td>{percentText(m.attainment)}</td>
                <td>Indisponível</td>
                <td>
                  {m.status === "complete"
                    ? "Completo"
                    : m.status === "partial"
                      ? "Parcial"
                      : "Não recebido"}
                </td>
              </tr>
              {visible.map((g) => (
                <GoalRow key={goalKey(g)} row={g} />
              ))}
            </tbody>
          </table>
        </div>
        {rows.length === 0 && (
          <p className="empty-table">
            {search
              ? "Nenhum grupo encontrado para essa busca."
              : "Nenhum grupo com dados recebidos para este recorte."}
          </p>
        )}
        <div className="table-footer">
          <span>
            {rows.length
              ? `${currentPage * 6 + 1}–${Math.min((currentPage + 1) * 6, rows.length)} de ${rows.length} registros`
              : "0 registros"}
            {search && " · resultados filtrados"}
          </span>
          <div>
            <button
              className="button button--small"
              aria-label="Página anterior"
              disabled={currentPage === 0}
              onClick={() => setPage(currentPage - 1)}
            >
              Anterior
            </button>
            <span>
              {currentPage + 1} / {pages}
            </span>
            <button
              className="button button--small"
              aria-label="Próxima página"
              disabled={currentPage + 1 >= pages}
              onClick={() => setPage(currentPage + 1)}
            >
              Próxima
            </button>
          </div>
        </div>
      </Panel>
    </>
  );
}
function GoalRow({ row: g }: { row: DashGoal }) {
  return (
    <tr>
      <td>{g.store_name}</td>
      <th scope="row">
        {g.label ??
          (g.group_key === null
            ? "Sem grupo identificado"
            : "Grupo sem descrição")}
      </th>
      <td>{moneyText(g.target)}</td>
      <td>{moneyText(g.net)}</td>
      <td>{percentText(g.attainment)}</td>
      <td>Indisponível</td>
      <td>
        <Badge tone={g.status === "partial" ? "warning" : "neutral"}>
          {goalStatus(g)}
        </Badge>
      </td>
    </tr>
  );
}
