import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { AuthFailure, useScope } from "@crmf/auth";
import { HourlySalesChart } from "@crmf/charts";
import { Badge, EmptyState, Icon, KpiCard, Panel } from "@crmf/ui";
import { dashError } from "./live-client";
import { moneyText, numberText, percentText } from "./live-data";
import type { TodayClient, TodayStore } from "./today-client";
import "./today.css";

const selectedStore = () => {
  const query = new URLSearchParams(window.location.search);
  return query.has("store") ? query.get("store") || "invalid" : "";
};
const timestamp = (v: string | null | undefined, zone: string) =>
  v ? new Date(v).toLocaleString("pt-BR", { timeZone: zone }) : "Indisponível";
const time = (v: string | null | undefined, zone: string) =>
  v
    ? new Date(v).toLocaleTimeString("pt-BR", {
        timeZone: zone,
        hour: "2-digit",
        minute: "2-digit",
      })
    : "Indisponível";
const change = (v: string | null) =>
  v === null
    ? "Comparação D-7 indisponível"
    : `${percentText(v)} vs. D-7 até a mesma hora local`;
const freshness = {
  ok: "Recebimento recente",
  stale: "Recebimento atrasado",
  no_data: "Sem recebimento",
} as const;

export function TodayPage({
  client,
  theme,
  onExpired,
}: {
  client?: TodayClient;
  theme: "light" | "dark";
  onExpired: () => void;
}) {
  const scope = useScope();
  const [store, setStore] = useState(selectedStore);
  const [options, setOptions] = useState<{ id: string; name: string }[]>([]);
  useEffect(() => {
    const pop = () => setStore(selectedStore());
    window.addEventListener("popstate", pop);
    return () => window.removeEventListener("popstate", pop);
  }, []);
  const query = useQuery({
    queryKey: [
      "dash-today",
      scope.user_id,
      scope.tenant_id,
      scope.store_ids,
      store,
    ],
    queryFn: ({ signal }) => {
      if (!client) throw new AuthFailure(503);
      return client.read(scope, store || undefined, signal);
    },
    retry: false,
    refetchInterval: (q) => (q.state.error ? false : 60000),
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: false,
    gcTime: 0,
  });
  const data = query.isSuccess && !query.isFetching ? query.data : undefined;
  useEffect(() => {
    if (query.isSuccess && !store)
      setOptions(query.data.stores.map(({ id, name }) => ({ id, name })));
  }, [query.isSuccess, query.data, store]);
  useEffect(() => {
    if (query.error instanceof AuthFailure && query.error.status === 401)
      onExpired();
  }, [query.error, onExpired]);
  function select(id: string) {
    const url = new URL(window.location.href);
    if (id) url.searchParams.set("store", id);
    else url.searchParams.delete("store");
    window.history.pushState(null, "", url.pathname + url.search);
    setStore(id);
  }
  const available = options.length ? options : (data?.stores ?? []);
  const blocked =
    query.error instanceof AuthFailure &&
    query.error.status === 403 &&
    query.error.kind === "module_not_in_plan";
  const summary = store ? data?.stores[0] : data?.network;
  const lastStore = store
    ? data?.stores[0]
    : data?.stores.find((s) => s.id === data.network?.last_sale?.store_id);
  const zone = lastStore?.timezone ?? "UTC";
  return (
    <div className="today-page">
      <div className="today-toolbar">
        <p className="muted">
          Hoje no fuso de cada loja · atualização automática a cada 60 segundos
        </p>
        <div className="filters-row">
          <label>
            Loja
            <select
              aria-label="Loja de hoje"
              value={store}
              onChange={(e) => select(e.target.value)}
            >
              <option value="">Todas as lojas permitidas</option>
              {store && !available.some((s) => s.id === store) && (
                <option value={store}>Loja selecionada</option>
              )}
              {available.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </select>
          </label>
          <button
            className="button button--primary"
            disabled={query.isFetching}
            onClick={() => void query.refetch()}
          >
            <Icon name="refresh" size={16} />
            Atualizar
          </button>
        </div>
      </div>
      {blocked ? (
        <section className="today-plan" aria-label="Módulo indisponível">
          <EmptyState
            icon="lock"
            title="Hoje não faz parte do plano da sua rede"
          >
            O módulo Tempo real é necessário para consultar esta tela. Nenhum
            plano foi alterado. Contate o administrador para consultar a
            disponibilidade.
          </EmptyState>
        </section>
      ) : query.isError ? (
        <div className="alert alert--error" role="alert">
          <p>{dashError(query.error)}</p>
          <button className="button" onClick={() => void query.refetch()}>
            Tentar novamente
          </button>
        </div>
      ) : !data ? (
        <p role="status">Carregando indicadores de hoje…</p>
      ) : !data.stores.length ? (
        <EmptyState title="Nenhuma loja disponível">
          Nenhuma loja está disponível para este acesso.
        </EmptyState>
      ) : (
        <>
          <p className="live-data-notice" role="status">
            Dados recebidos, não tempo real. Valores e horas sem cobertura
            permanecem indisponíveis; não significam zero nem loja offline.
          </p>
          {data.network && (
            <p className="muted small">
              {data.network.stores_with_data} de {data.network.stores_total}{" "}
              lojas com valores de hoje · {data.network.stores_stale} com
              recebimento atrasado. Totais e horas da rede somam apenas valores
              disponíveis e podem ser parciais.
            </p>
          )}
          <div className="kpi-grid today-kpis">
            <KpiCard
              label="Venda hoje"
              value={moneyText(summary?.kpis.net)}
              hint={change(summary?.kpis.net_change ?? null)}
              icon="cash"
            />
            <KpiCard
              label="Cupons hoje"
              value={numberText(summary?.kpis.coupons)}
              hint={change(summary?.kpis.coupons_change ?? null)}
              icon="cart"
            />
            <KpiCard
              label="Ticket médio"
              value={moneyText(summary?.kpis.ticket)}
              hint={change(summary?.kpis.ticket_change ?? null)}
              icon="box"
            />
            <KpiCard
              label="Última venda"
              value={time(summary?.kpis.last_sale_at, zone)}
              hint={
                lastStore
                  ? `${lastStore.name} · ${timestamp(summary?.kpis.last_sale_at, zone)} (${zone})`
                  : "Sem venda recebida para hoje"
              }
              icon="clock"
            />
          </div>
          <Panel
            title="Venda por hora"
            subtitle="7h às 22h · Hoje e mesmo dia da semana anterior (D-7)"
          >
            <HourlySalesChart hours={summary?.hours ?? []} theme={theme} />
            <p className="muted small">
              * Hora em andamento. Horas futuras e lacunas ficam vazias. D-7
              mostra a hora completa; os KPIs comparam até a mesma hora local.
              Fuso de cada loja, não do navegador.
            </p>
            <details>
              <summary>Ver valores por hora</summary>
              <div
                className="table-scroll"
                tabIndex={0}
                role="region"
                aria-label="Valores por hora"
              >
                <table>
                  <caption>
                    Valores exatos recebidos · lacunas não viram zero
                  </caption>
                  <thead>
                    <tr>
                      <th scope="col">Hora local</th>
                      <th scope="col">Hoje</th>
                      <th scope="col">D-7</th>
                    </tr>
                  </thead>
                  <tbody>
                    {summary?.hours.map((h) => (
                      <tr key={h.hour}>
                        <th scope="row">
                          {h.hour}h{h.in_progress ? " · Em andamento" : ""}
                        </th>
                        <td>{moneyText(h.net)}</td>
                        <td>{moneyText(h.previous_net)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </details>
          </Panel>
          <Panel
            title="Hoje por loja"
            subtitle="Recebimento de vendas não é heartbeat nem prova de cobertura completa"
          >
            <div
              className="table-scroll"
              tabIndex={0}
              role="region"
              aria-label="Hoje por loja"
            >
              <table className="today-stores">
                <thead>
                  <tr>
                    <th scope="col">Loja / data local</th>
                    <th scope="col">Venda hoje</th>
                    <th scope="col">Cupons</th>
                    <th scope="col">Último recebimento</th>
                    <th scope="col">Dados</th>
                  </tr>
                </thead>
                <tbody>
                  {data.stores.map((s) => (
                    <StoreRow key={s.id} store={s} />
                  ))}
                </tbody>
              </table>
            </div>
          </Panel>
        </>
      )}
    </div>
  );
}
function StoreRow({ store: s }: { store: TodayStore }) {
  return (
    <tr>
      <th scope="row">
        {s.name}
        <small>
          {s.today.split("-").reverse().join("/")} · {s.timezone}
        </small>
      </th>
      <td>
        {moneyText(s.kpis.net)}
        <small>Fora de 7h–22h: {moneyText(s.outside_window_net)}</small>
      </td>
      <td>{numberText(s.kpis.coupons)}</td>
      <td>
        {timestamp(s.freshness.last_received_at, s.timezone)}
        <small>
          {s.freshness.age_seconds === null
            ? "Sem idade informada"
            : `Há ${Math.floor(s.freshness.age_seconds / 60)} min na consulta`}
        </small>
      </td>
      <td>
        <Badge tone={s.freshness.state === "stale" ? "warning" : "neutral"}>
          {freshness[s.freshness.state]}
        </Badge>
        <small>
          Processado: {timestamp(s.freshness.data_as_of, s.timezone)}
        </small>
        <small>
          D-7:{" "}
          {
            {
              none: "Sem cobertura",
              partial: "Parcial",
              complete: "Completa",
              outside_plan: "Fora do histórico do plano",
            }[s.previous_coverage]
          }
        </small>
      </td>
    </tr>
  );
}
