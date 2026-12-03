import { useEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Heading, NetworkCard } from "./NetworkPresentation";
import { deviceMessage, type DeviceClient } from "./device-client";
import { StoreFailure, type HQStore, type StoreClient } from "./stores-client";
import "./devices.css";
import { DeviceSetupPanel } from "./DeviceSetupPanel";

// Initial release: registration lookup only, one store and one bounded page.
export function Devices({
  stores,
  client,
  initialStore,
  navigate,
  onExpired,
  canWrite = false,
}: {
  stores?: StoreClient;
  client?: DeviceClient;
  initialStore?: HQStore;
  navigate: (path: string) => void;
  onExpired: () => void;
  canWrite?: boolean;
}) {
  const cache = useQueryClient();
  const [selected, setSelected] = useState(initialStore?.id ?? "");
  const [storeAfter, setStoreAfter] = useState("");
  const [storeHistory, setStoreHistory] = useState<string[]>([]);
  const [after, setAfter] = useState("");
  const [history, setHistory] = useState<string[]>([]);
  const [hidden, setHidden] = useState(false);
  const storePage = useQuery({
    queryKey: ["device-store-options", storeAfter],
    enabled: !initialStore && !!stores && !hidden,
    queryFn: ({ signal }) => stores!.list(storeAfter, signal),
    retry: false,
  });
  const options = initialStore
    ? [initialStore]
    : !storePage.isFetching && !storePage.isError
      ? (storePage.data?.items ?? [])
      : [];
  const store = options.find((s) => s.id === selected);
  const devices = useQuery({
    queryKey: ["devices-registration", store?.id, after],
    enabled: !!store && !!client && !hidden && !client.setup,
    queryFn: ({ signal }) => client!.list(store!.id, after, signal),
    retry: false,
  });
  useEffect(() => {
    if (
      [storePage.error, devices.error].some(
        (e) => e instanceof StoreFailure && e.status === 401,
      )
    )
      onExpired();
  }, [storePage.error, devices.error, onExpired]);
  useEffect(() => {
    const hide = () => {
      setHidden(true);
      void cache.cancelQueries({ queryKey: ["devices-registration"] });
      cache.removeQueries({ queryKey: ["devices-registration"] });
      void cache.cancelQueries({ queryKey: ["device-store-options"] });
      cache.removeQueries({ queryKey: ["device-store-options"] });
      void cache.cancelQueries({ queryKey: ["device-enrollments"] });
      cache.removeQueries({ queryKey: ["device-enrollments"] });
    };
    const visibility = () => {
      if (document.visibilityState !== "visible") hide();
    };
    window.addEventListener("pagehide", hide);
    document.addEventListener("visibilitychange", visibility);
    return () => {
      window.removeEventListener("pagehide", hide);
      document.removeEventListener("visibilitychange", visibility);
    };
  }, [cache]);
  function choose(id: string) {
    setSelected(id);
    setAfter("");
    setHistory([]);
  }
  function changeStores(cursor: string) {
    choose("");
    setStoreAfter(cursor);
  }
  const time = (raw: string) =>
    new Date(raw).toLocaleString("pt-BR", {
      timeZone: store?.timezone ?? "UTC",
    });
  const busy = storePage.isFetching || devices.isFetching;
  const page =
    !hidden && !devices.isFetching && !devices.isError
      ? devices.data
      : undefined;
  return (
    <section className="devices-page plans-page" aria-label="Dispositivos">
      <Heading
        title="Dispositivos"
        trail="OPERAÇÃO"
        subtitle={
          client?.setup
            ? "Cadastro e pareamento por loja"
            : "Consulta de cadastro por loja"
        }
        action={
          initialStore && (
            <button onClick={() => navigate(`/stores/${initialStore.id}`)}>
              Voltar à loja
            </button>
          )
        }
      />
      <NetworkCard title="Loja">
        {hidden ? (
          <p role="status">
            Tela inativa. Atualize para consultar o cadastro novamente.
          </p>
        ) : (
          <>
            <label className="devices-store-filter">
              Loja
              <select
                aria-label="Loja dos dispositivos"
                value={selected}
                disabled={!!initialStore || storePage.isFetching || !stores}
                onChange={(e) => choose(e.target.value)}
              >
                <option value="">Selecione uma loja</option>
                {options.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.network_name} · {s.code} · {s.name}
                  </option>
                ))}
              </select>
            </label>
            {storePage.isError && (
              <p role="alert">Não foi possível consultar as lojas.</p>
            )}
            {!initialStore &&
              storePage.isSuccess &&
              !storePage.isFetching &&
              options.length === 0 && (
                <p>Nenhuma loja cadastrada nesta página.</p>
              )}
            {!initialStore &&
              (storeHistory.length > 0 || storePage.data?.next_cursor) && (
                <nav
                  className="pairing-actions"
                  aria-label="Paginação de lojas"
                >
                  <button
                    disabled={busy || !storeHistory.length}
                    onClick={() => {
                      const previous = storeHistory.at(-1) ?? "";
                      setStoreHistory((h) => h.slice(0, -1));
                      changeStores(previous);
                    }}
                  >
                    Lojas anteriores
                  </button>
                  <button
                    disabled={busy || !storePage.data?.next_cursor}
                    onClick={() => {
                      if (storePage.data?.next_cursor) {
                        setStoreHistory((h) => [...h, storeAfter]);
                        changeStores(storePage.data.next_cursor);
                      }
                    }}
                  >
                    Mais lojas
                  </button>
                </nav>
              )}
          </>
        )}
        <button
          disabled={busy || !client || (!stores && !initialStore)}
          onClick={() => {
            if (hidden) {
              setHidden(false);
            } else if (store && client?.setup) {
              void cache.invalidateQueries({
                queryKey: ["device-enrollments", store.id],
              });
            } else if (store) {
              void devices.refetch();
            } else {
              void storePage.refetch();
            }
          }}
        >
          Atualizar dispositivos
        </button>
      </NetworkCard>
      {!hidden && store && client?.setup ? (
        <DeviceSetupPanel
          key={store.id}
          store={store}
          client={client.setup}
          canWrite={canWrite}
          onExpired={onExpired}
          navigate={navigate}
        />
      ) : (
        !hidden && (
          <NetworkCard title="Dispositivos cadastrados">
            {
              <>
                <p>
                  Somente consulta nesta etapa. A situação do cadastro não
                  comprova que o dispositivo esteja online ou coletando.
                </p>
                {!client && (
                  <p role="alert">Serviço de dispositivos não configurado.</p>
                )}
                {!store && (
                  <p>Selecione uma loja para consultar os dispositivos.</p>
                )}
                {busy && <p role="status">Consultando cadastro…</p>}
                {devices.isError && (
                  <p role="alert">{deviceMessage(devices.error)}</p>
                )}
                {store && page?.items.length === 0 && (
                  <p>Nenhum dispositivo cadastrado nesta loja.</p>
                )}
                {store && page && page.items.length > 0 && (
                  <div
                    className="hq-table-wrap"
                    tabIndex={0}
                    role="region"
                    aria-label="Tabela com rolagem horizontal"
                  >
                    <table aria-label="Dispositivos cadastrados">
                      <thead>
                        <tr>
                          {[
                            "Dispositivo",
                            "Situação do cadastro",
                            "Pareado em",
                            "Versão",
                            "Último contato",
                          ].map((s) => (
                            <th scope="col" key={s}>
                              {s}
                            </th>
                          ))}
                        </tr>
                      </thead>
                      <tbody>
                        {page.items.map((d) => (
                          <tr key={d.id}>
                            <th scope="row">
                              <code className="devices-id">{d.id}</code>
                            </th>
                            <td>
                              {d.status === "active"
                                ? "Ativo no cadastro"
                                : "Revogado"}
                              {d.revoked_at && (
                                <small> · {time(d.revoked_at)}</small>
                              )}
                            </td>
                            <td>
                              <time dateTime={d.paired_at}>
                                {time(d.paired_at)}
                              </time>
                            </td>
                            <td>Não informado</td>
                            <td>Não informado</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
                <p className="hq-muted">
                  Versão e último contato ainda não são informados pelo agente.
                </p>
                {store && (history.length > 0 || page?.next_cursor) && (
                  <nav
                    className="pairing-actions"
                    aria-label="Paginação de dispositivos"
                  >
                    <button
                      disabled={busy || !page || !history.length}
                      onClick={() => {
                        setAfter(history.at(-1) ?? "");
                        setHistory((h) => h.slice(0, -1));
                      }}
                    >
                      Página anterior
                    </button>
                    <button
                      disabled={busy || !page?.next_cursor}
                      onClick={() => {
                        if (page?.next_cursor) {
                          setHistory((h) => [...h, after]);
                          setAfter(page.next_cursor);
                        }
                      }}
                    >
                      Próxima página
                    </button>
                  </nav>
                )}
              </>
            }
          </NetworkCard>
        )
      )}
    </section>
  );
}
