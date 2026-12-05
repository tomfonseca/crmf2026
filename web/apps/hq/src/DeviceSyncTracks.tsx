import { useId, useState } from "react";
import type { DeviceSync } from "./device-sync-client";
import { dateTime } from "./DeviceSetupPanel";
import {
  civilDay,
  dailyActivity,
  cycleFailure,
  historyFailure,
  reasonLabel,
  stageLabel,
  type SyncFailure,
} from "./device-sync-details";

const labels: Record<string, string> = {
  a: "Sem novidades",
  p: "OK / lote aplicado",
  r: "Atrasado ou repetido",
  f: "Falhou",
  empty: "Sem dados",
  missing: "Sem dados",
  pending: "Pendente",
};
function Block({
  label,
  tone,
  index,
  count,
  children,
  onFailure,
}: {
  label: string;
  tone: string;
  index: number;
  count: number;
  children: React.ReactNode;
  onFailure?: () => void;
}) {
  const id = useId();
  const [open, setOpen] = useState(false);
  return (
    <span
      className="sync-block-wrap"
      onMouseEnter={() => setOpen(true)}
      onMouseLeave={() => setOpen(false)}
    >
      <button
        type="button"
        className={`device-cycle cycle-${tone}`}
        aria-label={label}
        aria-describedby={open ? id : undefined}
        onFocus={() => setOpen(true)}
        onBlur={() => setOpen(false)}
        onKeyDown={(e) => {
          if (e.key === "Escape") {
            e.stopPropagation();
            setOpen(false);
          }
        }}
        onClick={() => {
          if (onFailure) {
            setOpen(false);
            onFailure();
          } else setOpen(true);
        }}
      />
      {open && (
        <span
          role="tooltip"
          id={id}
          className="sync-tooltip"
          // Clamp to the track edges even for a short strip on mobile.
          style={{
            left: `clamp(calc(-${index} * (100% + var(--sync-block-gap))), 0px, calc(${count - index} * (100% + var(--sync-block-gap)) - var(--sync-block-gap) - var(--sync-tooltip-width)))`,
          }}
        >
          {children}
        </span>
      )}
    </span>
  );
}
export type FailureSelection = {
  title: string;
  at?: string;
  failure?: SyncFailure;
  day?: string;
};
export function DeviceSyncTracks({
  data,
  timezone,
  onFailure,
  onBatch,
}: {
  data: DeviceSync;
  timezone: string;
  onFailure: (f: FailureSelection) => void;
  onBatch?: (id: string) => void;
}) {
  const days = [...(data.history_days ?? [])].sort((a, b) =>
    a.day.localeCompare(b.day),
  );
  const activity = dailyActivity(data);
  const latest = days
    .filter((d) => d.result !== "missing")
    .sort(
      (a, b) =>
        Date.parse(b.at ?? "") - Date.parse(a.at ?? "") ||
        b.day.localeCompare(a.day),
    )[0];
  const lastError =
    latest?.result === "failed" ? historyFailure(data, latest.day) : undefined;
  const history = data.history;
  const recentError = data.history_last_error;
  const oldestDay = data.history_oldest_day ?? latest?.day;
  const finished =
    !!history &&
    history.percent === 100 &&
    history.months_done >= history.months_target;
  return (
    <div className="sync-tracks">
      {history ? (
        <div className="sync-history-summary">
          <div>
            <span>
              <strong>
                {recentError || latest?.result === "failed"
                  ? "Histórico com erro"
                  : finished
                    ? "Histórico concluído"
                    : "Histórico em andamento"}
              </strong>{" "}
              · {history.months_done} de {history.months_target} meses
            </span>
            <span>{history.percent}%</span>
          </div>
          <progress
            aria-label="Progresso do histórico"
            value={history.percent}
            max={100}
          />
          {oldestDay && (
            <p>
              {!data.history_oldest_day && latest?.result === "failed"
                ? `Último erro: ${civilDay(latest.day)} · ${reasonLabel(lastError?.reason)}`
                : !finished && latest?.result === "pending"
                  ? `Em andamento: ${civilDay(latest.day)}`
                  : `Último dia tratado: ${civilDay(oldestDay)}`}
            </p>
          )}
          {recentError && (
            <button
              type="button"
              onClick={() => {
                if (onBatch) onBatch(recentError.batch_id);
                else
                  onFailure({
                    title: "Falha no histórico",
                    day: recentError.day,
                    at: recentError.at,
                  });
              }}
            >
              Último erro: {civilDay(recentError.day)} ·{" "}
              {reasonLabel(recentError.reason)}
            </button>
          )}
        </div>
      ) : (
        <p className="device-note">Histórico: progresso não informado.</p>
      )}
      <p className="sync-track-label">
        {data.cycles
          ? "Dia a dia · últimos 40 ciclos"
          : "Dia a dia · lotes recebidos"}
      </p>
      <div className="sync-track" aria-label="Últimos ciclos">
        {activity.length ? (
          activity.map((cycle, i) => {
            const { result, batch } = cycle;
            const resultLabel =
              cycle.source === "batch" && result === "r"
                ? "Lote recebido / em inspeção"
                : labels[result];
            const failure =
              result === "f" && cycle.source === "cycle"
                ? cycleFailure(data, cycle.at)
                : undefined;
            return (
              <Block
                key={i}
                index={i}
                count={activity.length}
                label={`${cycle.source === "batch" ? "Lote" : "Ciclo"} ${i + 1}: ${resultLabel}`}
                tone={result}
                onFailure={
                  batch && onBatch
                    ? () => onBatch(batch)
                    : result === "f" && cycle.source === "cycle"
                      ? () =>
                          onFailure({
                            title: "Falha no ciclo",
                            at: cycle?.at,
                            failure,
                          })
                      : undefined
                }
              >
                <strong>{resultLabel}</strong>
                <span>
                  {cycle.at
                    ? dateTime(cycle.at, timezone)
                    : "Horário não informado"}
                </span>
                <span>
                  {cycle.ms !== undefined
                    ? `Duração: ${cycle.ms / 1000} s`
                    : "Duração não informada"}
                </span>
                {result === "f" && (
                  <>
                    <span>
                      {failure
                        ? stageLabel(failure.stage)
                        : "Etapa não informada"}
                    </span>
                    <span>{reasonLabel(failure?.reason)}</span>
                  </>
                )}
              </Block>
            );
          })
        ) : (
          <span className="device-note">Não informado</span>
        )}
      </div>
      {activity.length > 0 && (
        <div className="sync-track-axis">
          <span>
            {data.cycle_log?.[0]
              ? dateTime(data.cycle_log[0].at, timezone)
              : "Mais antigo"}
          </span>
          <span>Mais recente</span>
        </div>
      )}
      <p className="sync-track-label">Histórico · últimos 40 dias</p>
      <div className="sync-track" aria-label="Últimos dias do histórico">
        {days.length ? (
          days.map((d, i) => {
            const tone = {
              applied: "p",
              empty: "a",
              failed: "f",
              pending: "r",
              missing: "empty",
            }[d.result];
            const result = {
              applied: "Lote aplicado",
              empty: "Dia conferido sem linhas",
              failed: "Falhou",
              pending: "Pendente",
              missing: "Sem dados",
            }[d.result];
            const failure =
              d.result === "failed" ? historyFailure(data, d.day) : undefined;
            return (
              <Block
                key={d.day}
                index={i}
                count={days.length}
                tone={tone}
                label={`Dia ${civilDay(d.day)}: ${result}`}
                onFailure={
                  d.result === "failed"
                    ? () =>
                        onFailure({
                          title: "Falha no histórico",
                          day: d.day,
                          at: d.at,
                          failure,
                        })
                    : undefined
                }
              >
                <strong>
                  {civilDay(d.day)} · {result}
                </strong>
                <span>
                  {d.at ? dateTime(d.at, timezone) : "Horário não informado"}
                </span>
                {d.rows !== undefined && (
                  <span>{d.rows.toLocaleString("pt-BR")} linhas</span>
                )}
                <span>Duração não informada</span>
                {d.result === "failed" && (
                  <>
                    <span>
                      {failure
                        ? stageLabel(failure.stage)
                        : "Etapa não informada"}
                    </span>
                    <span>{reasonLabel(failure?.reason)}</span>
                  </>
                )}
              </Block>
            );
          })
        ) : (
          <span className="device-note">Dias do histórico não informados.</span>
        )}
      </div>
      {days.length > 0 && (
        <div className="sync-track-axis">
          <span>{civilDay(days[0].day)}</span>
          <span>{civilDay(days[days.length - 1].day)}</span>
        </div>
      )}
      <div className="sync-track-footer">
        <div className="device-cycle-legend">
          {["a", "p", "r", "f", "empty"].map((c) => (
            <span key={c}>
              <i className={`device-cycle cycle-${c}`} />
              {labels[c]}
            </span>
          ))}
        </div>
        <p className="sync-help">
          Passe o mouse, use o foco ou toque em um bloco para ver o detalhe.
        </p>
      </div>
    </div>
  );
}
