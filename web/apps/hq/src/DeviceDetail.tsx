import { useEffect, useRef, useState, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { Heading, NetworkCard } from "./NetworkPresentation";
import { StoreFailure, type HQStore } from "./stores-client";
import type { DeviceClient } from "./device-client";
import type {
  DeviceRegistration,
  DeviceSetupClient,
} from "./device-setup-client";
import { dateTime, deviceStatus } from "./DeviceSetupPanel";
import "./devices.css";

const OFFLINE_AFTER_MS = 10 * 60 * 1000;

export function ago(value: string, now = Date.now()) {
  const minutes = Math.max(0, Math.floor((now - Date.parse(value)) / 60000));
  if (minutes < 1) return "agora";
  if (minutes < 60) return `há ${minutes} min`;
  const hours = Math.floor(minutes / 60);
  if (hours < 48) return `há ${hours} h`;
  return `há ${Math.floor(hours / 24)} dias`;
}

export function deviceHealth(
  d: DeviceRegistration,
  now = Date.now(),
): { tone: string; text: string } {
  if (d.status === "pending")
    return {
      tone: "warn",
      text: "Aguardando instalação. O agente ainda não foi pareado.",
    };
  if (d.status === "revoked" || d.status === "cancelled")
    return {
      tone: "danger",
      text: "Revogado. Este dispositivo não é mais aceito pela central.",
    };
  if (!d.last_contact_at)
    return { tone: "warn", text: "Pareado, mas ainda sem heartbeat." };
  if (now - Date.parse(d.last_contact_at) <= OFFLINE_AFTER_MS)
    return {
      tone: "ok",
      text: `Saudável. Último heartbeat ${ago(d.last_contact_at, now)}.`,
    };
  return {
    tone: "danger",
    text: `Offline. Último heartbeat ${ago(d.last_contact_at, now)}.`,
  };
}

function gb(bytes: number) {
  return (bytes / 1e9).toLocaleString("pt-BR", { maximumFractionDigits: 0 });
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

export function DeviceDetail({
  store,
  deviceId,
  setup,
  devices,
  canWrite,
  navigate,
  onExpired,
}: {
  store: HQStore;
  deviceId: string;
  setup: DeviceSetupClient;
  devices?: DeviceClient;
  canWrite: boolean;
  navigate: (path: string) => void;
  onExpired: () => void;
}) {
  const [confirming, setConfirming] = useState(false),
    [typed, setTyped] = useState(""),
    [busy, setBusy] = useState(false),
    [message, setMessage] = useState("");
  const mounted = useRef(false);
  const query = useQuery({
    queryKey: ["device-enrollments", store.id, ""],
    queryFn: ({ signal }) => setup.list(store.id, "", signal),
    retry: false,
    refetchOnWindowFocus: false,
    gcTime: 0,
  });
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  useEffect(() => {
    if (query.error instanceof StoreFailure && query.error.status === 401)
      onExpired();
  }, [query.error, onExpired]);
  const device = query.data?.items.find((d) => d.id === deviceId);
  const storePath = `/stores/${store.id}`;
  const link = (path: string, text: string) => (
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

  async function revoke() {
    if (!devices || !device || typed !== device.name || busy) return;
    setBusy(true);
    setMessage("");
    try {
      await devices.revoke(store.id, device.id, new AbortController().signal);
      if (!mounted.current) return;
      setConfirming(false);
      setTyped("");
      setMessage("Dispositivo revogado.");
      void query.refetch();
    } catch (e) {
      if (!mounted.current) return;
      if (e instanceof StoreFailure && e.status === 401) onExpired();
      setMessage(
        "Não deu para confirmar a revogação. Atualize a página antes de tentar de novo.",
      );
    } finally {
      if (mounted.current) setBusy(false);
    }
  }

  if (query.isPending)
    return (
      <section className="devices-page">
        <p role="status">Carregando dispositivo…</p>
      </section>
    );
  if (query.isError || !device)
    return (
      <section className="devices-page">
        <Heading
          title="Dispositivo"
          trail="CLIENTES › DISPOSITIVOS"
          subtitle={`${store.name} · ${store.network_name}`}
        />
        <p role="alert" className="qg-banner danger">
          {query.isError
            ? "Não foi possível carregar o dispositivo."
            : "Dispositivo não encontrado nesta loja."}
        </p>
        <p>
          {link(`${storePath}/devices`, "Voltar para os dispositivos da loja")}
        </p>
      </section>
    );

  const health = deviceHealth(device);
  const inv = device.inventory;
  const revocable =
    canWrite && !!devices && ["paired", "active"].includes(device.status);
  const sales = store.received_sales;

  return (
    <section className="devices-page device-detail">
      <Heading
        title={device.name}
        trail="CLIENTES › DISPOSITIVOS"
        subtitle={`${store.name} · ${store.network_name}`}
        badge={<code className="devices-id">{device.id}</code>}
        action={
          revocable ? (
            <button
              className="device-danger"
              disabled={busy}
              onClick={() => setConfirming(true)}
            >
              Revogar
            </button>
          ) : undefined
        }
      />
      <p className={`qg-banner ${health.tone}`} role="status">
        {health.text}
      </p>
      {message && (
        <p role="alert" className="qg-banner">
          {message}
        </p>
      )}
      {confirming && (
        <NetworkCard title="Revogar dispositivo">
          <p className="qg-banner danger">
            {device.name} deixa de ser aceito pela central imediatamente. A loja{" "}
            {store.name} para de enviar dados até que um novo dispositivo seja
            pareado. O histórico da loja é mantido.
          </p>
          <label>
            Para confirmar, digite o nome do dispositivo: {device.name}
            <input
              autoComplete="off"
              value={typed}
              disabled={busy}
              onChange={(e) => setTyped(e.target.value)}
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
              disabled={busy || typed !== device.name}
              onClick={() => void revoke()}
            >
              {busy ? "Revogando…" : "Revogar dispositivo"}
            </button>
          </div>
        </NetworkCard>
      )}
      <div className="device-store-grid">
        <NetworkCard title={device.name}>
          <Values
            items={[
              [
                "Loja",
                <>
                  {link(storePath, store.name)} · {store.network_name}
                </>,
              ],
              ["Identificador", <code key="id">{device.id.slice(0, 8)}…</code>],
              ["Filial no ERP", device.source_store ?? "—"],
              [
                "Situação",
                <span
                  key="s"
                  className={`qg-pill ${deviceStatus[device.status][1]}`}
                >
                  {deviceStatus[device.status][0]}
                </span>,
              ],
              [
                "Último heartbeat",
                device.last_contact_at ? ago(device.last_contact_at) : "—",
              ],
              [
                "Sistema",
                inv?.os
                  ? `${inv.os.name} ${inv.os.version} · ${inv.os.architecture === "amd64" ? "x64" : "x86"}`
                  : "Não informado",
              ],
              [
                "Agente",
                device.agent_version
                  ? `agente ${device.agent_version}`
                  : "Não informado",
              ],
              ["Pareado em", dateTime(device.paired_at, store.timezone)],
            ]}
          />
        </NetworkCard>
        <NetworkCard
          title="Recursos locais"
          subtitle="Informado pelo agente no heartbeat"
        >
          {inv ? (
            <Values
              items={[
                [
                  "Disco",
                  inv.volumes?.length
                    ? inv.volumes
                        .map(
                          (v) =>
                            `${v.unit} ${gb(v.free_bytes)} GB livres de ${gb(v.total_bytes)} GB`,
                        )
                        .join(" · ")
                    : "Não informado",
                ],
                [
                  "Memória",
                  inv.memory_bytes
                    ? `${gb(inv.memory_bytes)} GB`
                    : "Não informado",
                ],
                [
                  "Processador",
                  inv.processor
                    ? `${inv.processor.model ?? "Modelo não informado"} · ${inv.processor.logical_processors} núcleos lógicos`
                    : "Não informado",
                ],
              ]}
            />
          ) : (
            <p className="hq-muted">O agente ainda não informou os recursos.</p>
          )}
        </NetworkCard>
      </div>
      <NetworkCard title="Último lote de vendas">
        {sales?.state === "processed_unvalidated" ? (
          <div className="devices-table-scroll">
            <table className="devices-table" aria-label="Último lote de vendas">
              <thead>
                <tr>
                  <th scope="col">Lote</th>
                  <th scope="col">Dia</th>
                  <th scope="col">Situação</th>
                </tr>
              </thead>
              <tbody>
                <tr>
                  <th scope="row">
                    <code>{sales.batch_id.slice(0, 8)}…</code>
                  </th>
                  <td>{sales.date.split("-").reverse().join("/")}</td>
                  <td>
                    <span className="qg-pill ok">Processado</span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        ) : (
          <p className="hq-muted">Nenhum lote de vendas recebido ainda.</p>
        )}
      </NetworkCard>
    </section>
  );
}
