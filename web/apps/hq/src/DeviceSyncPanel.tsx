import type { DeviceSync } from "./device-sync-client";
import { duration, syncLabels } from "./device-sync-client";
import { NetworkCard } from "./NetworkPresentation";
import { dateTime } from "./DeviceSetupPanel";

const cycleLabels: Record<string, string> = {
  a: "Sem novidades",
  p: "Lote aplicado",
  r: "Atrasado ou repetido",
  f: "Falhou",
};
export function DeviceSyncPanel({
  data,
  timezone,
}: {
  data: DeviceSync;
  timezone: string;
}) {
  const [label, tone] = syncLabels[data.sync_state];
  return (
    <div className="device-column">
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
        <span className={`qg-pill ${tone}`}>{label}</span>
        <dl className="networks-values">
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
        <p>Últimos 40 ciclos</p>
        <div className="device-cycles" aria-label="Últimos ciclos">
          {data.cycles ? (
            [...data.cycles].map((c, i) => (
              <span
                key={i}
                className={`device-cycle cycle-${c}`}
                title={`Ciclo ${i + 1}: ${cycleLabels[c] ?? "Não informado"}`}
                aria-label={`Ciclo ${i + 1}: ${cycleLabels[c] ?? "Não informado"}`}
              />
            ))
          ) : (
            <span>Não informado</span>
          )}
        </div>
        <p className="device-cycle-legend">
          {Object.entries(cycleLabels).map(([key, text]) => (
            <span key={key}>
              <i className={`device-cycle cycle-${key}`} />
              {text}
            </span>
          ))}
        </p>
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
                  {[
                    "Recebido",
                    "Tipo",
                    "Período e resumo",
                    "Linhas",
                    "Situação",
                  ].map((c) => (
                    <th key={c}>{c}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {data.batches.slice(0, 10).map((b) => (
                  <tr key={b.id}>
                    <th scope="row">{dateTime(b.received_at, timezone)}</th>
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
                      {b.window_from.split("-").reverse().join("/")}–
                      {b.window_to.split("-").reverse().join("/")}
                      <small className="device-note">
                        Resumo não informado
                      </small>
                    </td>
                    <td>{b.rows}</td>
                    <td>
                      <span
                        className={`qg-pill ${b.status === "applied" ? "ok" : "warn"}`}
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
