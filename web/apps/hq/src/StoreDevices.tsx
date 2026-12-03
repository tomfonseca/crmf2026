import { useCallback, useEffect, useRef, useState } from "react";
import { Heading, NetworkCard } from "./NetworkPresentation";
import {
  deviceMessage,
  type DeviceClient,
  type DevicePage,
  type StoreDevice,
} from "./device-client";
import { StoreFailure, type HQStore } from "./stores-client";
import "./pairing.css";
import "./devices.css";
export function StoreDevices({
  store,
  client,
  canWrite,
  navigate,
  onExpired,
}: {
  store: HQStore;
  client?: DeviceClient;
  canWrite: boolean;
  navigate: (p: string) => void;
  onExpired: () => void;
}) {
  const [page, setPage] = useState<DevicePage>(),
    [confirm, setConfirm] = useState<StoreDevice>(),
    [busy, setBusy] = useState(false),
    [ready, setReady] = useState(false),
    [message, setMessage] = useState(""),
    [failure, setFailure] = useState(false),
    [history, setHistory] = useState<string[]>([]);
  const active = useRef<AbortController | null>(null),
    epoch = useRef(0),
    mounted = useRef(false),
    cursor = useRef("");
  const fail = useCallback(
    (e: unknown) => {
      setFailure(true);
      setMessage(deviceMessage(e));
      if (e instanceof StoreFailure && e.status === 401) onExpired();
    },
    [onExpired],
  );
  const load = useCallback(
    async (after = "") => {
      if (!client || active.current) return;
      const c = new AbortController(),
        run = ++epoch.current;
      active.current = c;
      setBusy(true);
      setReady(false);
      setConfirm(undefined);
      setPage(undefined);
      setMessage("");
      setFailure(false);
      try {
        const p = await client.list(store.id, after, c.signal);
        if (mounted.current && epoch.current === run && !c.signal.aborted) {
          cursor.current = after;
          setPage(p);
          setReady(true);
        }
      } catch (e) {
        if (mounted.current && epoch.current === run && !c.signal.aborted)
          fail(e);
      } finally {
        if (active.current === c) {
          active.current = null;
          if (mounted.current) setBusy(false);
        }
      }
    },
    [client, store.id, fail],
  );
  useEffect(() => {
    mounted.current = true;
    void load();
    const hide = () => {
      ++epoch.current;
      active.current?.abort();
      active.current = null;
      setPage(undefined);
      setConfirm(undefined);
      setReady(false);
      setBusy(false);
      setHistory([]);
      cursor.current = "";
      setFailure(true);
      setMessage("Tela inativa. Atualize os dispositivos antes de continuar.");
    };
    const visibility = () => {
      if (document.visibilityState !== "visible") hide();
    };
    window.addEventListener("pagehide", hide);
    document.addEventListener("visibilitychange", visibility);
    return () => {
      mounted.current = false;
      ++epoch.current;
      active.current?.abort();
      active.current = null;
      window.removeEventListener("pagehide", hide);
      document.removeEventListener("visibilitychange", visibility);
    };
  }, [load]);
  async function revoke() {
    if (!client || !confirm || !canWrite || !ready || active.current) return;
    const target = confirm.id,
      c = new AbortController(),
      run = ++epoch.current;
    active.current = c;
    setBusy(true);
    setReady(false);
    setConfirm(undefined);
    setMessage("");
    setFailure(false);
    try {
      await client.revoke(store.id, target, c.signal);
      if (mounted.current && epoch.current === run && !c.signal.aborted) {
        setPage(undefined);
        setMessage("Revogação confirmada. Atualize para conferir o cadastro.");
      }
    } catch (e) {
      if (mounted.current && epoch.current === run && !c.signal.aborted)
        fail(e);
    } finally {
      if (active.current === c) {
        active.current = null;
        if (mounted.current) setBusy(false);
      }
    }
  }
  return (
    <section
      className="pairing-page devices-page"
      aria-label="Dispositivos da loja"
    >
      <Heading
        title="Dispositivos da loja"
        subtitle={store.name + " · " + store.network_name}
        action={
          <button onClick={() => navigate(`/stores/${store.id}`)}>
            Voltar à loja
          </button>
        }
      />
      <NetworkCard title="Cadastro de dispositivos">
        <p>
          O cadastro não comprova instalação, heartbeat ou coleta. Telemetria e
          pipeline ainda não estão disponíveis neste incremento.
        </p>
        <p>
          Revogar bloqueia autenticações e novas sessões deste dispositivo. Não
          revoga códigos de pareamento pendentes nem desfaz lotes já
          processados.
        </p>
        {!client && (
          <p role="alert">Serviço de dispositivos não configurado.</p>
        )}
        {busy && <p role="status">Consultando ou confirmando operação…</p>}
        {message && <p role={failure ? "alert" : "status"}>{message}</p>}
        <div className="pairing-actions">
          <button
            disabled={!client || busy}
            onClick={() => {
              setHistory([]);
              void load();
            }}
          >
            Atualizar dispositivos
          </button>
        </div>
        {ready && page?.items.length === 0 && (
          <p>Nenhum dispositivo cadastrado nesta página.</p>
        )}
        {page?.items.map((d) => (
          <article className="device-record" key={d.id}>
            <div>
              <h3>{d.id}</h3>
              <p>{d.status === "active" ? "Ativo no cadastro" : "Revogado"}</p>
              <p>
                Pareado em:{" "}
                <time dateTime={d.paired_at}>
                  {new Date(d.paired_at).toLocaleString("pt-BR", {
                    timeZone: store.timezone,
                  })}
                </time>
              </p>
              {d.revoked_at && (
                <p>
                  Revogado em:{" "}
                  <time dateTime={d.revoked_at}>
                    {new Date(d.revoked_at).toLocaleString("pt-BR", {
                      timeZone: store.timezone,
                    })}
                  </time>
                </p>
              )}
            </div>
            {canWrite && d.status === "active" && (
              <button disabled={busy || !ready} onClick={() => setConfirm(d)}>
                Revogar dispositivo
              </button>
            )}
          </article>
        ))}
        {!canWrite && (
          <p>
            Somente administradores de plataforma com MFA podem revogar
            dispositivos.
          </p>
        )}
        {confirm && (
          <div
            role="group"
            aria-label="Confirmar revogação do dispositivo"
            className="stores-notice"
          >
            <p>
              Revogar exatamente o dispositivo {confirm.id}? Um dispositivo
              substituto não será revogado por esta ação.
            </p>
            <button disabled={busy} onClick={() => setConfirm(undefined)}>
              Cancelar operação
            </button>
            <button disabled={busy || !ready} onClick={() => void revoke()}>
              Confirmar revogação
            </button>
          </div>
        )}
        <nav className="pairing-actions" aria-label="Paginação de dispositivos">
          <button
            disabled={busy || !ready || history.length === 0}
            onClick={() => {
              const previous = history.at(-1) ?? "";
              setHistory((h) => h.slice(0, -1));
              void load(previous);
            }}
          >
            Página anterior
          </button>
          <button
            disabled={busy || !ready || !page?.next_cursor}
            onClick={() => {
              if (page?.next_cursor) {
                setHistory((h) => [...h, cursor.current]);
                void load(page.next_cursor);
              }
            }}
          >
            Próxima página
          </button>
        </nav>
      </NetworkCard>
    </section>
  );
}
