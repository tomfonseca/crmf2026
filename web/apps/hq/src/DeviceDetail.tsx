import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Heading, NetworkCard } from "./NetworkPresentation";
import { StoreFailure, type HQStore } from "./stores-client";
import { deviceMessage, type DeviceClient } from "./device-client";
import type { DeviceSetupClient } from "./device-setup-client";
import { dateTime, deviceStatus } from "./DeviceSetupPanel";
import { DeviceHardware } from "./DeviceHardware";
import { DeviceSyncPanel } from "./DeviceSyncPanel";
import { syncLabels, type DeviceSyncClient } from "./device-sync-client";
import { useDevicePolling } from "./useDevicePolling";
import "./devices.css";

export function DeviceDetail({
  store,
  deviceId,
  setup,
  devices,
  syncClient,
  canWrite,
  navigate,
  onExpired,
}: {
  store: HQStore;
  deviceId: string;
  setup: DeviceSetupClient;
  devices?: DeviceClient;
  syncClient?: DeviceSyncClient;
  canWrite: boolean;
  navigate: (path: string) => void;
  onExpired: () => void;
}) {
  const [confirming, setConfirming] = useState(false),
    [typed, setTyped] = useState(""),
    [busy, setBusy] = useState(false),
    [message, setMessage] = useState(""),
    [uncertain, setUncertain] = useState(false),
    [revoked, setRevoked] = useState(false);
  const pending = useRef<AbortController>(),
    mounted = useRef(false);
  const interval = useDevicePolling(!revoked);
  const history = useQuery({
    queryKey: ["device-history", store.id],
    queryFn: async ({ signal }) => {
      if (syncClient) return syncClient.history(store.id, signal);
      // Existing registrations are still readable when summary is not configured.
      const items = [];
      let cursor = "";
      do {
        const page = await setup.list(store.id, cursor, signal);
        items.push(...page.items);
        cursor = page.next_cursor ?? "";
      } while (cursor);
      return items;
    },
    refetchInterval: interval,
    retry: false,
    refetchOnWindowFocus: false,
  });
  const sync = useQuery({
    queryKey: ["device-sync", store.id, deviceId],
    enabled: !!syncClient,
    queryFn: ({ signal }) => syncClient!.sync(store.id, deviceId, signal),
    refetchInterval: interval,
    retry: false,
    refetchOnWindowFocus: false,
  });
  const device = history.data?.find((d) => d.id === deviceId);
  const isRevoked = revoked || device?.status === "revoked";
  useEffect(() => {
    if (device?.status === "revoked" || sync.data?.revoked_at) setRevoked(true);
  }, [device?.status, sync.data?.revoked_at]);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      pending.current?.abort();
    };
  }, []);
  useEffect(() => {
    if (
      [history.error, sync.error].some(
        (e) => e instanceof StoreFailure && e.status === 401,
      )
    )
      onExpired();
  }, [history.error, sync.error, onExpired]);
  const vacant = !history.data?.some(
    (d) =>
      ["pending", "paired", "active"].includes(d.status) &&
      !(revoked && d.id === deviceId),
  );
  async function revoke() {
    if (
      !canWrite ||
      !devices ||
      !device ||
      pending.current ||
      typed !== device.name ||
      uncertain ||
      isRevoked
    )
      return;
    const controller = new AbortController();
    pending.current = controller;
    setBusy(true);
    setMessage("");
    try {
      await devices.revoke(store.id, device.id, controller.signal);
      if (mounted.current) {
        setRevoked(true);
        setConfirming(false);
        setTyped("");
        setMessage("Dispositivo revogado.");
        void history.refetch();
        void sync.refetch();
      }
    } catch (e) {
      if (mounted.current && !controller.signal.aborted) {
        if (e instanceof StoreFailure && e.status === 401) onExpired();
        setUncertain(true);
        setMessage(deviceMessage(e));
      }
    } finally {
      pending.current = undefined;
      if (mounted.current) setBusy(false);
    }
  }
  if (history.isPending) return <p role="status">Carregando dispositivo…</p>;
  if (history.isError || !device)
    return (
      <section className="devices-page">
        <Heading
          title="Dispositivo"
          trail="DISPOSITIVOS"
          subtitle={store.name}
        />
        <p role="alert">
          {history.isError
            ? "Não foi possível carregar o dispositivo."
            : "Dispositivo não encontrado nesta loja."}
        </p>
        <button onClick={() => void history.refetch()}>Tentar de novo</button>
        <button onClick={() => navigate("/devices")}>
          Voltar aos dispositivos
        </button>
      </section>
    );
  const status = isRevoked ? deviceStatus.revoked : deviceStatus[device.status];
  const [syncLabel, syncTone] = sync.data
    ? syncLabels[sync.data.sync_state]
    : ["—", "neutral"];
  return (
    <section className="devices-page device-detail">
      <Heading
        title={device.name}
        trail={
          <>
            <a
              href="/devices"
              onClick={(e) => {
                e.preventDefault();
                navigate("/devices");
              }}
            >
              DISPOSITIVOS
            </a>{" "}
            › {store.name.toUpperCase()}
          </>
        }
        identifier={
          <div className="device-identifier">
            <code>{device.id.slice(0, 8)}…</code>
            <button
              aria-label="Copiar identificador"
              title="Copiar identificador"
              onClick={() => {
                void navigator.clipboard
                  ?.writeText(device.id)
                  .catch(() =>
                    setMessage("Não foi possível copiar o identificador."),
                  );
              }}
            >
              <svg
                width="14"
                height="14"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.5"
                aria-hidden="true"
              >
                <rect x="8" y="8" width="12" height="12" rx="2" />
                <path d="M16 8V4H4v12h4" />
              </svg>
            </button>
          </div>
        }
        action={
          canWrite &&
          devices &&
          !isRevoked &&
          ["active", "paired"].includes(device.status) && (
            <div className="pairing-actions">
              <button
                disabled={busy || uncertain}
                onClick={() => setConfirming(true)}
              >
                Trocar servidor
              </button>
              <button
                className="device-danger"
                disabled={busy || uncertain}
                onClick={() => setConfirming(true)}
              >
                Revogar
              </button>
            </div>
          )
        }
      />
      <div className="device-detail-meta">
        <span className={`qg-pill ${status[1]}`}>{status[0]}</span>
        <span className={`qg-pill ${syncTone}`}>{syncLabel}</span>
        <span>
          {store.name} · {store.network_name} · filial{" "}
          {device.source_store ?? "—"} no ERP · pareado em{" "}
          {dateTime(device.paired_at, store.timezone)}
        </span>
      </div>
      {isRevoked ? (
        <div className="qg-banner">
          Revogado em{" "}
          {dateTime(
            sync.data?.revoked_at ??
              ("revoked_at" in device
                ? (device.revoked_at as string)
                : undefined),
            store.timezone,
          )}
          . Dados congelados.{" "}
          {canWrite && vacant && (
            <button
              onClick={() =>
                navigate(
                  `/devices/new?replace=${device.id}&store=${store.id}&tenant_id=${store.tenant_id}`,
                )
              }
            >
              Cadastrar o novo servidor agora
            </button>
          )}
        </div>
      ) : (
        !device.last_contact_at && (
          <p className="qg-banner">
            Pareado, mas ainda sem heartbeat. Dados não informados aparecem como
            —.
          </p>
        )
      )}
      {message && (
        <p role="alert" className="qg-banner">
          {message}
        </p>
      )}
      {uncertain && (
        <button
          onClick={() => {
            void history.refetch();
            void sync.refetch();
          }}
        >
          Conferir agora
        </button>
      )}
      {confirming && (
        <NetworkCard title="Revogar dispositivo">
          <p className="qg-banner danger">
            {device.name} para de enviar dados na hora. Não dá para desfazer. A
            loja fica sem sincronização até um novo dispositivo parear. Trocar
            servidor exige esta revogação primeiro; a filial e o histórico são
            mantidos.
          </p>
          <label>
            Para confirmar, digite o nome do dispositivo: {device.name}
            <input
              value={typed}
              disabled={busy || uncertain}
              onChange={(e) => setTyped(e.target.value)}
              autoComplete="off"
            />
          </label>
          <div className="pairing-actions">
            <button
              disabled={busy}
              onClick={() => {
                setConfirming(false);
                setTyped("");
              }}
            >
              Cancelar
            </button>
            <button
              className="device-danger"
              disabled={busy || uncertain || typed !== device.name}
              onClick={() => void revoke()}
            >
              {busy ? "Revogando…" : "Revogar dispositivo"}
            </button>
          </div>
        </NetworkCard>
      )}
      <div className="device-store-grid">
        {!syncClient ? (
          <NetworkCard title="Sincronização">
            <p>Resumo de sincronização não configurado.</p>
          </NetworkCard>
        ) : sync.isPending ? (
          <p role="status">Carregando sincronização…</p>
        ) : sync.isError ? (
          <NetworkCard title="Sincronização">
            <p role="alert">Não foi possível carregar a sincronização.</p>
            <button onClick={() => void sync.refetch()}>Tentar de novo</button>
          </NetworkCard>
        ) : (
          <DeviceSyncPanel
            data={sync.data}
            timezone={store.timezone}
            client={syncClient}
            store={store.id}
            device={deviceId}
            onExpired={onExpired}
          />
        )}
        <div className="device-column device-detail-sidebar">
          <NetworkCard title="Origem no ERP">
            <dl className="networks-values">
              {device.source_store != null && (
                <div>
                  <dt>Filial</dt>
                  <dd>{device.source_store}</dd>
                </div>
              )}
              {sync.data?.erp_last_read_at && (
                <div>
                  <dt>Último acesso ao ERP</dt>
                  <dd>
                    {dateTime(sync.data.erp_last_read_at, store.timezone)}
                  </dd>
                </div>
              )}
            </dl>
          </NetworkCard>
          <NetworkCard title="Máquina">
            <DeviceHardware
              device={device}
              timezone={store.timezone}
              compact
              spoolVolume={sync.data?.spool_volume}
            />
          </NetworkCard>
          <NetworkCard
            title="Histórico da loja"
            subtitle="Do atual ao mais antigo"
          >
            {history.data
              ?.slice()
              .sort((a, b) => b.created_at.localeCompare(a.created_at))
              .map((d) => (
                <p key={d.id}>
                  <button
                    onClick={() => navigate(`/devices/${store.id}/${d.id}`)}
                  >
                    {d.name}
                  </button>
                  <small className="device-note">
                    {dateTime(d.paired_at ?? d.created_at, store.timezone)} →{" "}
                    {"revoked_at" in d
                      ? dateTime(d.revoked_at as string, store.timezone)
                      : "atual"}{" "}
                    ·{" "}
                    {revoked && d.id === device.id
                      ? "Revogado"
                      : deviceStatus[d.status][0]}
                  </small>
                </p>
              ))}
            {device.source_store != null && (
              <p>
                A filial {device.source_store} pertence a esta loja. Trocas de
                servidor mantêm a filial.
              </p>
            )}
          </NetworkCard>
        </div>
      </div>
    </section>
  );
}
