import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { AuthFailure, useScope } from "@crmf/auth";
import { Badge, EmptyState, Icon, KpiCard, Panel } from "@crmf/ui";
import { DailySalesChart } from "@crmf/charts";
import { dashError } from "./live-client";
import {
  civilTodayUTC,
  moneyText,
  monthRange,
  numberText,
  percentText,
} from "./live-data";
import { canOverview, type OverviewClient } from "./overview-client";
import "./overview.css";
const filters = () => {
  const q = new URLSearchParams(location.search);
  return {
    month: q.get("month") ?? civilTodayUTC().slice(0, 7),
    stores: q.has("stores") ? (q.get("stores") ?? "").split(",") : [],
  };
};
const syncLabels = {
  ok: "Em dia",
  late: "Atrasada",
  no_contact: "Sem contato",
  inspection: "Em análise",
  initial: "Carga inicial",
  pending: "Aguardando pareamento",
  none: "Sem dispositivo",
} as const;
const dateLabel = (v: string) => v.split("-").reverse().join("/");
const variation = (v: string | null | undefined) =>
  v == null
    ? "Sem base comparável"
    : `${v.startsWith("-") ? "▼ " : v !== "0.0000" ? "▲ " : ""}${percentText(v)} vs. mesmo intervalo anterior`;
export function OverviewPage({
  client,
  theme,
  onExpired,
}: {
  client?: OverviewClient;
  theme: "light" | "dark";
  onExpired: () => void;
}) {
  const scope = useScope(),
    allowed = canOverview(scope);
  const [filter, setFilter] = useState(filters);
  const touched = useRef(new URLSearchParams(location.search).has("month"));
  const valid = /^(20\d{2}|2100)-(0[1-9]|1[0-2])$/.test(filter.month);
  const range = valid
    ? monthRange(
        Number(filter.month.slice(0, 4)),
        Number(filter.month.slice(5, 7)),
      )
    : { from: "", to: "" };
  const query = useQuery({
    queryKey: [
      "dash-overview",
      scope.user_id,
      scope.tenant_id,
      scope.store_ids,
      filter,
    ],
    queryFn: ({ signal }) => {
      if (!client) throw new AuthFailure(503);
      return client.read(scope, range.from, range.to, filter.stores, signal);
    },
    enabled: allowed && valid,
    retry: false,
    gcTime: 0,
  });
  const source = query.data?.store_options[0]?.today;
  const needsDefault =
    !touched.current && source && source.slice(0, 7) !== filter.month;
  const data =
    query.isSuccess && !query.isFetching && !needsDefault
      ? query.data
      : undefined;
  const [history, setHistory] = useState<string>();
  const [options, setOptions] = useState<{ id: string; name: string }[]>([]);
  useEffect(() => {
    if (query.data) {
      setHistory(query.data.history_from);
      setOptions(
        query.data.store_options.map(({ id, name }) => ({ id, name })),
      );
    }
  }, [query.data]);
  useEffect(() => {
    if (needsDefault && source)
      setFilter((f) => ({ ...f, month: source.slice(0, 7) }));
  }, [needsDefault, source]);
  useEffect(() => {
    const pop = () => {
      touched.current = true;
      setFilter(filters());
    };
    window.addEventListener("popstate", pop);
    return () => window.removeEventListener("popstate", pop);
  }, []);
  useEffect(() => {
    if (query.error instanceof AuthFailure && query.error.status === 401)
      onExpired();
  }, [query.error, onExpired]);
  function apply(next: typeof filter) {
    touched.current = true;
    const url = new URL(location.href);
    url.searchParams.set("month", next.month);
    if (next.stores.length)
      url.searchParams.set("stores", next.stores.join(","));
    else url.searchParams.delete("stores");
    historyPush(url);
    setFilter(next);
  }
  function historyPush(url: URL) {
    window.history.pushState(null, "", url.pathname + url.search);
  }
  const refresh = () => void query.refetch();
  if (!allowed)
    return (
      <EmptyState icon="lock" title="Visão geral restrita">
        Disponível para administradores da rede e gerentes das lojas
        autorizadas.
      </EmptyState>
    );
  return (
    <div className="overview-page">
      <div className="overview-toolbar">
        <div>
          <p>
            Dados até{" "}
            {data?.data_through
              ? new Date(data.data_through).toLocaleString("pt-BR", {
                  timeZone: "UTC",
                }) + " UTC"
              : "indisponível"}{" "}
            ·{" "}
            {data
              ? `${data.stores_ok} de ${data.stores_total} lojas em dia`
              : "verificando lojas"}
          </p>
          <small className="muted">
            Referência de processamento dos valores exibidos; não comprova
            cobertura integral.
          </small>
        </div>
        <div className="filters-row">
          <label>
            Mês e ano
            <input
              type="month"
              min={history?.slice(0, 7) ?? "2000-01"}
              max="2100-12"
              value={valid ? filter.month : ""}
              onChange={(e) => apply({ ...filter, month: e.target.value })}
            />
          </label>
          <label>
            Loja
            <select
              aria-label="Lojas da visão geral"
              value={filter.stores.join(",")}
              onChange={(e) =>
                apply({
                  ...filter,
                  stores: e.target.value ? [e.target.value] : [],
                })
              }
            >
              <option value="">Todas as lojas permitidas</option>
              {filter.stores.length > 1 && (
                <option value={filter.stores.join(",")}>
                  {filter.stores.length} lojas selecionadas
                </option>
              )}
              {filter.stores.length === 1 &&
                !options.some((s) => s.id === filter.stores[0]) && (
                  <option value={filter.stores[0]}>Loja selecionada</option>
                )}
              {options
                .filter((s) => scope.store_ids.includes(s.id))
                .map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.name}
                  </option>
                ))}
            </select>
          </label>
          <button
            className="button button--primary"
            disabled={query.isFetching || !valid}
            onClick={refresh}
          >
            <Icon name="refresh" size={16} />
            Atualizar
          </button>
        </div>
      </div>
      <div className="filters-row overview-chips">
        <button
          className="button button--ghost"
          onClick={() =>
            apply({ ...filter, month: (source ?? civilTodayUTC()).slice(0, 7) })
          }
          aria-label="Limpar filtro de período"
        >
          {filter.month || "Período inválido"} ×
        </button>
        {filter.stores.length > 0 && (
          <button
            className="button button--ghost"
            onClick={() => apply({ ...filter, stores: [] })}
          >
            Limpar filtro de lojas ×
          </button>
        )}
        {data && (
          <>
            <Badge tone={data.coverage === "complete" ? "success" : "warning"}>
              {data.coverage === "complete"
                ? "Cobertura completa"
                : data.coverage === "partial"
                  ? "Dados parciais"
                  : "Sem base"}
            </Badge>
            {data.store_options.some((s) =>
              s.today.startsWith(filter.month),
            ) && <Badge tone="accent">Mês em andamento</Badge>}
          </>
        )}
      </div>
      {!valid ? (
        <div className="alert alert--error" role="alert">
          Informe um mês e ano válidos.
        </div>
      ) : query.isError ? (
        <div className="alert alert--error" role="alert">
          <p>{dashError(query.error)}</p>
          <button className="button" onClick={refresh}>
            Tentar novamente
          </button>
        </div>
      ) : !data ? (
        <p role="status">Carregando visão geral…</p>
      ) : (
        <>
          <p className="live-data-notice" role="status">
            {data.stores_with_data} de {data.stores_total} lojas com valores no
            período.{" "}
            {data.coverage !== "complete"
              ? "Dados ausentes não são venda zero. Totais podem ser parciais."
              : "Cobertura completa do recorte efetivo de cada loja."}{" "}
            Comparativos exigem cobertura completa nos dois intervalos e as
            mesmas lojas.
          </p>
          {data.stores.some((s) => s.sync_state !== "ok") && (
            <div className="alert" role="status">
              Há lojas com sincronização pendente ou que precisam de atenção.
              Consulte o estado por loja; ausência de dados não comprova falta
              de vendas.
            </div>
          )}
          <div className="kpi-grid overview-kpis">
            <KpiCard
              label="Venda líquida"
              value={moneyText(data.totals.net_sales)}
              hint={variation(data.changes?.net_sales)}
              icon="cash"
            />
            <KpiCard
              label="Cupons"
              value={numberText(data.totals.coupons)}
              hint={variation(data.changes?.coupons)}
              icon="cart"
            />
            <KpiCard
              label="Ticket médio"
              value={moneyText(data.totals.ticket)}
              hint={variation(data.changes?.ticket)}
              icon="box"
            />
            <KpiCard
              label="Itens por cupom"
              value={numberText(data.totals.items_per_coupon, 1)}
              hint={variation(data.changes?.items_per_coupon)}
              icon="box"
            />
            <KpiCard
              label="Margem bruta"
              value="Indisponível"
              hint="CMV também indisponível: custo histórico não homologado"
              icon="target"
            />
          </div>
          <Panel
            title="Venda líquida por dia"
            subtitle={`${dateLabel(data.from)} a ${dateLabel(data.to)} · calendário local das lojas`}
          >
            <DailySalesChart days={data.daily} theme={theme} />
            <p className="muted small">
              Barras: mês selecionado. Linha: mesmo dia do mês anterior. Lacunas
              e dias futuros não viram zero; a tabela informa cobertura e
              quantidade de lojas com valores.
            </p>
            <details>
              <summary>Ver tabela diária</summary>
              <div
                className="table-scroll"
                tabIndex={0}
                role="region"
                aria-label="Venda líquida por dia"
              >
                <table>
                  <thead>
                    <tr>
                      <th scope="col">Data</th>
                      <th scope="col">Venda líquida</th>
                      <th scope="col">Mês anterior</th>
                      <th scope="col">Cobertura</th>
                      <th scope="col">Lojas com valores</th>
                    </tr>
                  </thead>
                  <tbody>
                    {data.daily.map((d) => (
                      <tr key={d.day}>
                        <th scope="row">{dateLabel(d.day)}</th>
                        <td>{moneyText(d.net_sales)}</td>
                        <td>{moneyText(d.prev_net_sales)}</td>
                        <td>
                          {d.coverage === "complete"
                            ? "Completa"
                            : d.coverage === "partial"
                              ? "Parcial"
                              : "Sem base"}
                        </td>
                        <td>
                          {d.stores_with_data} de {data.stores_total}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </details>
            <p className="muted">
              Melhor dia completo:{" "}
              {data.best_day
                ? `${dateLabel(data.best_day.day)} (${moneyText(data.best_day.net_sales)})`
                : "Indisponível"}
              . Média por dia completo: {moneyText(data.average_day)}. Base:{" "}
              {data.complete_days} dias completos com valores em todas as lojas.
            </p>
          </Panel>
          <div className="two-columns overview-columns">
            <Panel
              title="Por loja"
              subtitle="Ordenado por venda líquida recebida"
            >
              <p className="small muted">
                Role a tabela horizontalmente para ver todas as colunas.
              </p>
              <div
                className="table-scroll"
                tabIndex={0}
                role="region"
                aria-label="Resumo por loja"
              >
                <table className="overview-stores">
                  <thead>
                    <tr>
                      <th scope="col">Loja</th>
                      <th scope="col">Venda líquida</th>
                      <th scope="col">Variação</th>
                      <th scope="col">Margem</th>
                      <th scope="col">Dados</th>
                    </tr>
                  </thead>
                  <tbody>
                    {data.stores.map((s) => (
                      <tr key={s.id}>
                        <th scope="row">
                          {s.name}
                          <small>
                            {s.locality ?? "Localidade não informada"}
                          </small>
                          <small>
                            {s.from <= s.to
                              ? `${dateLabel(s.from)} a ${dateLabel(s.to)}`
                              : "Fora do período disponível"}{" "}
                            · {s.timezone}
                          </small>
                        </th>
                        <td>{moneyText(s.net_sales)}</td>
                        <td>{variation(s.changes?.net_sales)}</td>
                        <td>Indisponível</td>
                        <td>
                          <Badge
                            tone={s.sync_state === "ok" ? "success" : "warning"}
                          >
                            {syncLabels[s.sync_state]}
                          </Badge>
                          <small>
                            Cobertura:{" "}
                            {s.coverage === "complete"
                              ? "completa"
                              : s.coverage === "partial"
                                ? "parcial"
                                : "sem base"}
                          </small>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
                {!data.stores.length && (
                  <EmptyState title="Nenhuma loja disponível">
                    Não há lojas ativas neste escopo.
                  </EmptyState>
                )}
              </div>
            </Panel>
            <Panel
              title="Onde agir"
              subtitle="Recomendações dependem de regras homologadas"
            >
              <EmptyState title="Recomendações indisponíveis">
                Não foram presumidas quedas, prioridades ou oportunidades sem
                critérios validados.
              </EmptyState>
            </Panel>
          </div>
          <Panel
            title="Venda por categoria"
            subtitle="Participação na venda líquida"
          >
            <EmptyState icon="box" title="Categorias indisponíveis">
              O catálogo de produtos e a classificação dos grupos ainda precisam
              ser coletados e homologados.
            </EmptyState>
          </Panel>
        </>
      )}
    </div>
  );
}
