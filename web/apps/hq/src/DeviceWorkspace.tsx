import { useEffect, useState } from "react";
import {
  useInfiniteQuery,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { Devices, deviceNetworkKey } from "./Devices";
import { DeviceDetail } from "./DeviceDetail";
import { DeviceSetupPanel } from "./DeviceSetupPanel";
import { DeviceStorePicker, DeviceWizardSteps } from "./DeviceStorePicker";
import { Heading, NetworkCard } from "./NetworkPresentation";
import {
  NetworkFailure,
  type NetworkClient,
  type Network,
} from "./networks-client";
import { StoreFailure, type StoreClient } from "./stores-client";
import type { DeviceClient } from "./device-client";
import type { DeviceSyncClient } from "./device-sync-client";

export function deviceRedirect(route: string) {
  const old =
    /^\/stores\/([^/?]+)\/(devices|pairing)(?:\/([^/?]+))?(?:\?.*)?$/.exec(
      route,
    );
  return old
    ? old[3]
      ? `/devices/${old[1]}/${old[3]}`
      : "/devices"
    : undefined;
}
export function DeviceWorkspace({
  route,
  networks,
  stores,
  devices,
  syncClient,
  canWrite,
  navigate,
  onExpired,
}: {
  route: string;
  networks?: NetworkClient;
  stores?: StoreClient;
  devices?: DeviceClient;
  syncClient?: DeviceSyncClient;
  canWrite: boolean;
  navigate: (path: string) => void;
  onExpired: () => void;
}) {
  const redirect = deviceRedirect(route);
  useEffect(() => {
    if (redirect) navigate(redirect);
  }, [redirect, navigate]);
  const path = route.split("?")[0];
  return redirect ? (
    <p role="status">Redirecionando para Dispositivos…</p>
  ) : path === "/devices" ? (
    <Devices
      networks={networks}
      client={syncClient}
      canWrite={canWrite}
      navigate={navigate}
      onExpired={onExpired}
    />
  ) : (
    <DeviceRoute
      key={route}
      route={route}
      stores={stores}
      devices={devices}
      syncClient={syncClient}
      canWrite={canWrite}
      navigate={navigate}
      onExpired={onExpired}
    />
  );
}
function DeviceRoute({
  route,
  stores,
  devices,
  syncClient,
  canWrite,
  navigate,
  onExpired,
}: Omit<Parameters<typeof DeviceWorkspace>[0], "networks">) {
  const cache = useQueryClient();
  const url = new URL(route, window.location.origin);
  const parts = url.pathname.split("/");
  const creating = parts[2] === "new";
  const historyOnly = parts[2] === "history";
  const [selected, setSelected] = useState(url.searchParams.get("store") ?? "");
  const [q, setQ] = useState("");
  const tenant =
    url.searchParams.get("tenant_id") ??
    (() => {
      try {
        return localStorage.getItem(deviceNetworkKey) ?? "";
      } catch {
        return "";
      }
    })();
  const choices = useInfiniteQuery({
    queryKey: ["device-store-search", tenant, q],
    enabled: creating && !!syncClient && !!tenant,
    initialPageParam: "",
    queryFn: ({ pageParam, signal }) =>
      syncClient!.overview(
        { tenant_id: tenant, q, status: "all", cursor: pageParam },
        signal,
      ),
    getNextPageParam: (p) => p.next_cursor,
    retry: false,
  });
  const storeId = creating ? selected : parts[historyOnly ? 3 : 2];
  const store = useQuery({
    queryKey: ["hq-store", storeId],
    enabled: !!storeId && !!stores,
    queryFn: ({ signal }) => stores!.get(storeId, signal),
    retry: false,
  });
  const rows =
    choices.data?.pages
      .flatMap((p) => p.items)
      .map((r) => ({
        ...r,
        device: r.device.status === "none" ? undefined : r.device,
      })) ?? [];
  const replacement = url.searchParams.get("replace");
  const history = useQuery({
    queryKey: ["device-route-history", storeId],
    enabled: !!storeId && !!syncClient && (!!replacement || historyOnly),
    queryFn: ({ signal }) => syncClient!.history(storeId, signal),
    retry: false,
  });
  const previous = history.data?.find((d) => d.id === replacement);
  const occupied = history.data?.some((d) =>
    ["active", "paired", "pending"].includes(d.status),
  );
  useEffect(() => {
    if (
      [store.error, choices.error, history.error].some(
        (e) =>
          (e instanceof StoreFailure || e instanceof NetworkFailure) &&
          e.status === 401,
      )
    )
      onExpired();
  }, [store.error, choices.error, history.error, onExpired]);
  if (!creating)
    return store.isPending ? (
      <p role="status">Carregando loja…</p>
    ) : store.isError || !store.data ? (
      <p role="alert">Não foi possível carregar a loja.</p>
    ) : historyOnly ? (
      <NetworkCard title="Histórico da loja">
        {history.data?.map((d) => (
          <p key={d.id}>
            <button onClick={() => navigate(`/devices/${storeId}/${d.id}`)}>
              {d.name}
            </button>
          </p>
        ))}
      </NetworkCard>
    ) : devices?.setup ? (
      <DeviceDetail
        store={store.data}
        deviceId={parts[3]}
        setup={devices.setup}
        devices={devices}
        syncClient={syncClient}
        canWrite={canWrite}
        navigate={navigate}
        onExpired={onExpired}
      />
    ) : (
      <p role="alert">Serviço de dispositivos não configurado.</p>
    );
  const networkName = cache
    .getQueryData<{ pages: { items: Network[] }[] }>(["device-networks"])
    ?.pages.flatMap((p) => p.items)
    .find((n) => n.id === tenant);
  const storeSelection = (
    <div className="device-enrollment-fields">
      <label>
        Rede
        <input
          value={
            store.data?.network_name ??
            networkName?.profile?.data.display_name ??
            networkName?.legal_name ??
            "Rede selecionada"
          }
          disabled
        />
      </label>
      <small>Vem da lista de dispositivos ou do detalhe.</small>
      <DeviceStorePicker
        rows={choices.data?.pages.flatMap((p) => p.items) ?? []}
        value={selected}
        selected={
          store.data
            ? `${store.data.name} · código ${store.data.code}`
            : undefined
        }
        query={q}
        onQuery={setQ}
        onSelect={setSelected}
        loading={choices.isPending}
        failed={choices.isError}
        locked={!!replacement}
        more={
          choices.hasNextPage && (
            <button
              type="button"
              onClick={() => void choices.fetchNextPage()}
              disabled={choices.isFetchingNextPage}
            >
              Mais lojas
            </button>
          )
        }
      />
    </div>
  );
  return (
    <section className="devices-page device-enrollment-page">
      <Heading
        title={replacement ? "Trocar servidor" : "Novo dispositivo"}
        trail={
          replacement
            ? "DISPOSITIVOS › TROCAR SERVIDOR"
            : "DISPOSITIVOS › NOVO DISPOSITIVO"
        }
        subtitle="Cadastre o servidor da loja e pareie o agente"
      />
      {!canWrite ? (
        <p>Perfil só consulta. Nenhuma ação de cadastro está disponível.</p>
      ) : (
        <>
          {!tenant && (
            <p role="alert">Escolha uma rede na lista de dispositivos.</p>
          )}
          {!store.data && (
            <>
              <DeviceWizardSteps />
              <NetworkCard title="Passo 1 · Loja e filial">
                {storeSelection}
              </NetworkCard>
            </>
          )}
          {store.isError && (
            <p role="alert">Não foi possível consultar a loja selecionada.</p>
          )}
          {replacement &&
            (history.isPending ? (
              <p role="status">Conferindo troca…</p>
            ) : !previous || previous.status !== "revoked" || occupied ? (
              <p role="alert">
                Revogue o dispositivo anterior e confira a loja antes de trocar
                o servidor.
              </p>
            ) : null)}
          {store.data && store.data.tenant_id !== tenant && (
            <p role="alert">Esta loja não pertence à rede selecionada.</p>
          )}
          {store.data &&
            store.data.tenant_id === tenant &&
            devices?.setup &&
            (!replacement || (previous?.status === "revoked" && !occupied)) && (
              <DeviceSetupPanel
                key={store.data.id}
                storeSelection={storeSelection}
                store={store.data}
                client={devices.setup}
                syncClient={syncClient}
                canWrite={canWrite}
                onExpired={onExpired}
                navigate={navigate}
                sourceStore={
                  previous?.source_store ??
                  rows.find((r) => r.store.id === selected)?.source_store
                }
                replaceName={previous?.name}
              />
            )}
        </>
      )}
    </section>
  );
}
