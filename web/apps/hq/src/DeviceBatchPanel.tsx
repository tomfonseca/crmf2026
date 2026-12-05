import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import type { DeviceSyncClient } from "./device-sync-client";
import { StoreFailure } from "./stores-client";
import { dateTime } from "./DeviceSetupPanel";
import {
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
function Field({ name, children }: { name: string; children: ReactNode }) {
  return (
    <div>
      <dt>{name}</dt>
      <dd>{children}</dd>
    </div>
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
  return (
    <dialog
      ref={ref}
      className="device-batch-panel"
      aria-labelledby={`${id}-title`}
      onCancel={onClose}
      onClose={onClose}
    >
      <header>
        <div>
          <span className="device-note">
            {batchId ? "Lote de vendas" : "Telemetria do agente"}
          </span>
          <h2 id={`${id}-title`}>
            {b
              ? `${dateTime(b.received_at ?? b.created_at, timezone)} · ${b.type ? batchTypes[b.type] : "Tipo não informado"}`
              : (failure?.title ?? "Detalhe do lote")}
          </h2>
          {b && (
            <div className="sync-batch-id">
              <span
                className={`qg-pill ${b.status === "applied" ? "ok" : b.status === "rejected" ? "danger" : "warn"}`}
              >
                {batchStates[b.status]}
              </span>
              <code>{b.id}</code>
              <button
                aria-label="Copiar identificador do lote"
                onClick={() => {
                  void (
                    navigator.clipboard?.writeText(b.id) ?? Promise.reject()
                  ).catch(() => setCopyError(true));
                }}
              >
                Copiar
              </button>
            </div>
          )}
        </div>
        <button aria-label="Fechar detalhe" onClick={onClose}>
          ×
        </button>
      </header>
      {copyError && (
        <p role="status">Não foi possível copiar o identificador.</p>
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
          <p role="status">Carregando lote…</p>
        ))}
      {failure && (
        <section>
          <p className="qg-banner danger">Falha registrada pelo agente.</p>
          <dl>
            <Field name="Horário">{dateTime(failure.at, timezone)}</Field>
            {failure.day && <Field name="Dia">{civilDay(failure.day)}</Field>}
            <Field name="Etapa">
              {failure.failure
                ? stageLabel(failure.failure.stage)
                : "Etapa não informada"}
            </Field>
            <Field name="Motivo">{reasonLabel(failure.failure?.reason)}</Field>
          </dl>
          <p>
            Esta telemetria não informa o identificador do lote. Consulte um
            lote na tabela para ver os eventos da central.
          </p>
        </section>
      )}
      {b && (
        <>
          {(b.status === "rejected" || b.reason) && (
            <section>
              <p
                className={`qg-banner ${b.status === "rejected" ? "danger" : "warn"}`}
              >
                {b.status === "rejected"
                  ? "Lote recusado pela central. Ele não entrou nos números."
                  : "Ocorrência registrada pela central."}
              </p>
              <h3>Motivo</h3>
              <p>{reasonLabel(b.reason)}</p>
            </section>
          )}
          <section>
            <h3>Resumo</h3>
            <dl>
              <Field name="Recebido">{dateTime(b.received_at, timezone)}</Field>
              <Field name="Aplicado">{dateTime(b.applied_at, timezone)}</Field>
              <Field name="Tipo">
                {b.type ? batchTypes[b.type] : "Não informado"}
              </Field>
              <Field name="Período">
                {civilDay(b.window_from)} – {civilDay(b.window_to)}
              </Field>
              {b.day && <Field name="Dia">{civilDay(b.day)}</Field>}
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
          <section>
            <h3>Eventos da central</h3>
            {b.events.length ? (
              <ol className="sync-events">
                {b.events.map((e, i) => (
                  <li key={i} className={`event-${e.outcome}`}>
                    <strong>{stageLabel(e.stage)}</strong>
                    <span>
                      {dateTime(e.at, timezone)} · {e.ms / 1000} s
                    </span>
                    <span>
                      {outcomeLabels[e.outcome] ?? "Resultado não informado"} ·{" "}
                      {reasonLabel(e.reason)}
                    </span>
                    <small>
                      {e.scope === "generation"
                        ? "Evento da geração"
                        : "Evento do lote"}
                    </small>
                  </li>
                ))}
              </ol>
            ) : (
              <p>Nenhum evento de recepção informado.</p>
            )}
            {b.events_truncated && (
              <p role="status">
                Exibindo somente os eventos mais recentes; a linha do tempo está
                incompleta.
              </p>
            )}
          </section>
        </>
      )}
    </dialog>
  );
}
