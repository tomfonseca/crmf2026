import { useState } from "react";
import type { DeviceSync, DeviceSyncClient } from "./device-sync-client";
import { DeviceSyncTracks, type FailureSelection } from "./DeviceSyncTracks";
import { DeviceBatchPanel } from "./DeviceBatchPanel";
import "./device-sync.css";
import { duration } from "./device-sync-client";
import { NetworkCard } from "./NetworkPresentation";
import { dateTime } from "./DeviceSetupPanel";
import { batchClock, batchPeriod, batchSummary } from "./device-sync-details";

export function DeviceSyncPanel({
  data,
  timezone,
  client,
  store = "",
  device = "",
  onExpired = () => {},
}: {
  data: DeviceSync;
  timezone: string;
  client?: DeviceSyncClient;
  store?: string;
  device?: string;
  onExpired?: () => void;
}) {
  const [selection, setSelection] = useState<
    { batch: string } | FailureSelection
  >();
  return (
    <div className="device-column device-sync-column">
      {selection && (
        <DeviceBatchPanel
          key={"batch" in selection ? selection.batch : selection.title}
          selection={selection}
          client={client}
          store={store}
          device={device}
          timezone={timezone}
          onClose={() => setSelection(undefined)}
          onExpired={onExpired}
        />
      )}
      <NetworkCard
        title="Sincronização"
        subtitle={data.revoked_at ? undefined : "Atualiza sozinho a cada 15 s"}
        action={
          <span>
            {data.plan_name}
            {data.realtime ? " · módulo tempo real" : ""}
          </span>
        }
      >
        <DeviceSyncTracks
          data={data}
          timezone={timezone}
          onFailure={setSelection}
        />
        <details className="sync-operational">
          <summary>Dados operacionais</summary>
          <dl className="device-sync-values">
            <div>
              <dt>Intervalo efetivo</dt>
              <dd>{duration(data.interval_seconds)}</dd>
            </div>
            <div>
              <dt>Último ciclo</dt>
              <dd>
                {dateTime(data.last_cycle_at, timezone)}
                {data.last_cycle_ms !== undefined &&
                  ` · ${data.last_cycle_ms / 1000} s`}
              </dd>
            </div>
            <div>
              <dt>Próximo ciclo</dt>
              <dd>
                {data.revoked_at ? "—" : dateTime(data.next_cycle_at, timezone)}
              </dd>
            </div>
            <div>
              <dt>Idade dos dados</dt>
              <dd>{duration(data.data_age_seconds)}</dd>
            </div>
            <div>
              <dt>Modo</dt>
              <dd>
                {data.mode
                  ? {
                      delta: "Incremental",
                      initial: "Carga inicial",
                      repair: "Reparo",
                      idle: "Em espera",
                      blocked: "Bloqueado",
                    }[data.mode]
                  : "—"}
              </dd>
            </div>
            <div>
              <dt>Conferência por hora</dt>
              <dd>
                {data.hour_check
                  ? `${{ ok: "OK", repairing: "Diferença, reparando", pending: "Pendente" }[data.hour_check.state]} · ${dateTime(data.hour_check.hour, timezone)}`
                  : "—"}
              </dd>
            </div>
            <div>
              <dt>Histórico</dt>
              <dd>
                {data.history
                  ? `${data.history.months_done} de ${data.history.months_target} meses · ${data.history.percent}%`
                  : "—"}
              </dd>
            </div>
            <div>
              <dt>Lotes em inspeção</dt>
              <dd>{data.inspection_count}</dd>
            </div>
          </dl>
        </details>
        {data.revoked_at && (
          <p>
            Revogado em {dateTime(data.revoked_at, timezone)} · dados congelados
            no último ciclo real.
          </p>
        )}
      </NetworkCard>
      <NetworkCard title="Últimos lotes de vendas">
        {data.inspection_count > 0 && (
          <p className="qg-banner warn">
            Há lotes em inspeção na central. Confira o monitor de envios antes
            de intervir no agente.
          </p>
        )}
        {data.batches.length ? (
          <div className="devices-table-scroll">
            <table className="devices-table">
              <thead>
                <tr>
                  {["Recebido", "Tipo", "Período", "Linhas", "Situação"].map(
                    (c) => (
                      <th key={c}>{c}</th>
                    ),
                  )}
                </tr>
              </thead>
              <tbody>
                {data.batches.slice(0, 10).map((b) => (
                  <tr
                    key={b.id}
                    className="sync-batch-row"
                    onClick={() => setSelection({ batch: b.id })}
                  >
                    <th scope="row">
                      <button
                        className="sync-batch-link"
                        onClick={() => setSelection({ batch: b.id })}
                      >
                        {b.type === "history"
                          ? dateTime(b.received_at, timezone)
                          : batchClock(b.received_at, timezone)}
                      </button>
                    </th>
                    <td>
                      {b.type
                        ? {
                            delta: "Incremental",
                            repair: "Reparo da hora",
                            initial: "Carga inicial",
                            history: "Histórico",
                          }[b.type]
                        : "Não informado"}
                    </td>
                    <td>
                      {[batchPeriod(b, timezone), batchSummary(b.summary)]
                        .filter(Boolean)
                        .join(" · ")}
                    </td>
                    <td>{b.rows}</td>
                    <td>
                      <span
                        className={`qg-pill ${b.status === "applied" ? "ok" : b.status === "rejected" ? "danger" : "warn"}`}
                      >
                        {
                          {
                            applied: "Aplicado",
                            inspection: "Em inspeção",
                            rejected: "Recusado",
                          }[b.status]
                        }
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <p>Nenhum lote de vendas recebido ainda.</p>
        )}
      </NetworkCard>
    </div>
  );
}
