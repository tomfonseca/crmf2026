import { useEffect, useRef, useState } from "react";
import { DeviceHardware } from "./DeviceHardware";
import { useQuery } from "@tanstack/react-query";
import type { HQStore } from "./stores-client";
import { StoreFailure } from "./stores-client";
import type {
  DeviceEnrollmentReceipt,
  DevicePairingMetadata,
  DeviceRegistration,
  DeviceSetupClient,
  DeviceSetupProfile,
} from "./device-setup-client";

const status = {
  pending: "Aguardando pareamento",
  paired: "Pareado",
  active: "Ativo no cadastro",
  cancelled: "Cancelado",
  revoked: "Revogado",
};
function download(profile: DeviceSetupProfile) {
  const url = URL.createObjectURL(
    new Blob([JSON.stringify(profile, null, 2)], { type: "application/json" }),
  );
  const a = document.createElement("a");
  a.href = url;
  a.download = `CRMF-dispositivo-${profile.expected_device_id}.json`;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
export function DeviceSetupPanel({
  store,
  client,
  canWrite,
  onExpired,
}: {
  store: HQStore;
  client: DeviceSetupClient;
  canWrite: boolean;
  onExpired: () => void;
}) {
  const [after, setAfter] = useState(""),
    [history, setHistory] = useState<string[]>([]),
    [creating, setCreating] = useState(false),
    [renewal, setRenewal] = useState<{
      device: DeviceRegistration;
      invitation: DevicePairingMetadata;
    }>(),
    [renewalChecked, setRenewalChecked] = useState(false),
    [renewalName, setRenewalName] = useState(""),
    [renewed, setRenewed] = useState(false),
    [name, setName] = useState(""),
    [sourceStore, setSourceStore] = useState(""),
    [send, setSend] = useState(false),
    [copy, setCopy] = useState(false),
    [busy, setBusy] = useState(false),
    [uncertain, setUncertain] = useState(false),
    [message, setMessage] = useState(""),
    [receipt, setReceipt] = useState<DeviceEnrollmentReceipt>(),
    [profile, setProfile] = useState<DeviceSetupProfile>();
  const pending = useRef<AbortController | null>(null),
    mounted = useRef(false);
  const query = useQuery({
    queryKey: ["device-enrollments", store.id, after],
    queryFn: ({ signal }) => client.list(store.id, after, signal),
    retry: false,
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
    function hide() {
      if (pending.current) {
        pending.current.abort();
        pending.current = null;
        setUncertain(true);
        setBusy(false);
      }
      setReceipt(undefined);
      setProfile(undefined);
      setRenewal(undefined);
      setRenewalChecked(false);
    }
    function visibility() {
      if (document.visibilityState === "hidden") hide();
    }
    window.addEventListener("pagehide", hide);
    document.addEventListener("visibilitychange", visibility);
    return () => {
      window.removeEventListener("pagehide", hide);
      document.removeEventListener("visibilitychange", visibility);
    };
  }, []);
  useEffect(() => {
    if (query.error instanceof StoreFailure && query.error.status === 401)
      onExpired();
  }, [query.error, onExpired]);
  const page = !query.isFetching && !query.isError ? query.data : undefined;
  const blocked =
    !canWrite ||
    busy ||
    uncertain ||
    !page ||
    page.items.some((d) => ["pending", "paired", "active"].includes(d.status));
  const validSource =
    sourceStore === "" ||
    (/^[1-9][0-9]*$/.test(sourceStore) && Number(sourceStore) <= 2147483647);
  function failure(e: unknown) {
    if (e instanceof StoreFailure && e.status === 401) onExpired();
    setMessage(
      e instanceof StoreFailure && e.status === 409
        ? "A loja já possui um extrator ativo ou aguardando pareamento. Atualize o cadastro."
        : "Operação não confirmada. Atualize e confira o cadastro existente; não repita a criação nem o pareamento por suposição.",
    );
  }
  async function create() {
    if (blocked || pending.current || !name.trim() || !validSource) return;
    const controller = new AbortController();
    pending.current = controller;
    setBusy(true);
    setMessage("");
    try {
      const r = await client.create(
        store.id,
        {
          name: name.trim(),
          store_version: store.version,
          send_email: send,
          copy_network: send && copy,
          ...(sourceStore ? { source_store: Number(sourceStore) } : {}),
        },
        controller.signal,
      );
      if (!mounted.current || controller.signal.aborted) return;
      setReceipt(r);
      setRenewed(false);
      setCreating(false);
      setName("");
      setSourceStore("");
      setSend(false);
      setCopy(false);
      setProfile(undefined);
      setUncertain(false);
    } catch (e) {
      if (mounted.current && !controller.signal.aborted) {
        setUncertain(true);
        failure(e);
      }
    } finally {
      if (pending.current === controller) {
        pending.current = null;
        if (mounted.current) setBusy(false);
      }
    }
  }
  async function prepareRenewal(device: DeviceRegistration) {
    if (
      !canWrite ||
      busy ||
      uncertain ||
      pending.current ||
      receipt ||
      renewal ||
      device.status !== "pending"
    )
      return;
    const controller = new AbortController();
    pending.current = controller;
    setBusy(true);
    setMessage("");
    try {
      const invitation = await client.pairing(
        store.id,
        device.id,
        controller.signal,
      );
      if (mounted.current && !controller.signal.aborted) {
        setRenewal({ device, invitation });
        setRenewalChecked(false);
        setRenewalName("");
      }
    } catch (e) {
      if (mounted.current && !controller.signal.aborted) failure(e);
    } finally {
      if (pending.current === controller) {
        pending.current = null;
        if (mounted.current) setBusy(false);
      }
    }
  }
  async function renewPairing() {
    if (
      !canWrite ||
      !renewal ||
      !renewalChecked ||
      renewalName !== renewal.device.name ||
      busy ||
      uncertain ||
      pending.current
    )
      return;
    const original = renewal;
    const controller = new AbortController();
    pending.current = controller;
    setBusy(true);
    setMessage("");
    try {
      const r = await client.renewPairing(
        store.id,
        original.device.id,
        {
          previous_pairing_id: original.invitation.pairing_id,
          store_version: store.version,
        },
        controller.signal,
      );
      if (mounted.current && !controller.signal.aborted) {
        setReceipt(r);
        setRenewed(true);
        setRenewal(undefined);
        setRenewalChecked(false);
        setProfile(undefined);
      }
    } catch (e) {
      if (mounted.current && !controller.signal.aborted) {
        setUncertain(true);
        if (e instanceof StoreFailure && e.status === 401) onExpired();
        setMessage(
          "Renovação não confirmada. Preserve a instalação e atualize o cadastro; não repita a emissão nem o pareamento por suposição. Um código emitido não pode ser recuperado.",
        );
      }
    } finally {
      if (pending.current === controller) {
        pending.current = null;
        if (mounted.current) setBusy(false);
      }
    }
  }
  async function getProfile(id: string) {
    if (pending.current) return;
    const controller = new AbortController();
    pending.current = controller;
    setBusy(true);
    setMessage("");
    try {
      const p = await client.profile(store.id, id, controller.signal);
      if (mounted.current && !controller.signal.aborted) {
        setProfile(p);
        download(p);
      }
    } catch (e) {
      if (mounted.current && !controller.signal.aborted) failure(e);
    } finally {
      if (pending.current === controller) {
        pending.current = null;
        if (mounted.current) setBusy(false);
      }
    }
  }
  return (
    <div className="device-setup-panel">
      <p>
        Um extrator ativo por loja. Criar o cadastro reserva o dispositivo; o
        agente só fica pareado após confirmação da central.
      </p>
      {query.isFetching && <p role="status">Consultando dispositivos…</p>}
      {query.isError && (
        <p role="alert">
          Não foi possível consultar os dispositivos. Nenhuma ausência foi
          confirmada.
        </p>
      )}
      {message && <p role="alert">{message}</p>}
      <div className="pairing-actions">
        <button
          disabled={busy || query.isFetching || !!receipt}
          onClick={() => {
            setCreating(false);
            setRenewal(undefined);
            setRenewalChecked(false);
            setUncertain(false);
            setMessage("");
            void query.refetch();
          }}
        >
          Atualizar cadastro
        </button>
        {canWrite && (
          <button
            disabled={blocked || !!receipt}
            onClick={() => setCreating(true)}
          >
            Novo dispositivo
          </button>
        )}
      </div>
      {!canWrite && (
        <p>
          Somente administradores de plataforma com MFA podem cadastrar
          dispositivos.
        </p>
      )}
      {page && !page.email_available && (
        <p>
          Envio de instruções por e-mail não configurado nesta central. O perfil
          e o código podem ser entregues ao técnico pelo administrador
          autorizado.
        </p>
      )}
      {creating && (
        <form
          data-dirty={name.trim() || sourceStore ? "true" : "false"}
          data-saving={busy ? "true" : "false"}
          onSubmit={(e) => {
            e.preventDefault();
            void create();
          }}
        >
          <label>
            Nome do dispositivo
            <input
              autoFocus
              maxLength={100}
              value={name}
              disabled={busy || uncertain}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <label>
            Filial no ERP (ID confirmado, opcional no cadastro legado)
            <input
              inputMode="numeric"
              maxLength={10}
              value={sourceStore}
              disabled={busy || uncertain}
              aria-invalid={!validSource}
              onChange={(e) => setSourceStore(e.target.value)}
            />
          </label>
          <p>
            Não é o código comercial da loja. Informe apenas o ID confirmado na
            instalação autorizada do ERP. O vínculo será imutável nesta reserva;
            não habilita coleta. Campo vazio mantém perfil legado sem vínculo de
            origem.
          </p>
          <label>
            <input
              type="checkbox"
              checked={send}
              disabled={busy || uncertain || !page?.email_available}
              onChange={(e) => {
                setSend(e.target.checked);
                setCopy(false);
              }}
            />
            Enviar instruções ao administrador da loja
          </label>
          <label>
            <input
              type="checkbox"
              checked={copy}
              disabled={busy || uncertain || !send}
              onChange={(e) => setCopy(e.target.checked)}
            />
            Enviar cópia ao administrador da rede
          </label>
          <p>
            Será criado um código temporário de uso único para este dispositivo.
            Nenhuma senha do ERP será solicitada ou enviada por e-mail.
          </p>
          <div className="pairing-actions">
            <button
              type="button"
              disabled={busy}
              onClick={() => {
                setCreating(false);
                setName("");
                setSourceStore("");
              }}
            >
              Cancelar
            </button>
            <button
              disabled={blocked || !name.trim() || !validSource}
              type="submit"
            >
              {busy ? "Criando…" : "Criar dispositivo"}
            </button>
          </div>
        </form>
      )}
      {renewal && !receipt && (
        <section
          className="stores-notice"
          aria-label="Confirmar renovação do código"
        >
          <h3>Novo código para {renewal.device.name}</h3>
          <code className="devices-id">{renewal.device.id}</code>
          <p>
            O código anterior será invalidado. A reserva, o perfil, a filial de
            origem e a chave instalada serão preservados. O novo código será
            exibido uma única vez; não será enviado por e-mail.
          </p>
          <p>
            Não use renovação para resolver pareamento incerto ou de dispositivo
            já pareado. Preserve a chave original e consulte o estado.
          </p>
          <label>
            Para confirmar a invalidação, digite o nome do dispositivo:{" "}
            {renewal.device.name}
            <input
              autoComplete="off"
              value={renewalName}
              disabled={busy || uncertain}
              onChange={(e) => setRenewalName(e.target.value)}
            />
          </label>
          <label>
            <input
              type="checkbox"
              checked={renewalChecked}
              disabled={busy || uncertain}
              onChange={(e) => setRenewalChecked(e.target.checked)}
            />
            Conferi que o agente está initialized, sem pareamento em andamento,
            e preciso de outro código para esta mesma reserva.
          </label>
          <div className="pairing-actions">
            <button
              disabled={busy}
              onClick={() => {
                setRenewal(undefined);
                setRenewalChecked(false);
              }}
            >
              Cancelar renovação
            </button>
            <button
              disabled={
                busy ||
                uncertain ||
                !renewalChecked ||
                renewalName !== renewal.device.name
              }
              onClick={() => void renewPairing()}
            >
              {busy ? "Emitindo…" : "Invalidar anterior e emitir novo código"}
            </button>
          </div>
        </section>
      )}
      {receipt && (
        <section
          className="stores-notice"
          aria-label="Instruções de instalação"
        >
          <h3>
            {renewed
              ? "Código renovado para o mesmo dispositivo"
              : "Dispositivo criado"}
            : {receipt.device.name}
          </h3>
          <code className="devices-id">{receipt.device.id}</code>
          {renewed && (
            <p>
              O código anterior não é mais válido. Preserve a instalação, a
              chave e a configuração. Não repita init ou cadastre outro
              dispositivo. Use um agente compatível com todo o alfabeto do
              código (correção na 0.1.6); não execute pacotes antigos por
              suposição.
            </p>
          )}
          <p>
            Código de pareamento de oito caracteres — exibido somente nesta
            confirmação. Copie para o uso autorizado antes de sair ou ocultar a
            página; o código será removido da tela ao ocultá-la.
          </p>
          <strong className="device-pairing-code">{receipt.code}</strong>
          {receipt.device.pairing_expires_at && (
            <p>
              Validade:{" "}
              {new Date(receipt.device.pairing_expires_at).toLocaleString(
                "pt-BR",
                { timeZone: store.timezone },
              )}
            </p>
          )}
          <p>
            {receipt.delivery_status === "accepted"
              ? "Envio aceito pelo serviço de e-mail. Isso não confirma entrega na caixa do destinatário."
              : receipt.delivery_status === "unconfirmed"
                ? "O cadastro foi criado, mas o envio do e-mail não foi confirmado. Não repita o cadastro."
                : "Instruções não enviadas por e-mail."}
          </p>
          <ol>
            <li>Baixe o perfil deste dispositivo.</li>
            <li>
              Entregue o perfil e o código ao técnico autorizado para a
              instalação assistida.
            </li>
            <li>
              O técnico deve conferir a versão instalada e o destino antes de
              configurar e parear. Nunca envie a senha do ERP ao QG.
            </li>
          </ol>
          <button
            disabled={busy}
            onClick={() => void getProfile(receipt.device.id)}
          >
            Baixar perfil de instalação
          </button>
          {profile?.download_url ? (
            <a href={profile.download_url} download>
              Baixar instalador .exe
            </a>
          ) : profile ? (
            <p role="status">
              Instalação assistida: não há instalador disponível para download.
              Não execute pacotes LAB antigos.
            </p>
          ) : null}
          <button
            disabled={busy}
            onClick={() => {
              setReceipt(undefined);
              setProfile(undefined);
              setAfter("");
              setHistory([]);
              void query.refetch();
            }}
          >
            Concluir e ocultar código
          </button>
        </section>
      )}
      {!receipt && page?.items.length === 0 && (
        <p>Nenhum dispositivo cadastrado nesta loja.</p>
      )}
      {!receipt &&
        page?.items.map((d) => (
          <article className="device-record" key={d.id}>
            <div>
              <h3>{d.name}</h3>
              <code className="devices-id">{d.id}</code>
              <p>{status[d.status]}</p>
              <p>
                Cadastrado em:{" "}
                {new Date(d.created_at).toLocaleString("pt-BR", {
                  timeZone: store.timezone,
                })}
              </p>
              {d.status === "pending" && d.pairing_expires_at && (
                <p>
                  Validade do código:{" "}
                  {new Date(d.pairing_expires_at).toLocaleString("pt-BR", {
                    timeZone: store.timezone,
                  })}
                </p>
              )}
              <DeviceHardware device={d} timezone={store.timezone} />
              {d.paired_at && (
                <p>
                  Pareado em:{" "}
                  {new Date(d.paired_at).toLocaleString("pt-BR", {
                    timeZone: store.timezone,
                  })}
                </p>
              )}
            </div>
            {d.status === "pending" && (
              <div className="pairing-actions">
                <button disabled={busy} onClick={() => void getProfile(d.id)}>
                  Baixar perfil
                </button>
                {canWrite && (
                  <button
                    disabled={
                      busy || uncertain || !!renewal || query.isFetching
                    }
                    onClick={() => void prepareRenewal(d)}
                  >
                    Gerar novo código
                  </button>
                )}
              </div>
            )}
          </article>
        ))}
      {!receipt && page && (history.length > 0 || page.next_cursor) && (
        <nav className="pairing-actions" aria-label="Paginação de cadastros">
          <button
            disabled={busy || !history.length}
            onClick={() => {
              setAfter(history.at(-1) ?? "");
              setHistory((h) => h.slice(0, -1));
            }}
          >
            Página anterior
          </button>
          <button
            disabled={busy || !page.next_cursor}
            onClick={() => {
              if (page.next_cursor) {
                setHistory((h) => [...h, after]);
                setAfter(page.next_cursor);
              }
            }}
          >
            Próxima página
          </button>
        </nav>
      )}
    </div>
  );
}
