import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import type { DeviceSyncClient } from "./device-sync-client";
import { StoreFailure } from "./stores-client";
import { dateTime } from "./DeviceSetupPanel";
import {
  batchClock,
  batchPeriod,
  batchStates,
  batchTypes,
  civilDay,
  reasonLabel,
  stageLabel,
} from "./device-sync-details";
import type { FailureSelection } from "./DeviceSyncTracks";

const outcomeLabels: Record<string, string> = {
  ok: "Concluído",
  refused: "Recusado",
  error: "Erro",
  received: "Recebido",
  conflict: "Conflito",
  invalid: "Inválido",
  applied: "Aplicado",
  rejected: "Recusado",
};
const failedOutcomes = ["refused", "error", "conflict", "invalid", "rejected"];
function PanelIcon({ name }: { name: "warning" | "close" | "copy" | "check" }) {
  return (
    <svg
      width="16"
      height="16"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.75"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
    >
      {name === "warning" ? (
        <>
          <path d="m10.3 4.5-8 14A1.7 1.7 0 0 0 3.8 21h16.4a1.7 1.7 0 0 0 1.5-2.5l-8-14a2 2 0 0 0-3.4 0Z" />
          <path d="M12 9v4m0 4h.01" />
        </>
      ) : name === "copy" ? (
        <>
          <rect x="8" y="8" width="12" height="12" rx="2" />
          <path d="M16 8V4H4v12h4" />
        </>
      ) : (
        <path
          d={name === "close" ? "m6 6 12 12M6 18 18 6" : "m5 12 4 4L19 6"}
        />
      )}
    </svg>
  );
}
function Field({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div>
      <dt>{name}</dt>
      <dd>{children}</dd>
    </div>
  );
}
function Notice({ rejected = false }: { rejected?: boolean }) {
  return (
    <p
      className={`qg-banner sync-batch-notice ${rejected ? "danger" : "warn"}`}
    >
      <PanelIcon name="warning" />
      <span>
        <strong>
          {rejected
            ? "Lote recusado pela central."
            : "Ocorrência registrada pela central."}
        </strong>
        {rejected && " Ele não entrou nos números."}
      </span>
    </p>
  );
}
export function DeviceBatchPanel({
  selection,
  client,
  store,
  device,
  timezone,
  onClose,
  onExpired,
}: {
  selection: { batch: string } | FailureSelection;
  client?: DeviceSyncClient;
  store: string;
  device: string;
  timezone: string;
  onClose: () => void;
  onExpired: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const trigger = useRef(document.activeElement);
  const id = useId();
  const [copyError, setCopyError] = useState(false);
  const batchId = "batch" in selection ? selection.batch : undefined;
  const failure = "title" in selection ? selection : undefined;
  const query = useQuery({
    queryKey: ["device-batch", store, device, batchId],
    queryFn: ({ signal }) => client!.batch(store, device, batchId!, signal),
    enabled: !!batchId && !!client,
    retry: false,
    refetchOnWindowFocus: false,
    staleTime: 0,
  });
  useEffect(() => {
    const dialog = ref.current;
    if (dialog && !dialog.open) dialog.showModal();
    const oldOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.body.style.overflow = oldOverflow;
      if (trigger.current instanceof HTMLElement) trigger.current.focus();
    };
  }, []);
  useEffect(() => {
    if (query.error instanceof StoreFailure && query.error.status === 401)
      onExpired();
  }, [query.error, onExpired]);
  const b = query.data;
  const lastFailure = b?.events
    .filter(
      (e) =>
        failedOutcomes.includes(e.outcome) &&
        (!b.reason || b.reason === e.reason),
    )
    .at(-1);
  const reason = b?.reason || lastFailure?.reason;
  const period = b ? batchPeriod(b, timezone) : undefined;
  return (
    <dialog
      ref={ref}
      className="device-batch-panel"
      aria-labelledby={`${id}-title`}
      onCancel={onClose}
      onClose={onClose}
    >
      <header>
        <button
          className="sync-panel-close"
          aria-label="Fechar detalhe"
          onClick={onClose}
        >
          <PanelIcon name="close" />
        </button>
        <div className="sync-panel-heading">
          <span className="device-note sync-panel-eyebrow">
            {batchId ? "Lote de vendas" : "Telemetria do agente"}
          </span>
          <div className="sync-panel-title">
            <h2 id={`${id}-title`}>
              {b
                ? [
                    batchClock(b.received_at ?? b.created_at, timezone),
                    b.type && batchTypes[b.type],
                  ]
                    .filter(Boolean)
                    .join(" · ")
                : (failure?.title ?? "Detalhe do lote")}
            </h2>
            {b && (
              <span
                className={`qg-pill ${b.status === "applied" ? "ok" : b.status === "rejected" ? "danger" : "warn"}`}
              >
                {batchStates[b.status]}
              </span>
            )}
          </div>
          {b && (
            <div className="sync-batch-id">
              <code title={b.id}>{b.id.slice(0, 8)}…</code>
              <button
                aria-label="Copiar identificador do lote"
                onClick={() => {
                  void (
                    navigator.clipboard?.writeText(b.id) ?? Promise.reject()
                  ).catch(() => setCopyError(true));
                }}
              >
                <PanelIcon name="copy" />
              </button>
            </div>
          )}
        </div>
      </header>
      {copyError && (
        <p role="status" className="sync-panel-note">
          Não foi possível copiar o identificador.
        </p>
      )}
      {batchId &&
        !b &&
        (query.isError ? (
          <section>
            <p role="alert">
              {query.error instanceof StoreFailure && query.error.status === 404
                ? "Lote não encontrado neste dispositivo."
                : query.error instanceof StoreFailure &&
                    query.error.status === 403
                  ? "Seu papel não permite consultar este lote."
                  : "Não foi possível carregar o lote."}
            </p>
            <button onClick={() => void query.refetch()}>Tentar de novo</button>
          </section>
        ) : (
          <p role="status" className="sync-panel-note">
            Carregando lote…
          </p>
        ))}
      {failure && (
        <section>
          <p className="qg-banner danger sync-batch-notice">
            <PanelIcon name="warning" />
            <strong>Falha registrada pelo agente.</strong>
          </p>
          <dl>
            {failure.at && (
              <Field name="Horário">{dateTime(failure.at, timezone)}</Field>
            )}
            {failure.day && <Field name="Dia">{civilDay(failure.day)}</Field>}
            {failure.failure?.stage && (
              <Field name="Etapa">{stageLabel(failure.failure.stage)}</Field>
            )}
            {failure.failure?.reason && (
              <Field name="Motivo">{reasonLabel(failure.failure.reason)}</Field>
            )}
          </dl>
          <p className="sync-panel-guidance">
            Esta telemetria não informa o identificador do lote. Consulte um
            lote na tabela para ver os eventos da central.
          </p>
        </section>
      )}
      {b && (
        <>
          {(b.status === "rejected" || reason) && (
            <section>
              <Notice rejected={b.status === "rejected"} />
              {(lastFailure?.stage || reason) && (
                <>
                  <h3>Motivo</h3>
                  <dl>
                    {lastFailure?.stage && (
                      <Field name="Etapa">
                        {stageLabel(lastFailure.stage)}
                      </Field>
                    )}
                    {reason && (
                      <Field name="Motivo">{reasonLabel(reason)}</Field>
                    )}
                    {b.validation && (
                      <Field name="Código de validação">
                        {b.validation.code} · campo {b.validation.field} · parte{" "}
                        {b.validation.part || "—"} · linha{" "}
                        {b.validation.row || "—"}
                      </Field>
                    )}
                  </dl>
                </>
              )}
              <p className="sync-panel-guidance">
                Se a recusa se repetir, fale com o suporte da plataforma e
                informe o identificador do lote.
              </p>
            </section>
          )}
          <section>
            <h3>Resumo</h3>
            <dl>
              {b.received_at && (
                <Field name="Recebido">
                  {dateTime(b.received_at, timezone)}
                </Field>
              )}
              {b.applied_at && (
                <Field name="Aplicado">
                  {dateTime(b.applied_at, timezone)}
                </Field>
              )}
              {b.type && <Field name="Tipo">{batchTypes[b.type]}</Field>}
              {period && <Field name="Período">{period}</Field>}
              {(b.type === "history" || b.type === "initial") && b.day && (
                <Field name="Dia">{civilDay(b.day)}</Field>
              )}
              {b.generation && (
                <Field name="Geração">
                  <code>{b.generation}</code>
                </Field>
              )}
              {b.part !== undefined && b.parts !== undefined && (
                <Field name="Partes">
                  Parte {b.part} de {b.parts}
                </Field>
              )}
              <Field name="Linhas">{b.rows.toLocaleString("pt-BR")}</Field>
            </dl>
          </section>
          {(b.events.length > 0 || b.events_truncated) && (
            <section>
              <h3>Eventos da central</h3>
              {b.events.length > 0 && (
                <ol className="sync-events">
                  {b.events.map((e, i) => (
                    <li key={i}>
                      <span
                        className={`sync-event-icon ${failedOutcomes.includes(e.outcome) ? "failed" : ""}`}
                      >
                        <PanelIcon
                          name={
                            failedOutcomes.includes(e.outcome)
                              ? "close"
                              : "check"
                          }
                        />
                      </span>
                      <div>
                        <strong>{stageLabel(e.stage)}</strong>
                        <span className="sync-event-meta">
                          {batchClock(e.at, timezone)} ·{" "}
                          {outcomeLabels[e.outcome] ??
                            "Resultado não detalhado"}
                        </span>
                      </div>
                    </li>
                  ))}
                </ol>
              )}
              {b.events_truncated && (
                <p role="status" className="sync-timeline-note">
                  Exibindo somente os eventos mais recentes; a linha do tempo
                  está incompleta.
                </p>
              )}
            </section>
          )}
        </>
      )}
    </dialog>
  );
}
