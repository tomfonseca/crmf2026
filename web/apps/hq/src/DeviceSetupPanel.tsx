import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { NetworkCard } from "./NetworkPresentation";
import type { HQStore } from "./stores-client";
import { StoreFailure } from "./stores-client";
import type {
  DeviceEnrollmentReceipt,
  DevicePairingMetadata,
  DeviceRegistration,
  DeviceSetupClient,
} from "./device-setup-client";

export const deviceStatus: Record<
  DeviceRegistration["status"],
  [string, string]
> = {
  pending: ["Aguardando instalação", "warn"],
  paired: ["Pareado", "ok"],
  active: ["Pareado", "ok"],
  cancelled: ["Cancelado", "neutral"],
  revoked: ["Revogado", "danger"],
};

function validERPStore(value: string) {
  return /^[1-9][0-9]*$/.test(value) && Number(value) <= 2147483647;
}
export function formatPairCode(code: string) {
  return code.length === 8 ? code.slice(0, 4) + "-" + code.slice(4) : code;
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
}: {
  store: HQStore;
  client: DeviceSetupClient;
  canWrite: boolean;
  onExpired: () => void;
  navigate?: (path: string) => void;
}) {
  const [after, setAfter] = useState(""),
    [history, setHistory] = useState<string[]>([]),
    [renewal, setRenewal] = useState<{
      device: DeviceRegistration;
      invitation: DevicePairingMetadata;
    }>(),
    [renewed, setRenewed] = useState(false),
    [name, setName] = useState(""),
    [sourceStore, setSourceStore] = useState(""),
    [busy, setBusy] = useState(false),
    [uncertain, setUncertain] = useState(false),
    [message, setMessage] = useState(""),
    [copied, setCopied] = useState(false),
    [receipt, setReceipt] = useState<DeviceEnrollmentReceipt>();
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
    if (query.error instanceof StoreFailure && query.error.status === 401)
      onExpired();
  }, [query.error, onExpired]);
  const page = !query.isFetching && !query.isError ? query.data : undefined;
  const current = page?.items.find((d) =>
    ["pending", "paired", "active"].includes(d.status),
  );
  const blocked = !canWrite || busy || uncertain || !page || !!current;
  const validSource = validERPStore(sourceStore);

  async function run<T>(
    action: (signal: AbortSignal) => Promise<T>,
    done: (value: T) => void,
    onFailure: (e: unknown) => void,
  ) {
    if (pending.current) return;
    const controller = new AbortController();
    pending.current = controller;
    setBusy(true);
    setMessage("");
    try {
      const value = await action(controller.signal);
      if (mounted.current && !controller.signal.aborted) done(value);
    } catch (e) {
      if (mounted.current && !controller.signal.aborted) {
        if (e instanceof StoreFailure && e.status === 401) onExpired();
        onFailure(e);
      }
    } finally {
      if (pending.current === controller) {
        pending.current = null;
        if (mounted.current) setBusy(false);
      }
    }
  }

  function create() {
    if (blocked || !name.trim() || !validSource) return;
    void run(
      (signal) =>
        client.create(
          store.id,
          {
            name: name.trim(),
            store_version: store.version,
            send_email: false,
            copy_network: false,
            source_store: Number(sourceStore),
          },
          signal,
        ),
      (r) => {
        setReceipt(r);
        setRenewed(false);
        setCopied(false);
        setName("");
        setSourceStore("");
        void query.refetch();
      },
      (e) => {
        if (e instanceof StoreFailure && e.status === 409) {
          setMessage(
            "Esta loja já tem um dispositivo, ou a filial já está em uso. Atualize a lista.",
          );
          return;
        }
        // The device may have been created; checking the list avoids a duplicate.
        setUncertain(true);
        setMessage(
          "Não deu para confirmar se o dispositivo foi criado. Clique em Atualizar lista antes de tentar de novo.",
        );
      },
    );
  }

  function prepareRenewal(device: DeviceRegistration) {
    if (!canWrite || uncertain || receipt || device.status !== "pending")
      return;
    void run(
      (signal) => client.pairing(store.id, device.id, signal),
      (invitation) => setRenewal({ device, invitation }),
      () => setMessage("Não deu para gerar um novo código. Tente de novo."),
    );
  }

  function renewPairing() {
    if (!canWrite || !renewal || uncertain) return;
    const original = renewal;
    void run(
      (signal) =>
        client.renewPairing(
          store.id,
          original.device.id,
          {
            previous_pairing_id: original.invitation.pairing_id,
            store_version: store.version,
          },
          signal,
        ),
      (r) => {
        setReceipt(r);
        setRenewed(true);
        setCopied(false);
        setRenewal(undefined);
        void query.refetch();
      },
      () => {
        setUncertain(true);
        setMessage(
          "Não deu para confirmar o novo código. Clique em Atualizar lista antes de tentar de novo.",
        );
      },
    );
  }

  function refresh() {
    setRenewal(undefined);
    setUncertain(false);
    setMessage("");
    void query.refetch();
  }

  const left = receipt ? (
    <NetworkCard
      title="Código de pareamento"
      subtitle="8 caracteres · válido por 72 horas · uso único"
    >
      <div className="device-code-box">
        <small>
          {renewed ? "Novo código" : "Código de pareamento"} ·{" "}
          {receipt.device.name}
        </small>
        <strong className="device-pairing-code">
          {formatPairCode(receipt.code)}
        </strong>
        <button
          className="qg-primary"
          onClick={() => {
            void navigator.clipboard
              ?.writeText(receipt.code)
              .then(() => mounted.current && setCopied(true))
              .catch(() => undefined);
          }}
        >
          {copied ? "Código copiado" : "Copiar código"}
        </button>
        {receipt.device.pairing_expires_at && (
          <span className="qg-pill warn">
            Válido até{" "}
            {dateTime(receipt.device.pairing_expires_at, store.timezone)} · uso
            único
          </span>
        )}
      </div>
      <p className="qg-banner">
        O código fica nesta tela até você clicar em Concluir. Ele não some ao
        trocar de aba.
      </p>
      <div className="pairing-actions device-actions-end">
        <button
          disabled={busy}
          onClick={() => {
            setReceipt(undefined);
            setAfter("");
            setHistory([]);
            void query.refetch();
          }}
        >
          Concluir
        </button>
      </div>
    </NetworkCard>
  ) : renewal ? (
    <NetworkCard title="Gerar novo código" subtitle={renewal.device.name}>
      <p>
        O código atual deixa de valer. Use quando o código expirou ou se perdeu
        antes da instalação.
      </p>
      <div className="pairing-actions">
        <button disabled={busy} onClick={() => setRenewal(undefined)}>
          Cancelar
        </button>
        <button
          className="qg-primary"
          disabled={busy || uncertain}
          onClick={() => renewPairing()}
        >
          {busy ? "Gerando…" : "Confirmar novo código"}
        </button>
      </div>
    </NetworkCard>
  ) : current ? (
    <NetworkCard
      title="Dispositivo da loja"
      subtitle="Uma loja tem um único dispositivo"
    >
      <p>
        Esta loja já tem o dispositivo <strong>{current.name}</strong>.
        {current.status === "pending"
          ? " Ele está aguardando a instalação do agente. Se o código se perdeu ou expirou, gere um novo na lista."
          : " Para trocar de computador, use Reinstalar agente na página da loja."}
      </p>
    </NetworkCard>
  ) : canWrite ? (
    <NetworkCard title="Novo dispositivo" subtitle="Um dispositivo por loja">
      <form
        data-dirty={name.trim() || sourceStore ? "true" : "false"}
        data-saving={busy ? "true" : "false"}
        onSubmit={(e) => {
          e.preventDefault();
          create();
        }}
      >
        <label>
          Nome do dispositivo
          <input
            maxLength={100}
            placeholder="Servidor da loja"
            value={name}
            disabled={busy || uncertain}
            onChange={(e) => setName(e.target.value)}
          />
        </label>
        <label>
          Filial no ERP
          <input
            inputMode="numeric"
            maxLength={10}
            placeholder="12"
            value={sourceStore}
            disabled={busy || uncertain}
            aria-invalid={sourceStore !== "" && !validSource}
            onChange={(e) => setSourceStore(e.target.value)}
          />
        </label>
        <p className="hq-muted">
          Número da filial desta loja no Linx Big (filial_id), não o código da
          loja no CRMF. Não pode ser alterado depois.
        </p>
        <div className="pairing-actions device-actions-end">
          <button
            className="qg-primary"
            disabled={blocked || !name.trim() || !validSource}
            type="submit"
          >
            {busy ? "Criando…" : "Criar dispositivo"}
          </button>
        </div>
      </form>
    </NetworkCard>
  ) : (
    <NetworkCard title="Novo dispositivo" subtitle="Um dispositivo por loja">
      <p>Somente administradores da plataforma podem criar dispositivos.</p>
    </NetworkCard>
  );

  return (
    <div className="device-setup-panel device-store-grid">
      <div className="device-column">
        {message && (
          <p role="alert" className="qg-banner danger">
            {message}
          </p>
        )}
        {left}
      </div>
      <div className="device-column">
        {receipt && (
          <NetworkCard
            title="Instruções de instalação"
            subtitle="Copiáveis; não contêm senhas nem chaves"
          >
            <ol className="device-steps">
              <li>
                No computador onde roda o ERP, execute{" "}
                <strong>CRMF-Agente-x64.msi</strong> como administrador. Use o
                instalador fornecido pela equipe CRMF.
              </li>
              <li>
                Na tela <strong>Conectar à loja</strong>, digite este código e a
                senha do usuário de leitura do ERP. Porta 3306 e usuário{" "}
                <code>crmf_leitura</code> já vêm preenchidos.
              </li>
              <li>
                Ao final aparece <strong>Loja conectada</strong>, e o
                dispositivo fica <strong>Pareado</strong> aqui.
              </li>
              <li>
                Se algo falhar: menu Iniciar → CRMF →{" "}
                <strong>Configurar CRMF</strong> para tentar de novo.
              </li>
            </ol>
            <p className="hq-muted">
              A senha do ERP é digitada só no instalador e fica protegida no
              computador da loja. Ela nunca é enviada ao QG.
            </p>
          </NetworkCard>
        )}
        <NetworkCard
          title="Dispositivos da loja"
          subtitle="Uma loja tem um único dispositivo"
          action={
            <button
              disabled={busy || query.isFetching || !!receipt}
              onClick={refresh}
            >
              Atualizar lista
            </button>
          }
        >
          {query.isFetching && <p role="status">Carregando dispositivos…</p>}
          {query.isError && (
            <p role="alert">Não foi possível carregar os dispositivos.</p>
          )}
          {page?.items.length === 0 && (
            <div className="device-empty">
              <strong>Nenhum dispositivo nesta loja</strong>
              <p>Crie o dispositivo para gerar o código de pareamento.</p>
            </div>
          )}
          {page && page.items.length > 0 && (
            <div className="devices-table-scroll">
              <table
                className="devices-table"
                aria-label="Dispositivos da loja"
              >
                <thead>
                  <tr>
                    {[
                      "Dispositivo",
                      "Filial no ERP",
                      "Situação",
                      "Pareado em",
                      "Ações",
                    ].map((c) => (
                      <th scope="col" key={c}>
                        {c}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {page.items.map((d) => {
                    const [label, tone] = deviceStatus[d.status];
                    const detail = `/stores/${store.id}/devices/${d.id}`;
                    return (
                      <tr key={d.id}>
                        <th scope="row">
                          {d.status !== "pending" && navigate ? (
                            <a
                              href={detail}
                              onClick={(e) => {
                                e.preventDefault();
                                navigate(detail);
                              }}
                            >
                              {d.name}
                            </a>
                          ) : (
                            d.name
                          )}
                          <code className="devices-id">
                            {d.id.slice(0, 8)}…
                          </code>
                        </th>
                        <td>{d.source_store ?? "—"}</td>
                        <td>
                          <span className={`qg-pill ${tone}`}>{label}</span>
                          {d.status === "pending" && d.pairing_expires_at && (
                            <small className="hq-muted device-note">
                              Código vale até{" "}
                              {dateTime(d.pairing_expires_at, store.timezone)}
                            </small>
                          )}
                        </td>
                        <td>{dateTime(d.paired_at, store.timezone)}</td>
                        <td>
                          {d.status === "pending" && canWrite && (
                            <button
                              disabled={
                                busy ||
                                uncertain ||
                                !!renewal ||
                                !!receipt ||
                                query.isFetching
                              }
                              onClick={() => prepareRenewal(d)}
                            >
                              Gerar novo código
                            </button>
                          )}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
          {page && (history.length > 0 || page.next_cursor) && (
            <nav
              className="pairing-actions"
              aria-label="Paginação de dispositivos"
            >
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
        </NetworkCard>
      </div>
    </div>
  );
}
