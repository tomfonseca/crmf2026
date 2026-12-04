import { useEffect, useState } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { Heading, NetworkCard } from "./NetworkPresentation";
import { NetworkFailure, type NetworkClient } from "./networks-client";
import { StoreFailure } from "./stores-client";
import {
  type DeviceSyncClient,
  type DeviceFilter,
  syncLabels,
  duration,
  relative,
} from "./device-sync-client";
import { useDevicePolling } from "./useDevicePolling";
import "./devices.css";

export const deviceNetworkKey = "crmf.device.network";
export function Devices({
  networks,
  client,
  navigate,
  onExpired,
  canWrite = false,
}: {
  networks?: NetworkClient;
  client?: DeviceSyncClient;
  navigate: (path: string) => void;
  onExpired: () => void;
  canWrite?: boolean;
}) {
  const [selected, setSelected] = useState(() => {
    try {
      return localStorage.getItem(deviceNetworkKey) ?? "";
    } catch {
      return "";
    }
  });
  const [q, setQ] = useState(""),
    [status, setStatus] = useState<DeviceFilter>("all"),
    [cursor, setCursor] = useState(""),
    [back, setBack] = useState<string[]>([]),
    [counter, setCounter] = useState("");
  const interval = useDevicePolling();
  const nets = useInfiniteQuery({
    queryKey: ["device-networks"],
    enabled: !!networks,
    initialPageParam: "",
    queryFn: ({ pageParam, signal }) => networks!.list(pageParam, signal),
    getNextPageParam: (p) => p.next_cursor,
    retry: false,
  });
  const options = nets.data?.pages.flatMap((p) => p.items) ?? [];
  const tenant = options.some((n) => n.id === selected)
    ? selected
    : selected && nets.hasNextPage
      ? ""
      : (options[0]?.id ?? "");
  useEffect(() => {
    if (
      selected &&
      !options.some((n) => n.id === selected) &&
      nets.hasNextPage &&
      !nets.isFetchingNextPage
    )
      void nets.fetchNextPage();
  }, [
    selected,
    options,
    nets.hasNextPage,
    nets.isFetchingNextPage,
    nets.fetchNextPage,
  ]);
  const network = options.find((n) => n.id === tenant);
  const query = useQuery({
    queryKey: ["device-overview", tenant, q, status, cursor],
    enabled: !!tenant && !!client,
    queryFn: ({ signal }) =>
      client!.overview({ tenant_id: tenant, q, status, cursor }, signal),
    refetchInterval: interval,
    refetchIntervalInBackground: false,
    retry: false,
  });
  useEffect(() => {
    if (tenant) {
      try {
        localStorage.setItem(deviceNetworkKey, tenant);
      } catch {
        /* private browsing */
      }
    }
  }, [tenant]);
  useEffect(() => {
    if (
      [nets.error, query.error].some(
        (e) =>
          (e instanceof StoreFailure || e instanceof NetworkFailure) &&
          e.status === 401,
      )
    )
      onExpired();
  }, [nets.error, query.error, onExpired]);
  function filter(next: DeviceFilter, pick = "") {
    setStatus(next);
    setCounter(pick);
    setCursor("");
    setBack([]);
  }
  const page = query.data;
  const rows =
    page?.items.map((r) => ({
      ...r,
      device: r.device.status === "none" ? undefined : r.device,
    })) ?? [];
  const newPath = `/devices/new?tenant_id=${tenant}`;
  return (
    <section className="devices-page plans-page" aria-label="Dispositivos">
      <Heading
        title="Dispositivos"
        trail="OPERAÇÃO"
        subtitle="Um dispositivo ativo por loja"
        action={
          canWrite &&
          tenant && (
            <button className="qg-primary" onClick={() => navigate(newPath)}>
              + Novo dispositivo
            </button>
          )
        }
      />
      <label className="devices-store-filter">
        Rede
        {options.length === 1 && !nets.hasNextPage ? (
          <strong>
            {network?.profile?.data.display_name || network?.legal_name}
          </strong>
        ) : (
          <select
            value={tenant}
            onChange={(e) => {
              setSelected(e.target.value);
              filter("all");
            }}
            aria-label="Rede dos dispositivos"
          >
            {options.map((n) => (
              <option key={n.id} value={n.id}>
                {n.profile?.data.display_name || n.legal_name}
              </option>
            ))}
          </select>
        )}
      </label>
      {nets.hasNextPage && (
        <button
          disabled={nets.isFetchingNextPage}
          onClick={() => void nets.fetchNextPage()}
        >
          Mais redes
        </button>
      )}
      {nets.isError || query.isError || !client ? (
        <NetworkCard title="Não foi possível carregar">
          <p role="alert">
            {!client
              ? "Resumo de sincronização indisponível. Aguarde a integração da API F5B."
              : "Não foi possível carregar os dispositivos."}
          </p>
          <button
            onClick={() => {
              void nets.refetch();
              void query.refetch();
            }}
          >
            Tentar de novo
          </button>
        </NetworkCard>
      ) : nets.isPending ? (
        <p role="status">Carregando dispositivos…</p>
      ) : !tenant ? (
        <p>Nenhuma rede disponível.</p>
      ) : (
        <>
          <div className="device-counters">
            {(
              [
                ["ok", "Em dia", "all", "inclui carga inicial"],
                ["late", "Atrasados", "attention", "precisam de atenção"],
                ["no_contact", "Sem contato", "attention", "sem heartbeat"],
                ["pending", "Aguardando pareamento", "pending", "lojas"],
                [
                  "inspection",
                  "Lotes em inspeção",
                  "attention",
                  "retido na central",
                ],
              ] as const
            ).map(([key, label, next, caption]) => (
              <button
                key={key}
                className={
                  ["late", "no_contact", "inspection"].includes(key) &&
                  (page?.counters[key] ?? 0) > 0
                    ? `has-alert ${key === "no_contact" ? "danger" : "warn"}`
                    : undefined
                }
                aria-pressed={counter === key}
                title={key === "ok" ? "Inclui carga inicial" : label}
                onClick={() => filter(next, key)}
              >
                <small>{label}</small>
                <strong>{page?.counters[key] ?? "—"}</strong>
                <small className="device-counter-caption">{caption}</small>
              </button>
            ))}
          </div>
          <div className="device-filters">
            <input
              aria-label="Buscar loja, filial ou dispositivo"
              maxLength={200}
              placeholder="Buscar loja, filial ou dispositivo"
              value={q}
              onChange={(e) => {
                setQ(e.target.value);
                setCursor("");
                setBack([]);
              }}
            />
            <div className="device-segments" role="group" aria-label="Situação">
              {(
                [
                  ["all", "Todos"],
                  ["attention", "Precisa de atenção"],
                  ["pending", "Aguardando"],
                  ["revoked", "Revogados"],
                ] as const
              ).map(([key, label]) => (
                <button
                  key={key}
                  aria-pressed={status === key && !counter}
                  onClick={() => filter(key)}
                >
                  {label} · {page?.counters[key] ?? "—"}
                </button>
              ))}
            </div>
          </div>
          <NetworkCard title="Lojas da rede">
            {query.isPending ? (
              <p role="status">Carregando dispositivos…</p>
            ) : !page?.counters.all ? (
              <div className="device-empty">
                <strong>Esta rede ainda não tem lojas</strong>
                <p>Cadastre as lojas antes de configurar os dispositivos.</p>
              </div>
            ) : !rows.length ? (
              <p>Nenhum resultado para estes filtros.</p>
            ) : (
              <>
                {page.items.every((r) => r.device.status === "none") &&
                  !q &&
                  status === "all" && (
                    <p className="qg-banner">
                      Nenhuma loja com dispositivo.{" "}
                      {canWrite && (
                        <button onClick={() => navigate(newPath)}>
                          Cadastrar o primeiro dispositivo
                        </button>
                      )}
                    </p>
                  )}
                <div
                  className="devices-table-scroll"
                  tabIndex={0}
                  role="region"
                  aria-label="Lojas e sincronização"
                >
                  <table className="devices-table device-overview-table">
                    <thead>
                      <tr>
                        {[
                          "Loja",
                          "Filial no ERP",
                          "Dispositivo",
                          "Situação",
                          "Sincronização",
                          "Intervalo",
                          "Último contato",
                          "",
                        ].map((c) => (
                          <th key={c} scope="col">
                            {c}
                          </th>
                        ))}
                      </tr>
                    </thead>
                    <tbody>
                      {rows.map((r) => {
                        const [label, tone] = syncLabels[r.sync_state];
                        const target = r.device
                          ? r.device.status === "pending"
                            ? `${newPath}&store=${r.store.id}`
                            : `/devices/${r.store.id}/${r.device.id}`
                          : `${newPath}&store=${r.store.id}`;
                        return (
                          <tr key={r.store.id}>
                            <th scope="row">
                              {r.device?.status === "active" ||
                              (canWrite && r.device) ? (
                                <a
                                  href={target}
                                  onClick={(e) => {
                                    e.preventDefault();
                                    navigate(target);
                                  }}
                                >
                                  {r.store.name}
                                </a>
                              ) : (
                                r.store.name
                              )}
                              {r.revoked_count > 0 && (
                                <small className="device-note">
                                  {r.revoked_count} dispositivo(s) anterior(es)
                                  revogado(s)
                                </small>
                              )}
                            </th>
                            <td data-label="Filial no ERP">
                              {r.source_store ?? "—"}
                            </td>
                            <td data-label="Dispositivo">
                              <span className="device-mobile-source">
                                {r.source_store
                                  ? `filial ${r.source_store} · `
                                  : "sem filial vinculada"}
                              </span>
                              <span
                                className="device-name"
                                title={r.device?.name}
                              >
                                {r.device?.name ?? (
                                  <span className="device-desktop-only">—</span>
                                )}
                              </span>
                              <small className="device-note">
                                {r.device?.status === "pending"
                                  ? `código vence em ${r.pairing_expires_at ? duration(Math.max(0, (Date.parse(r.pairing_expires_at) - query.dataUpdatedAt) / 1000)) : "—"}`
                                  : r.device
                                    ? [r.device.agent_version, r.device.os]
                                        .filter(Boolean)
                                        .join(" · ") || "Não informado"
                                    : ""}
                              </small>
                            </td>
                            <td data-label="Situação">
                              <span
                                className={`qg-pill ${r.device?.status === "active" ? "ok" : r.device?.status === "pending" ? "warn" : "neutral"}`}
                              >
                                {r.device
                                  ? r.device.status === "active"
                                    ? "Ativo"
                                    : "Aguardando pareamento"
                                  : "Sem dispositivo"}
                              </span>
                            </td>
                            <td data-label="Sincronização">
                              {label === "—" ? (
                                "—"
                              ) : (
                                <span className={`qg-pill ${tone}`}>
                                  {label}
                                </span>
                              )}
                              {label !== "—" && (
                                <small className="device-note">
                                  {r.sync_state === "initial"
                                    ? `histórico ${r.history_percent ?? "—"}%`
                                    : r.sync_state === "inspection"
                                      ? `${r.inspection_count} lote(s) em inspeção`
                                      : r.data_age_seconds === undefined
                                        ? "—"
                                        : `dados de há ${duration(r.data_age_seconds)}`}
                                </small>
                              )}
                            </td>
                            <td data-label="Intervalo">
                              <span className="device-mobile-only">
                                Intervalo{" "}
                              </span>
                              {duration(r.interval_seconds)}
                              <span className="device-mobile-only">
                                {" "}
                                · último contato{" "}
                                {r.device
                                  ? relative(r.device.last_contact_at)
                                  : "—"}
                              </span>
                              {r.realtime && (
                                <small className="device-note">
                                  tempo real
                                </small>
                              )}
                            </td>
                            <td data-label="Último contato">
                              {r.device
                                ? relative(r.device.last_contact_at)
                                : "—"}
                            </td>
                            <td data-label="Acesso">
                              {(r.device?.status === "active" || canWrite) && (
                                <a
                                  href={target}
                                  className={
                                    r.device ? "device-open" : "device-register"
                                  }
                                  aria-label={
                                    r.device
                                      ? `Abrir ${r.device.name}`
                                      : undefined
                                  }
                                  onClick={(e) => {
                                    e.preventDefault();
                                    navigate(target);
                                  }}
                                >
                                  {r.device ? (
                                    <span aria-hidden="true">›</span>
                                  ) : (
                                    "Cadastrar"
                                  )}
                                </a>
                              )}
                              {!r.device && r.revoked_count > 0 && (
                                <button
                                  onClick={() =>
                                    navigate(`/devices/history/${r.store.id}`)
                                  }
                                >
                                  Histórico
                                </button>
                              )}
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              </>
            )}
            <footer className="device-list-footer">
              <span>{page?.counters.all ?? 0} lojas</span>
              <span>
                Atualiza sozinho a cada 15 s · horários no fuso da loja
              </span>
            </footer>
            {(back.length > 0 || page?.next_cursor) && (
              <nav
                className="pairing-actions"
                aria-label="Paginação de dispositivos"
              >
                <button
                  disabled={!back.length || query.isFetching}
                  onClick={() => {
                    setCursor(back.at(-1) ?? "");
                    setBack((h) => h.slice(0, -1));
                  }}
                >
                  Página anterior
                </button>
                <button
                  disabled={!page?.next_cursor || query.isFetching}
                  onClick={() => {
                    setBack((h) => [...h, cursor]);
                    setCursor(page?.next_cursor ?? "");
                  }}
                >
                  Próxima página
                </button>
              </nav>
            )}
          </NetworkCard>
        </>
      )}
    </section>
  );
}
