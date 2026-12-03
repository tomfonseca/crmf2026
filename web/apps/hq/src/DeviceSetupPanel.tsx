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
} from "./device-setup-client";

const status = {
  pending: "Aguardando instalação",
  paired: "Pareado",
  active: "Ativo",
  cancelled: "Cancelado",
  revoked: "Revogado",
};

function validERPStore(value: string) {
  return /^[1-9][0-9]*$/.test(value) && Number(value) <= 2147483647;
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
    [renewed, setRenewed] = useState(false),
    [name, setName] = useState(""),
    [sourceStore, setSourceStore] = useState(""),
    [busy, setBusy] = useState(false),
    [uncertain, setUncertain] = useState(false),
    [message, setMessage] = useState(""),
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
  const blocked =
    !canWrite ||
    busy ||
    uncertain ||
    !page ||
    page.items.some((d) => ["pending", "paired", "active"].includes(d.status));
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
        setCreating(false);
        setName("");
        setSourceStore("");
      },
      (e) => {
        if (e instanceof StoreFailure && e.status === 409) {
          setMessage(
            "Esta loja já tem um dispositivo. Atualize a lista para vê-lo.",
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
        setRenewal(undefined);
      },
      () => {
        setUncertain(true);
        setMessage(
          "Não deu para confirmar o novo código. Clique em Atualizar lista antes de tentar de novo.",
        );
      },
    );
  }

  return (
    <div className="device-setup-panel">
      <p>
        Cada loja tem um dispositivo: o computador onde roda o ERP. Crie o
        dispositivo aqui e use o código no instalador do agente.
      </p>
      {query.isFetching && <p role="status">Carregando dispositivos…</p>}
      {query.isError && (
        <p role="alert">Não foi possível carregar os dispositivos.</p>
      )}
      {message && <p role="alert">{message}</p>}
      <div className="pairing-actions">
        <button
          disabled={busy || query.isFetching || !!receipt}
          onClick={() => {
            setCreating(false);
            setRenewal(undefined);
            setUncertain(false);
            setMessage("");
            void query.refetch();
          }}
        >
          Atualizar lista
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
        <p>Somente administradores da plataforma podem criar dispositivos.</p>
      )}
      {creating && (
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
              autoFocus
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
              placeholder="4"
              value={sourceStore}
              disabled={busy || uncertain}
              aria-invalid={sourceStore !== "" && !validSource}
              onChange={(e) => setSourceStore(e.target.value)}
            />
          </label>
          <p>
            Número da filial desta loja no Linx Big (campo filial_id), não o
            código da loja no CRMF. Não pode ser alterado depois.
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
        <section className="stores-notice" aria-label="Gerar novo código">
          <h3>Novo código para {renewal.device.name}</h3>
          <p>
            O código atual deixa de valer. Use esta opção quando o código
            expirou ou se perdeu antes da instalação.
          </p>
          <div className="pairing-actions">
            <button disabled={busy} onClick={() => setRenewal(undefined)}>
              Cancelar
            </button>
            <button
              disabled={busy || uncertain}
              onClick={() => renewPairing()}
            >
              {busy ? "Gerando…" : "Confirmar novo código"}
            </button>
          </div>
        </section>
      )}
      {receipt && (
        <section
          className="stores-notice"
          aria-label="Código de instalação"
        >
          <h3>
            {renewed ? "Novo código para" : "Dispositivo criado:"}{" "}
            {receipt.device.name}
          </h3>
          <p>Código de pareamento (mostrado só agora — anote ou copie):</p>
          <strong className="device-pairing-code">{receipt.code}</strong>
          {receipt.device.pairing_expires_at && (
            <p>
              Vale até{" "}
              {new Date(receipt.device.pairing_expires_at).toLocaleString(
                "pt-BR",
                { timeZone: store.timezone },
              )}
              .
            </p>
          )}
          <ol>
            <li>
              No computador do ERP da loja, rode o instalador
              CRMF-Agente.msi.
            </li>
            <li>
              Na tela Conectar à loja, digite este código e a senha do usuário
              de leitura do ERP.
            </li>
            <li>
              Ao final aparece Loja conectada, e o dispositivo fica Pareado
              nesta lista.
            </li>
          </ol>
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
                Criado em:{" "}
                {new Date(d.created_at).toLocaleString("pt-BR", {
                  timeZone: store.timezone,
                })}
              </p>
              {d.status === "pending" && d.pairing_expires_at && (
                <p>
                  Código vale até:{" "}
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
            {d.status === "pending" && canWrite && (
              <div className="pairing-actions">
                <button
                  disabled={busy || uncertain || !!renewal || query.isFetching}
                  onClick={() => prepareRenewal(d)}
                >
                  Gerar novo código
                </button>
              </div>
            )}
          </article>
        ))}
      {!receipt && page && (history.length > 0 || page.next_cursor) && (
        <nav className="pairing-actions" aria-label="Paginação de dispositivos">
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
