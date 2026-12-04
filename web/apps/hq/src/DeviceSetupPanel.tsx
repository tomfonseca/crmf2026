import { useEffect, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { NetworkCard } from "./NetworkPresentation";
import type { HQStore } from "./stores-client";
import { StoreFailure } from "./stores-client";
import type {
  DeviceEnrollmentReceipt,
  DeviceRegistration,
  DeviceSetupClient,
} from "./device-setup-client";
import { useDevicePolling } from "./useDevicePolling";
import type { DeviceSyncClient } from "./device-sync-client";
import { DeviceHardware } from "./DeviceHardware";
import { DeviceWizardSteps } from "./DeviceStorePicker";
import type { ReactNode } from "react";

export const deviceStatus: Record<
  DeviceRegistration["status"],
  [string, string]
> = {
  pending: ["Aguardando pareamento", "warn"],
  paired: ["Ativo", "ok"],
  active: ["Ativo", "ok"],
  revoked: ["Revogado", "danger"],
  cancelled: ["Cancelado", "neutral"],
};
export function formatPairCode(code: string) {
  return code.length === 8 ? code.slice(0, 4) + " " + code.slice(4) : code;
}
export function dateTime(value: string | undefined, timezone: string) {
  return value
    ? new Date(value).toLocaleString("pt-BR", {
        timeZone: timezone,
        dateStyle: "short",
        timeStyle: "short",
      })
    : "—";
}
export function DeviceSetupPanel({
  store,
  client,
  canWrite,
  onExpired,
  navigate,
  sourceStore,
  replaceName,
  syncClient,
  storeSelection,
}: {
  storeSelection?: ReactNode;
  store: HQStore;
  client: DeviceSetupClient;
  canWrite: boolean;
  onExpired: () => void;
  navigate?: (path: string) => void;
  sourceStore?: number;
  replaceName?: string;
  syncClient?: DeviceSyncClient;
}) {
  const cache = useQueryClient();
  const [name, setName] = useState(() => `Servidor da loja ${store.name}`),
    [source, setSource] = useState(sourceStore?.toString() ?? ""),
    [busy, setBusy] = useState(false),
    [uncertain, setUncertain] = useState(false),
    [message, setMessage] = useState(""),
    [conflict, setConflict] = useState(false),
    [receipt, setReceipt] = useState<DeviceEnrollmentReceipt>(),
    [copied, setCopied] = useState(false),
    [confirm, setConfirm] = useState(false),
    [confirmCancel, setConfirmCancel] = useState(false),
    [cancelled, setCancelled] = useState(false),
    [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (cancelled && !busy) navigate?.("/devices");
  }, [cancelled, busy, navigate]);
  const pending = useRef<AbortController>(),
    mounted = useRef(false);
  const interval = useDevicePolling();
  const query = useQuery({
    queryKey: ["device-enrollments", store.id, ""],
    queryFn: async ({ signal }) => {
      const items: DeviceRegistration[] = [];
      let cursor = "";
      do {
        const page = await client.list(store.id, cursor, signal);
        items.push(...page.items);
        if (page.next_cursor === cursor && cursor) throw new StoreFailure(502);
        cursor = page.next_cursor ?? "";
      } while (cursor);
      return { items, email_available: false };
    },
    retry: false,
    refetchInterval: interval,
    refetchOnWindowFocus: false,
    gcTime: 0,
  });
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      pending.current?.abort();
    };
  }, []);
  useEffect(() => {
    if (query.error instanceof StoreFailure && query.error.status === 401)
      onExpired();
  }, [query.error, onExpired]);
  useEffect(() => {
    if (!interval) return;
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [interval]);
  const current = query.data?.items.find((d) =>
    ["active", "paired", "pending"].includes(d.status),
  );
  const tracked = receipt
    ? (query.data?.items.find((d) => d.id === receipt.device.id) ??
      receipt.device)
    : current;
  const paired = !!tracked && ["paired", "active"].includes(tracked.status);
  const firstSync = useQuery({
    queryKey: ["enrollment-first-sync", store.id, tracked?.id],
    enabled: paired && !!syncClient,
    queryFn: ({ signal }) => syncClient!.sync(store.id, tracked!.id, signal),
    refetchInterval: interval,
    retry: false,
  });
  const expiry =
    receipt?.device.pairing_expires_at ?? current?.pairing_expires_at;
  const expired = !!expiry && Date.parse(expiry) <= now;
  const lockedSource =
    sourceStore ??
    query.data?.items.find((d) => d.source_store !== undefined)?.source_store;
  const sourceValue = lockedSource?.toString() ?? source;
  const valid =
    /^[1-9][0-9]*$/.test(sourceValue) && Number(sourceValue) <= 2147483647;
  async function run(
    action: (signal: AbortSignal) => Promise<DeviceEnrollmentReceipt>,
  ) {
    if (!canWrite || pending.current || uncertain) return;
    const controller = new AbortController();
    pending.current = controller;
    setBusy(true);
    setMessage("");
    try {
      const r = await action(controller.signal);
      if (mounted.current) {
        setReceipt(r);
        setCopied(false);
        setConfirm(false);
        void query.refetch();
      }
    } catch (e) {
      if (mounted.current && !controller.signal.aborted) {
        if (e instanceof StoreFailure && e.status === 401) onExpired();
        if (e instanceof StoreFailure && e.status === 409) {
          setConflict(true);
          setMessage(
            e.conflict
              ? `A filial ${sourceValue} já pertence à loja ${e.conflict.store_name} (${e.conflict.store_code}).`
              : "Conflito de filial ou cadastro: a filial já pertence a uma loja, ou esta loja já tem dispositivo. Confira o cadastro antes de continuar.",
          );
        } else {
          setUncertain(true);
          setMessage(
            "Não deu para confirmar se o dispositivo foi criado ou o código foi renovado.",
          );
        }
      }
    } finally {
      pending.current = undefined;
      if (mounted.current) setBusy(false);
    }
  }
  async function cancel() {
    if (
      !tracked ||
      tracked.status !== "pending" ||
      pending.current ||
      busy ||
      uncertain ||
      !canWrite ||
      !confirmCancel
    )
      return;
    const controller = new AbortController();
    pending.current = controller;
    setBusy(true);
    setMessage("");
    try {
      await client.cancel(store.id, tracked.id, controller.signal);
      if (!mounted.current) return;
      setReceipt(undefined);
      setConfirmCancel(false);
      setCancelled(true);
      await query.refetch();
      await cache.invalidateQueries({ queryKey: ["device-overview"] });
      await cache.invalidateQueries({ queryKey: ["device-store-search"] });
      setMessage("Cadastro cancelado. Loja sem dispositivo.");
    } catch (e) {
      if (!mounted.current || controller.signal.aborted) return;
      if (e instanceof StoreFailure && e.status === 401) onExpired();
      if (e instanceof StoreFailure && e.status === 409) {
        setReceipt(undefined);
        setConfirmCancel(false);
        await query.refetch();
        await cache.invalidateQueries({ queryKey: ["device-overview"] });
        await cache.invalidateQueries({ queryKey: ["device-store-search"] });
        if (mounted.current)
          setMessage("O dispositivo já pareou. Cadastro recarregado.");
      } else {
        setUncertain(true);
        setMessage(
          "Não deu para confirmar o cancelamento. Confira o cadastro antes de continuar.",
        );
      }
    } finally {
      pending.current = undefined;
      if (mounted.current) setBusy(false);
    }
  }
  function renew() {
    if (!tracked || !confirm || busy) return;
    void run(async (signal) => {
      const p = await client.pairing(store.id, tracked.id, signal);
      return client.renewPairing(
        store.id,
        tracked.id,
        { previous_pairing_id: p.pairing_id, store_version: store.version },
        signal,
      );
    });
  }
  return (
    <div className="device-setup-panel device-column">
      <DeviceWizardSteps
        step={paired ? 2 : tracked?.status === "pending" ? 1 : 0}
      />
      {message && !(conflict && !tracked && !uncertain) && (
        <p
          id="device-registration-error"
          role="alert"
          className={uncertain ? "qg-banner danger" : "device-note"}
        >
          {message}
        </p>
      )}
      {uncertain && (
        <button
          disabled={query.isFetching}
          onClick={() => {
            void query.refetch();
          }}
        >
          Conferir agora
        </button>
      )}
      {query.isPending ? (
        <p role="status">Carregando cadastro…</p>
      ) : query.isError ? (
        <p role="alert">
          Não foi possível conferir o cadastro.{" "}
          <button onClick={() => void query.refetch()}>Conferir agora</button>
        </p>
      ) : !canWrite ? (
        <p>Perfil só consulta. Nenhuma ação de cadastro está disponível.</p>
      ) : cancelled ? (
        <NetworkCard title="Cadastro cancelado">
          <p>Loja sem dispositivo.</p>
        </NetworkCard>
      ) : paired ? (
        <NetworkCard title="Pareado">
          <p>
            {tracked?.name} ·{" "}
            {tracked?.agent_version ?? "Máquina ainda não informada"}
          </p>
          <p>
            Aguardando a primeira sincronização confirmada. O pareamento não
            confirma o envio de vendas.
          </p>
          <DeviceHardware device={tracked!} timezone={store.timezone} />
          {firstSync.data?.history && (
            <p>
              Histórico: {firstSync.data.history.months_done} de{" "}
              {firstSync.data.history.months_target} meses ·{" "}
              {firstSync.data.history.percent}%
            </p>
          )}
          {firstSync.data?.batches.find((b) => b.status === "applied") && (
            <p>Primeiro lote aplicado confirmado pela central.</p>
          )}
          {firstSync.isError && (
            <p role="alert">
              Não foi possível conferir a primeira sincronização.
            </p>
          )}
          <button
            onClick={() => navigate?.(`/devices/${store.id}/${tracked!.id}`)}
          >
            Ver dispositivo
          </button>
        </NetworkCard>
      ) : tracked?.status === "pending" ? (
        <NetworkCard
          title={expired ? "Código expirado" : "Passo 2 · Código de pareamento"}
        >
          {receipt && !expired ? (
            <>
              <div className="device-code-box">
                <small>Código de pareamento · {tracked.name}</small>
                <strong className="device-pairing-code">
                  {formatPairCode(receipt.code)}
                </strong>
                <button
                  className="qg-primary"
                  onClick={() => {
                    void navigator.clipboard
                      ?.writeText(receipt.code)
                      .then(() => mounted.current && setCopied(true))
                      .catch(() =>
                        setMessage(
                          "Não foi possível copiar. Selecione o código.",
                        ),
                      );
                  }}
                >
                  {copied ? "Código copiado" : "Copiar código"}
                </button>
              </div>
              <p>
                Válido até {dateTime(expiry, store.timezone)} · uso único.
                Depois que você sair desta tela, o código não aparece mais, mas
                dá para gerar outro.
              </p>
            </>
          ) : (
            <p>
              {expired
                ? "Este código não pode mais ser usado."
                : "O código não pode ser recuperado. Gere outro para continuar."}
            </p>
          )}
          {!expired && (
            <p role="status" className="device-pairing-wait">
              Aguardando o agente parear… Esta tela avança sozinha.
            </p>
          )}
          {confirmCancel && (
            <div role="group" aria-label="Confirmar cancelamento">
              <p>Cancelar este cadastro e invalidar o código de pareamento?</p>
              <button disabled={busy} onClick={() => setConfirmCancel(false)}>
                Manter cadastro
              </button>
              <button
                disabled={busy || uncertain}
                onClick={() => void cancel()}
              >
                Confirmar cancelamento
              </button>
            </div>
          )}
          {confirm && (
            <div role="group" aria-label="Confirmar novo código">
              <p>O código atual deixa de valer.</p>
              <button disabled={busy} onClick={() => setConfirm(false)}>
                Cancelar
              </button>
              <button disabled={busy || uncertain} onClick={renew}>
                {busy ? "Gerando…" : "Confirmar novo código"}
              </button>
            </div>
          )}
        </NetworkCard>
      ) : (
        <NetworkCard title="Passo 1 · Loja e filial">
          {replaceName && (
            <p className="qg-banner">
              Troca de servidor: {replaceName} está revogado. O novo continua na
              filial {lockedSource ?? "—"}, com o mesmo histórico.
            </p>
          )}
          {storeSelection ?? (
            <p>
              Rede: {store.network_name} · Loja: {store.name}
            </p>
          )}
          <form
            id="device-enrollment-form"
            data-draft-label="neste dispositivo"
            data-dirty={
              name !== `Servidor da loja ${store.name}` || source
                ? "true"
                : "false"
            }
            data-saving={busy ? "true" : "false"}
            onSubmit={(e) => {
              e.preventDefault();
              if (!current && valid && name.trim() && !busy && !uncertain)
                void run((signal) =>
                  client.create(
                    store.id,
                    {
                      name: name.trim(),
                      source_store: Number(sourceValue),
                      store_version: store.version,
                      send_email: false,
                      copy_network: false,
                    },
                    signal,
                  ),
                );
            }}
          >
            <label>
              Nome do dispositivo
              <input
                value={name}
                maxLength={100}
                disabled={busy || uncertain}
                onChange={(e) => setName(e.target.value)}
              />
            </label>
            <small>Como o servidor aparece na lista.</small>
            <label>
              Filial no ERP
              <input
                inputMode="numeric"
                value={sourceValue}
                disabled={lockedSource !== undefined || busy || uncertain}
                aria-invalid={conflict || (!!sourceValue && !valid)}
                aria-describedby={
                  conflict ? "device-registration-error" : undefined
                }
                onChange={(e) => {
                  setConflict(false);
                  setMessage("");
                  setSource(e.target.value);
                }}
              />
            </label>
            {conflict && !uncertain && (
              <p
                id="device-registration-error"
                role="alert"
                className="device-field-error"
              >
                {message}
              </p>
            )}
            <p className="hq-muted">
              Número da filial desta loja no Linx Big (filial_id), não o código
              da loja no CRMF. Não pode ser alterado depois.
              {lockedSource !== undefined && " Esta filial já é desta loja."}
            </p>
          </form>
        </NetworkCard>
      )}
      {query.isSuccess &&
        canWrite &&
        tracked?.status === "pending" &&
        !expired && (
          <NetworkCard title="Instruções de instalação">
            <ol className="device-steps">
              <li>
                Execute o instalador CRMF-Agente-x64.msi fornecido pela equipe
                como administrador.
              </li>
              <li>
                Cole o código de pareamento, preservando maiúsculas e
                minúsculas.
              </li>
              <li>
                Informe o acesso somente leitura ao ERP. O instalador testa a
                conexão e confere a filial.
              </li>
            </ol>
            <small>
              A senha do ERP é digitada só no instalador e nunca é enviada ao
              QG.
            </small>
          </NetworkCard>
        )}
      {query.isSuccess && canWrite && tracked?.status === "pending" && (
        <div className="device-enrollment-footer">
          <button
            disabled={busy}
            onClick={() => {
              setReceipt(undefined);
              navigate?.("/devices");
            }}
          >
            Voltar à lista
          </button>
          <button disabled={busy || uncertain} onClick={() => setConfirm(true)}>
            Gerar novo código
          </button>
          <button
            className="device-danger"
            disabled={busy || uncertain}
            onClick={() => setConfirmCancel(true)}
          >
            Cancelar cadastro
          </button>
        </div>
      )}
      {!tracked && !cancelled && query.isSuccess && canWrite && (
        <div className="device-enrollment-footer">
          <button
            type="button"
            disabled={busy}
            onClick={() => {
              setReceipt(undefined);
              navigate?.("/devices");
            }}
          >
            Voltar à lista
          </button>
          <button
            className="qg-primary"
            type="submit"
            form="device-enrollment-form"
            disabled={
              !valid || !name.trim() || busy || uncertain || query.isFetching
            }
          >
            {busy ? "Enviando…" : "Continuar"}
          </button>
        </div>
      )}
      {((!!tracked && (tracked.status !== "pending" || !canWrite)) ||
        cancelled) && (
        <button
          className="device-back-list"
          disabled={busy}
          onClick={() => {
            setReceipt(undefined);
            navigate?.("/devices");
          }}
        >
          Voltar à lista
        </button>
      )}
    </div>
  );
}
