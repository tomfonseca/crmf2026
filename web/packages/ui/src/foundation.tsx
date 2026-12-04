import {
  useEffect,
  useId,
  useRef,
  useState,
  type ButtonHTMLAttributes,
  type ReactNode,
} from "react";
import { Icon } from "./components";

export function Button({
  variant = "secondary",
  compact = false,
  className = "",
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: "primary" | "secondary" | "ghost" | "danger" | "destructive";
  compact?: boolean;
}) {
  return (
    <button
      type="button"
      {...props}
      className={`ds-button ds-button--${variant} ${compact ? "ds-button--compact" : ""} ${className}`}
    />
  );
}
export function Banner({
  tone = "neutral",
  children,
  action,
}: {
  tone?: "neutral" | "info" | "success" | "warning" | "danger";
  children: ReactNode;
  action?: ReactNode;
}) {
  return (
    <div
      className={`ds-banner ds-banner--${tone}`}
      role={tone === "danger" ? "alert" : "status"}
    >
      <Icon
        name={
          tone === "success"
            ? "check"
            : tone === "danger" || tone === "warning"
              ? "triangle"
              : "alert"
        }
        size={16}
      />
      <span>{children}</span>
      {action}
    </div>
  );
}
export function DataTable({
  caption,
  headings,
  rows,
  numeric = [],
}: {
  caption: string;
  headings: string[];
  rows: ReactNode[][];
  numeric?: number[];
}) {
  return (
    <div
      className="ds-table-scroll"
      role="region"
      aria-label={caption}
      tabIndex={0}
    >
      <table className="ds-table">
        <caption>{caption}</caption>
        <thead>
          <tr>
            {headings.map((h, i) => (
              <th
                key={h}
                scope="col"
                className={numeric.includes(i) ? "is-numeric" : ""}
              >
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, r) => (
            <tr key={r}>
              {row.map((value, c) =>
                c === 0 ? (
                  <th key={c} scope="row">
                    {value}
                  </th>
                ) : (
                  <td
                    key={c}
                    className={numeric.includes(c) ? "is-numeric" : ""}
                  >
                    {value}
                  </td>
                ),
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
export function Tabs({
  label,
  tabs,
}: {
  label: string;
  tabs: { id: string; label: string; content: ReactNode }[];
}) {
  const prefix = useId();
  const [selected, setSelected] = useState(0);
  return (
    <div>
      <div className="ds-tabs" role="tablist" aria-label={label}>
        {tabs.map((tab, i) => (
          <button
            key={tab.id}
            type="button"
            role="tab"
            id={`${prefix}-${tab.id}`}
            aria-controls={`${prefix}-panel-${tab.id}`}
            aria-selected={selected === i}
            tabIndex={selected === i ? 0 : -1}
            onClick={() => setSelected(i)}
            onKeyDown={(e) => {
              const next =
                e.key === "Home"
                  ? 0
                  : e.key === "End"
                    ? tabs.length - 1
                    : e.key === "ArrowRight"
                      ? (i + 1) % tabs.length
                      : e.key === "ArrowLeft"
                        ? (i - 1 + tabs.length) % tabs.length
                        : null;
              if (next !== null) {
                e.preventDefault();
                setSelected(next);
                e.currentTarget.parentElement
                  ?.querySelectorAll<HTMLButtonElement>("button")
                  [next]?.focus();
              }
            }}
          >
            {tab.label}
          </button>
        ))}
      </div>
      {tabs.map((tab, i) => (
        <div
          className="ds-tab-panel"
          key={tab.id}
          role="tabpanel"
          id={`${prefix}-panel-${tab.id}`}
          aria-labelledby={`${prefix}-${tab.id}`}
          hidden={selected !== i}
          tabIndex={0}
        >
          {tab.content}
        </div>
      ))}
    </div>
  );
}
export function Filters({
  children,
  applied,
  onClear,
}: {
  children: ReactNode;
  applied: { id: string; label: string; onRemove: () => void }[];
  onClear: () => void;
}) {
  return (
    <div className="ds-filters">
      <div className="ds-filter-controls">{children}</div>
      {applied.length > 0 && (
        <div className="ds-filter-chips" aria-label="Filtros aplicados">
          {applied.map((filter) => (
            <Button
              key={filter.id}
              compact
              onClick={filter.onRemove}
              aria-label={`Remover filtro ${filter.label}`}
            >
              {filter.label}
              <Icon name="close" size={14} />
            </Button>
          ))}
          <Button variant="ghost" onClick={onClear}>
            Limpar filtros
          </Button>
        </div>
      )}
    </div>
  );
}
export function Dialog({
  title,
  children,
  onClose,
  onConfirm,
  confirmation,
  confirmLabel = "Confirmar",
}: {
  title: string;
  children: ReactNode;
  onClose: () => void;
  onConfirm: () => void;
  confirmation?: string;
  confirmLabel?: string;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const trigger = useRef(document.activeElement);
  const id = useId();
  const [typed, setTyped] = useState("");
  useEffect(() => {
    const dialog = ref.current;
    if (dialog && !dialog.open) dialog.showModal();
    return () => {
      // Removing the node closes a native dialog. Calling close() here queues a
      // close event during StrictMode replay and would dismiss the reopened modal.
      if (trigger.current instanceof HTMLElement) trigger.current.focus();
    };
  }, []);
  return (
    <dialog
      ref={ref}
      className="ds-dialog"
      aria-labelledby={`${id}-title`}
      aria-describedby={`${id}-description`}
      onCancel={onClose}
      onClose={onClose}
    >
      <header>
        <h2 id={`${id}-title`}>{title}</h2>
        <Button aria-label="Fechar diálogo" onClick={onClose}>
          <Icon name="close" />
        </Button>
      </header>
      <div className="ds-dialog-body">
        <div id={`${id}-description`}>{children}</div>
        {confirmation && (
          <label>
            Para confirmar, digite <strong>{confirmation}</strong>
            <input
              value={typed}
              onChange={(e) => setTyped(e.target.value)}
              autoComplete="off"
            />
          </label>
        )}
      </div>
      <footer>
        <Button onClick={onClose}>Cancelar</Button>
        <Button
          variant={confirmation ? "destructive" : "primary"}
          disabled={!!confirmation && typed !== confirmation}
          onClick={onConfirm}
        >
          {confirmLabel}
        </Button>
      </footer>
    </dialog>
  );
}
export type BarDatum = {
  label: string;
  value: number | null;
  comparison?: number | null;
};
export function BarChart({
  title,
  summary,
  data,
  format = String,
}: {
  title: string;
  summary: string;
  data: BarDatum[];
  format?: (value: number) => string;
}) {
  const max = Math.max(
    1,
    ...data.flatMap((d) => [d.value ?? 0, d.comparison ?? 0]),
  );
  return (
    <div className="ds-bar-chart">
      <p>{summary}</p>
      <div
        role="img"
        aria-label={`${title}. ${summary}. ${data.map((d) => `${d.label}: ${d.value === null ? "Sem dados" : format(d.value)}`).join("; ")}`}
        className="ds-bars"
      >
        {data.map((d) => (
          <div key={d.label} className="ds-bar-column">
            <div className="ds-bar-track">
              {d.value === null ? (
                <span className="ds-bar-missing" />
              ) : (
                <span
                  className="ds-bar"
                  style={{ height: `${(100 * d.value) / max}%` }}
                />
              )}
              {d.comparison != null && (
                <span
                  className="ds-bar-comparison"
                  style={{ bottom: `${(100 * d.comparison) / max}%` }}
                />
              )}
            </div>
            <span>{d.label}</span>
          </div>
        ))}
      </div>
      <p className="small muted">
        Azul: período atual · Tracejado cinza: comparação · Contorno tracejado:
        sem dados recebidos
      </p>
      <details>
        <summary>Ver como tabela</summary>
        <DataTable
          caption={title}
          headings={["Período", "Atual", "Comparação"]}
          numeric={[1, 2]}
          rows={data.map((d) => [
            d.label,
            d.value === null ? "Sem dados" : format(d.value),
            d.comparison == null ? "Sem base" : format(d.comparison),
          ])}
        />
      </details>
    </div>
  );
}
export const stateCatalog = [
  {
    title: "Carregando",
    text: "Carregando…",
    note: "Esqueleto no lugar do conteúdo; não mostrar zeros enquanto carrega.",
  },
  {
    title: "Vazio inicial",
    text: "Nenhuma loja cadastrada",
    note: "Cadastre a primeira loja para criar o dispositivo e instalar o agente.",
  },
  {
    title: "Busca sem resultados",
    text: "Nenhum produto encontrado para “losartana 100”.",
    note: "Repete o termo buscado e oferece limpar a busca.",
  },
  {
    title: "Sem vendas, integração saudável",
    text: "Sem vendas · integração ok",
    note: "Venda líquida: R$ 0,00 — somente quando há dados confirmados sem vendas.",
    tone: "info",
  },
  {
    title: "Sem dados recebidos",
    text: "Venda líquida: Sem dados",
    note: "Nunca mostrar zero. Indicar que nada chegou e desde quando.",
  },
  {
    title: "Dados atrasados",
    text: "HIPER904 com dados atrasados: último envio há 47 min.",
    note: "Atenção com o tempo do último envio.",
    tone: "warning",
  },
  {
    title: "Loja ou dispositivo offline",
    text: "HIPER904 offline desde 11:52.",
    note: "Totais avisam que não incluem a loja desde o horário.",
    tone: "danger",
  },
  {
    title: "Dados parciais",
    text: "03/11 e 04/11 sem dados de HIPER904",
    note: "No gráfico, dia sem dados é tracejado, nunca barra zero.",
  },
  {
    title: "Sem meta",
    text: "Sem meta definida pela gerência",
    note: "Sem meta não é 0% de meta.",
  },
  {
    title: "Sem base para comparação",
    text: "Venda líquida R$ 1.284.530 · Sem base de comparação",
    note: "Sem período anterior: variação em texto, sem seta.",
  },
  {
    title: "CMV indisponível ou incompleto",
    text: "Margem bruta Indisponível",
    note: "Custo não recebido do ERP. Os demais indicadores continuam.",
  },
  {
    title: "Erro de API e tentar novamente",
    text: "Não foi possível carregar a visão geral.",
    note: "Erro nunca vira gráfico vazio nem venda zero.",
    tone: "danger",
  },
  {
    title: "Permissão insuficiente",
    text: "Restrito ao papel",
    note: "Esta área é do administrador da rede. Não sugerir plano.",
  },
  {
    title: "Módulo fora do plano",
    text: "Fora do plano da rede",
    note: "Tempo real não faz parte do plano.",
    tone: "info",
  },
  {
    title: "Limite do plano atingido",
    text: "Limite do plano atingido: 20 de 20 usuários.",
    note: "Desabilitar a ação com o motivo.",
    tone: "warning",
  },
  {
    title: "Rede suspensa",
    text: "O acesso da sua rede está suspenso",
    note: "Seus dados não foram apagados.",
  },
  {
    title: "Sessão expirada",
    text: "Sua sessão expirou",
    note: "Volta ao login do mesmo realm; avisa sobre alterações não salvas.",
  },
  {
    title: "Salvamento em andamento",
    text: "Salvando…",
    note: "Botão desabilitado; campos travados.",
  },
  {
    title: "Sucesso",
    text: "Metas de novembro salvas às 10:12.",
    note: "Confirmação curta com o que mudou, quando e por quem.",
    tone: "success",
  },
  {
    title: "Conflito de edição",
    text: "Gabriela alterou para R$ 690.000 às 15:02.",
    note: "Usuário escolhe; não sobrescreve em silêncio.",
    tone: "warning",
  },
  {
    title: "Resultado ainda não confirmado",
    text: "Aguardando confirmação",
    note: "Ação enviada mas sem confirmação: nunca “concluído” antes da confirmação.",
    tone: "warning",
  },
  {
    title: "Confirmação destrutiva",
    text: "Para confirmar, digite Servidor da loja",
    note: "Diálogo com consequências e digitação do alvo.",
  },
  {
    title: "Alterações não salvas",
    text: "Alterações não salvas",
    note: "Sair sem salvar? Continuar editando.",
    tone: "warning",
  },
] as const;
export function StateCard({ index }: { index: number }) {
  const state = stateCatalog[index];
  if (!state) return null;
  return (
    <article className="ds-state-card">
      <h2>
        <small>{String(index + 1).padStart(2, "0")}</small> {state.title}
      </h2>
      <div className="ds-state-sample">
        {index === 0 ? (
          <div role="status">
            <span className="ds-skeleton" />
            <span className="ds-skeleton" />
            Carregando…
          </div>
        ) : index === 17 ? (
          <Button variant="primary" disabled>
            Salvando…
          </Button>
        ) : "tone" in state ? (
          <Banner tone={state.tone}>{state.text}</Banner>
        ) : (
          <p>{state.text}</p>
        )}
      </div>
      <p>{state.note}</p>
    </article>
  );
}
