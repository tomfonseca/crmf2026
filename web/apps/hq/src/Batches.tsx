import { useEffect, useMemo, useState, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { Heading, NetworkCard } from "./NetworkPresentation";
import { StoreFailure, type StoreClient } from "./stores-client";
import type { NetworkClient } from "./networks-client";
import {
  batchMessage,
  type BatchClient,
  type SalesBatch,
} from "./batches-client";
import "./devices.css";
import "./batches.css";

export const batchStatus: Record<SalesBatch["state"], [string, string]> = {
  receiving: ["Recebendo", "info"],
  received: ["Recebido", "warn"],
  processed: ["Processado", "ok"],
  failed: ["Falhou", "danger"],
  stalled: ["Parado", "stalled"],
};
const rank: Record<SalesBatch["state"], number> = {
  processed: 1,
  received: 2,
  receiving: 3,
  stalled: 4,
  failed: 5,
};
export const periods = {
  "24h": { label: "Últimas 24 h", ms: 24 * 3600e3, buckets: 24 },
  "7d": { label: "Últimos 7 dias", ms: 7 * 24 * 3600e3, buckets: 28 },
  "30d": { label: "Últimos 30 dias", ms: 30 * 24 * 3600e3, buckets: 30 },
} as const;
export type Period = keyof typeof periods;

export function shortID(id: string) {
  return id.slice(0, 8);
}
export function size(bytes: number) {
  if (bytes < 1000) return `${bytes} B`;
  if (bytes < 1e6)
    return `${Math.round(bytes / 1000).toLocaleString("pt-BR")} KB`;
  return `${(bytes / 1e6).toLocaleString("pt-BR", { maximumFractionDigits: 1 })} MB`;
}
function day(value: string) {
  return value ? value.split("-").reverse().join("/") : "";
}
export function dataWindow(b: SalesBatch) {
  if (!b.window_from) return "—";
  return b.window_to && b.window_to !== b.window_from
    ? `${day(b.window_from)} – ${day(b.window_to)}`
    : day(b.window_from);
}
function clock(value: string, withDate = false) {
  return new Date(value).toLocaleString("pt-BR", {
    ...(withDate ? { day: "2-digit", month: "2-digit" } : {}),
    hour: "2-digit",
    minute: "2-digit",
  });
}
const updatedAt = (b: SalesBatch) =>
  b.processed_at ?? b.attempts[0]?.occurred_at ?? b.received_at;
export const eventText: Record<string, string> = {
  ok: "Concluído",
  hash_mismatch: "Hash do arquivo divergente",
  size_mismatch: "Tamanho do arquivo divergente",
  window_invalid: "Janela de envio inválida",
  policy_denied: "Envio não permitido pela política",
  storage_uncertain: "Armazenamento não confirmado",
  invalid: "Requisição inválida",
  denied: "Acesso negado",
  conflict: "Conflito no recebimento",
  not_found: "Recebimento não encontrado",
  internal: "Falha interna",
};
const stepText: Record<string, string> = {
  capture_authorization: "Autorização de captura",
  reserve: "Reserva",
  upload: "Envio",
  complete: "Confirmação",
  inspect: "Consulta",
};
const outcomeText = { ok: "Sucesso", refused: "Recusado", error: "Erro" };
export function elapsed(at: string, now: number) {
  const seconds = Math.max(0, Math.floor((now - Date.parse(at)) / 1000));
  if (seconds < 60) return `${seconds} s`;
  if (seconds < 3600) return `${Math.floor(seconds / 60)} min`;
  if (seconds < 86400) return `${Math.floor(seconds / 3600)} h`;
  return `${Math.floor(seconds / 86400)} d`;
}

export type TimelineRow = {
  store: string;
  name: string;
  cells: (SalesBatch["state"] | null)[];
};
export function buildTimeline(
  items: SalesBatch[],
  from: number,
  to: number,
  buckets: number,
): TimelineRow[] {
  const width = (to - from) / buckets;
  const rows = new Map<string, TimelineRow>();
  for (const b of items) {
    const at = Date.parse(b.received_at);
    if (at < from || at >= to) continue;
    let row = rows.get(b.store_id);
    if (!row) {
      row = {
        store: b.store_id,
        name: b.store_name,
        cells: Array(buckets).fill(null),
      };
      rows.set(b.store_id, row);
    }
    const i = Math.min(buckets - 1, Math.floor((at - from) / width));
    const current = row.cells[i];
    if (!current || rank[b.state] > rank[current]) row.cells[i] = b.state;
  }
  return [...rows.values()].sort((a, b) => a.name.localeCompare(b.name));
}

function link(navigate: (path: string) => void, path: string, text: ReactNode) {
  return (
    <a
      href={path}
      onClick={(e) => {
        e.preventDefault();
        navigate(path);
      }}
    >
      {text}
    </a>
  );
}

export function SalesMonitor({
  client,
  networks,
  stores,
  navigate,
  onExpired,
  now = Date.now,
}: {
  client?: BatchClient;
  networks?: NetworkClient;
  stores?: StoreClient;
  navigate: (path: string) => void;
  onExpired: () => void;
  now?: () => number;
}) {
  const [tenant, setTenant] = useState(""),
    [store, setStore] = useState(""),
    [period, setPeriod] = useState<Period>("24h"),
    [situation, setSituation] = useState(""),
    [anchor, setAnchor] = useState(now);
  const from = anchor - periods[period].ms;
  const query = useQuery({
    queryKey: ["hq-batches", tenant, store, period, anchor],
    queryFn: ({ signal }) =>
      client!.list(
        {
          from: new Date(from).toISOString(),
          to: new Date(anchor).toISOString(),
          tenantId: tenant || undefined,
          storeId: store || undefined,
        },
        signal,
      ),
    enabled: !!client,
  });
  const [tick, setTick] = useState(now);
  useEffect(() => {
    const timer = setInterval(() => setTick(now()), 1000);
    return () => clearInterval(timer);
  }, [now]);
  const freshness = useQuery({
    queryKey: ["hq-store-freshness", tenant, anchor],
    queryFn: ({ signal }) => client!.freshness(tenant || undefined, signal),
    enabled: !!client,
    refetchInterval: 30000,
  });
  const networkQuery = useQuery({
    queryKey: ["hq-batch-networks"],
    queryFn: ({ signal }) => networks!.list("", signal),
    enabled: !!networks,
  });
  const storeQuery = useQuery({
    queryKey: ["hq-batch-stores", tenant],
    queryFn: ({ signal }) => stores!.list("", signal, tenant || undefined),
    enabled: !!stores,
  });
  useEffect(() => {
    if (query.error instanceof StoreFailure && query.error.status === 401)
      onExpired();
  }, [query.error, onExpired]);
  useEffect(() => {
    if (
      freshness.error instanceof StoreFailure &&
      freshness.error.status === 401
    )
      onExpired();
  }, [freshness.error, onExpired]);
  const items = useMemo(
    () =>
      [...(query.data?.items ?? [])].sort((a, b) =>
        updatedAt(b).localeCompare(updatedAt(a)),
      ),
    [query.data],
  );
  const shown = situation ? items.filter((b) => b.state === situation) : items;
  const timeline = useMemo(
    () =>
      buildTimeline(
        query.data?.items ?? [],
        from,
        anchor,
        periods[period].buckets,
      ),
    [query.data, from, anchor, period],
  );
  const bucketLabel = (i: number) =>
    clock(
      new Date(
        from + (i * periods[period].ms) / periods[period].buckets,
      ).toISOString(),
      period !== "24h",
    );

  if (!client)
    return (
      <section className="devices-page">
        <Heading title="Monitor de envios" />
        <p role="alert" className="qg-banner warn">
          Monitor de envios indisponível neste ambiente.
        </p>
      </section>
    );

  return (
    <section className="devices-page batches-page">
      <Heading
        title="Monitor de envios"
        subtitle="Lotes de vendas enviados pelos agentes e seu processamento."
        action={
          <button onClick={() => setAnchor(now())} disabled={query.isFetching}>
            Atualizar
          </button>
        }
      />
      <section aria-label="Frescor por loja">
        {freshness.isPending ? (
          <p role="status">Carregando frescor…</p>
        ) : freshness.isError ? (
          <p role="alert" className="qg-banner danger">
            {batchMessage(freshness.error)}
          </p>
        ) : (
          <>
            <div className="batch-freshness">
              {freshness.data.items
                .filter((s) => !store || s.store_id === store)
                .map((s) => {
                  const stale =
                    !!s.last_sent_at &&
                    s.interval_seconds > 0 &&
                    tick - Date.parse(s.last_sent_at) >
                      3 * s.interval_seconds * 1000;
                  return (
                    <article
                      key={s.store_id}
                      className={`networks-card ${stale ? "freshness-stale" : ""}`}
                    >
                      <h2>{s.store_name}</h2>
                      <p>
                        {s.last_sent_at
                          ? `Último envio há ${elapsed(s.last_sent_at, tick)}`
                          : "Nenhum envio registrado"}
                      </p>
                      {stale && <strong>Envio atrasado</strong>}
                      {s.last_event_at && (
                        <p>Último evento há {elapsed(s.last_event_at, tick)}</p>
                      )}
                      {s.last_error_code && (
                        <p>
                          Última falha:{" "}
                          {eventText[s.last_error_code] ?? s.last_error_code}
                        </p>
                      )}
                    </article>
                  );
                })}
            </div>
            {!freshness.data.items.length && <p>Nenhuma loja encontrada.</p>}
            {freshness.data.truncated && (
              <p>Mostrando as primeiras 100 lojas. Filtre por rede.</p>
            )}
          </>
        )}
      </section>
      <div className="qg-filters">
        <label>
          Rede
          <select
            value={tenant}
            onChange={(e) => {
              setTenant(e.target.value);
              setStore("");
            }}
          >
            <option value="">Todas</option>
            {networkQuery.data?.items.map((n) => (
              <option key={n.id} value={n.id}>
                {n.profile?.data.display_name || n.legal_name}
              </option>
            ))}
          </select>
        </label>
        <label>
          Loja
          <select value={store} onChange={(e) => setStore(e.target.value)}>
            <option value="">Todas</option>
            {storeQuery.data?.items.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </select>
        </label>
        <label>
          Período
          <select
            value={period}
            onChange={(e) => setPeriod(e.target.value as Period)}
          >
            {Object.entries(periods).map(([key, p]) => (
              <option key={key} value={key}>
                {p.label}
              </option>
            ))}
          </select>
        </label>
        <label>
          Situação
          <select
            value={situation}
            onChange={(e) => setSituation(e.target.value)}
          >
            <option value="">Todas</option>
            {Object.entries(batchStatus).map(([key, [label]]) => (
              <option key={key} value={key}>
                {label}
              </option>
            ))}
          </select>
        </label>
      </div>
      {query.isPending ? (
        <p role="status">Carregando envios…</p>
      ) : query.isError ? (
        <p role="alert" className="qg-banner danger">
          {batchMessage(query.error)}
        </p>
      ) : (
        <>
          <NetworkCard
            title={`Linha do tempo (${periods[period].label.replace(/^Últim[ao]s /, "")})`}
            subtitle="Um bloco por intervalo; a cor indica a situação mais recente pendente"
          >
            {timeline.length ? (
              <>
                <div
                  className="qg-timeline batches-timeline"
                  aria-hidden="true"
                >
                  {timeline.map((row) => (
                    <div
                      key={row.store}
                      style={{
                        gridTemplateColumns: `120px repeat(${periods[period].buckets}, minmax(8px, 1fr))`,
                      }}
                    >
                      <span>{row.name}</span>
                      {row.cells.map((cell, i) => (
                        <i
                          key={i}
                          className={cell ? batchStatus[cell][1] : ""}
                          title={`${row.name} · ${bucketLabel(i)} · ${cell ? batchStatus[cell][0] : "Nenhum lote"}`}
                        />
                      ))}
                    </div>
                  ))}
                  <p className="batches-axis">
                    <span>{clock(new Date(from).toISOString(), true)}</span>
                    <span>agora</span>
                  </p>
                </div>
                <p className="batches-legend">
                  {Object.values(batchStatus).map(([label, tone]) => (
                    <span key={label}>
                      <i className={tone} /> {label}
                    </span>
                  ))}
                  <span>
                    <i /> Nenhum lote
                  </span>
                </p>
                <details>
                  <summary>Ver como tabela</summary>
                  <table
                    className="devices-table"
                    aria-label="Linha do tempo acessível"
                  >
                    <thead>
                      <tr>
                        <th scope="col">Loja</th>
                        <th scope="col">Início do intervalo</th>
                        <th scope="col">Situação</th>
                      </tr>
                    </thead>
                    <tbody>
                      {timeline.flatMap((row) =>
                        row.cells.flatMap((cell, i) =>
                          cell
                            ? [
                                <tr key={`${row.store}-${i}`}>
                                  <td>{row.name}</td>
                                  <td>{bucketLabel(i)}</td>
                                  <td>{batchStatus[cell][0]}</td>
                                </tr>,
                              ]
                            : [],
                        ),
                      )}
                    </tbody>
                  </table>
                </details>
              </>
            ) : (
              <p className="device-empty">Nenhum lote recebido no período.</p>
            )}
          </NetworkCard>
          <section className="networks-card">
            {shown.length ? (
              <div className="devices-table-scroll">
                <table className="devices-table" aria-label="Lotes">
                  <thead>
                    <tr>
                      <th scope="col">Lote</th>
                      <th scope="col">Loja</th>
                      <th scope="col">Janela de dados</th>
                      <th scope="col">Tamanho</th>
                      <th scope="col">Situação</th>
                      <th scope="col">Atualizado</th>
                    </tr>
                  </thead>
                  <tbody>
                    {shown.map((b) => (
                      <tr key={b.id}>
                        <th scope="row">
                          {link(
                            navigate,
                            `/batches/${b.id}`,
                            <code>#{shortID(b.id)}</code>,
                          )}
                        </th>
                        <td>{b.store_name}</td>
                        <td>{dataWindow(b)}</td>
                        <td>
                          {size(b.size_bytes)} ·{" "}
                          {b.row_count.toLocaleString("pt-BR")} linhas
                        </td>
                        <td>
                          <span
                            className={`qg-pill ${batchStatus[b.state][1]}`}
                          >
                            {batchStatus[b.state][0]}
                          </span>
                        </td>
                        <td>{clock(updatedAt(b), period !== "24h")}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <p className="device-empty">
                Nenhum lote encontrado com estes filtros.
              </p>
            )}
            <p className="batches-footer">
              <span>
                {shown.length.toLocaleString("pt-BR")} de{" "}
                {items.length.toLocaleString("pt-BR")}
                {query.data?.truncated ? "+" : ""} lotes no período · ordenados
                por atualização
              </span>
              {query.data?.truncated && (
                <span>Mostrando os 500 mais recentes. Reduza o período.</span>
              )}
            </p>
          </section>
        </>
      )}
    </section>
  );
}

function Values({ items }: { items: [string, ReactNode][] }) {
  return (
    <dl className="networks-values">
      {items.map(([label, value]) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd>{value}</dd>
        </div>
      ))}
    </dl>
  );
}

export function SalesBatchDetail({
  client,
  id,
  navigate,
  onExpired,
}: {
  client?: BatchClient;
  id: string;
  navigate: (path: string) => void;
  onExpired: () => void;
}) {
  const query = useQuery({
    queryKey: ["hq-batch", id],
    queryFn: ({ signal }) => client!.get(id, signal),
    enabled: !!client,
  });
  useEffect(() => {
    if (query.error instanceof StoreFailure && query.error.status === 401)
      onExpired();
  }, [query.error, onExpired]);
  const trail = "CLIENTES › MONITOR DE ENVIOS";
  if (!client || query.isError)
    return (
      <section className="devices-page">
        <Heading title={`Lote #${shortID(id)}`} trail={trail} />
        <p role="alert" className="qg-banner danger">
          {client
            ? batchMessage(query.error)
            : "Monitor de envios indisponível."}
        </p>
        <p>{link(navigate, "/batches", "Voltar para o monitor de envios")}</p>
      </section>
    );
  if (query.isPending)
    return (
      <section className="devices-page">
        <p role="status">Carregando lote…</p>
      </section>
    );
  const b = query.data;
  const banner =
    b.state === "processed"
      ? ["ok", `Processado em ${clock(b.processed_at!, true)}.`]
      : b.state === "failed"
        ? [
            "danger",
            `Falhou: ${eventText[b.last_error_code ?? ""] ?? b.last_error_code ?? "Falha no envio"}.`,
          ]
        : b.state === "stalled"
          ? ["warn", "Parado: sem novos eventos há mais de 15 minutos."]
          : b.state === "received"
            ? [
                "warn",
                "Recebido pela central e ainda não processado. O agente solicita o processamento logo após o envio; se continuar assim, verifique o dispositivo.",
              ]
            : [
                "",
                "Recebimento em andamento: o agente ainda está enviando o arquivo.",
              ];
  const steps: [string, boolean, string][] = [
    [
      "Recebido",
      b.state === "received" || b.state === "processed",
      b.state === "received" || b.state === "processed"
        ? `${clock(b.received_at)} · ${size(b.size_bytes)}`
        : b.state === "receiving"
          ? "Envio em andamento"
          : "Recebimento não concluído",
    ],
    [
      "Processado",
      b.state === "processed",
      b.processed_at ? clock(b.processed_at) : "Aguardando",
    ],
  ];
  return (
    <section className="devices-page batch-detail">
      <Heading
        title={`Lote #${shortID(b.id)}`}
        trail={trail}
        subtitle={`${b.store_name} · vendas`}
      />
      <p className={`qg-banner ${banner[0]}`} role="status">
        {banner[1]}
      </p>
      <div className="device-store-grid">
        <NetworkCard title={`Lote #${shortID(b.id)}`}>
          <Values
            items={[
              [
                "Loja",
                <>
                  {link(navigate, `/stores/${b.store_id}`, b.store_name)} ·{" "}
                  {b.network_name}
                </>,
              ],
              [
                "Dispositivo",
                <>
                  {link(
                    navigate,
                    `/stores/${b.store_id}/devices/${b.device_id}`,
                    b.device_name,
                  )}
                  <br />
                  <code>{shortID(b.device_id)}…</code>
                </>,
              ],
              ["Janela de dados", dataWindow(b)],
              [
                "Tamanho",
                `${size(b.size_bytes)} · ${b.row_count.toLocaleString("pt-BR")} linhas`,
              ],
              [
                "Agente",
                b.connector_version
                  ? `agente ${b.connector_version}`
                  : "Não informado",
              ],
              [
                "Hash",
                <code key="h">
                  sha256:{b.sha256.slice(0, 4)}…{b.sha256.slice(-4)}
                </code>,
              ],
            ]}
          />
        </NetworkCard>
        <NetworkCard title="Etapas">
          <ol className="batch-steps" aria-label="Etapas">
            {steps.map(([label, done, detail]) => (
              <li key={label} className={done ? "done" : "pending"}>
                <span aria-hidden="true">{done ? "✓" : "…"}</span>
                <div>
                  <strong>{label}</strong>
                  <small>{detail}</small>
                </div>
              </li>
            ))}
          </ol>
        </NetworkCard>
      </div>
      <NetworkCard title="Tentativas e falhas">
        {b.attempts.length ? (
          <ol className="batch-attempts" aria-label="Tentativas">
            {[...b.attempts].reverse().map((a, i) => (
              <li key={i}>
                <strong>
                  {stepText[a.step]} · {outcomeText[a.outcome]}
                </strong>
                <p>
                  {eventText[a.code] ?? a.code} ·{" "}
                  <time dateTime={a.occurred_at}>
                    {clock(a.occurred_at, true)}
                  </time>{" "}
                  · {a.duration_ms} ms
                </p>
              </li>
            ))}
          </ol>
        ) : (
          <p>Nenhuma tentativa registrada.</p>
        )}
        <p className="hq-muted batches-note">
          Até 20 eventos mais recentes. Apenas metadados: nenhum dado de vendas,
          clientes ou credenciais.
        </p>
      </NetworkCard>
    </section>
  );
}
