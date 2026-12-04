import { useState } from "react";
import { Badge, EmptyState, Icon, KpiCard, Panel } from "./components";
import {
  Banner,
  BarChart,
  Button,
  DataTable,
  Dialog,
  Filters,
  StateCard,
  Tabs,
  stateCatalog,
} from "./foundation";
import "./styles.css";

export const colorTokens = [
  ["page", "#fafafa", "#171717", "Fundo da página"],
  ["surface", "#ffffff", "#262626", "Cartões, menu, cabeçalho"],
  ["border", "#e5e5e5", "#404040", "Bordas e divisórias"],
  ["text", "#404040", "#e5e5e5", "Texto principal"],
  ["muted", "#737373", "#a3a3a3", "Texto secundário"],
  ["input-border", "#d4d4d4", "#525252", "Borda de campo"],
  ["chip", "#f5f5f5", "#333333", "Hover, contador"],
  ["accent", "#066fd1", "#066fd1", "Botão primário, foco"],
  ["accent-text", "#0559a8", "#6aa9ec", "Link, item ativo"],
  ["accent-bg", "#e6f0fa", "#232d37", "Fundo suave de destaque"],
  ["ok", "#1a7a2c", "#5cc96d", "Sucesso"],
  ["warn-fg", "#8a5a00", "#f5b83d", "Atenção"],
  ["danger-fg", "#b02a2a", "#ec7a7a", "Erro, destrutivo"],
  ["danger-solid", "#d63939", "#d63939", "Botão destrutivo sólido"],
];
export default function DesignReference() {
  const section =
    new URLSearchParams(window.location.search).get("section") ?? "components";
  const [theme, setTheme] = useState<"light" | "dark">("light");
  const [dialog, setDialog] = useState(false);
  const [notice, setNotice] = useState("");
  const [store, setStore] = useState("331");
  const [period, setPeriod] = useState("Mês atual");
  const title =
    section === "foundations"
      ? "Fundamentos"
      : section === "states"
        ? "Catálogo de estados obrigatórios"
        : "Componentes";
  return (
    <main className="dashboard ds-design" data-theme={theme}>
      <header className="ds-design-header">
        <div>
          <h1>{title}</h1>
          <p>
            {section === "states"
              ? "Os 23 estados que as telas aplicáveis precisam ter, com o padrão visual e onde cada um aparece desenhado."
              : section === "foundations"
                ? "Tokens do design system CRM Farma, com o azul como destaque e tema claro como padrão. O mesmo conjunto vale para QG e Dash; o QG se diferencia pelo selo “QG” ao lado do logo."
                : "Componentes base de packages/ui, com as variantes usadas nas telas. Use o botão ao lado para ver o tema escuro."}
          </p>
        </div>
        <Button
          aria-label={`Usar tema ${theme === "light" ? "escuro" : "claro"}`}
          onClick={() => setTheme(theme === "light" ? "dark" : "light")}
        >
          <Icon name={theme === "light" ? "moon" : "sun"} />
        </Button>
      </header>
      <nav className="ds-design-nav" aria-label="Referência visual">
        <a href="?section=foundations">Fundamentos</a>
        <a href="?section=components">Componentes</a>
        <a href="?section=states">Estados</a>
        <Badge>Dados de exemplo · desenvolvimento</Badge>
      </nav>
      {section === "foundations" ? (
        <div className="ds-design-stack">
          <div className="ds-design-grid">
            <Panel
              title="Cores"
              subtitle="Pares claro / escuro; contraste de texto ≥ 4,5:1 nos dois temas"
            >
              <p className="small muted">Claro · Escuro</p>
              {colorTokens.map(([name, light, dark, description]) => (
                <div key={name} className="ds-token-row">
                  <span>
                    <i className="ds-swatch" style={{ background: light }} />
                    <i className="ds-swatch" style={{ background: dark }} />
                  </span>
                  <div>
                    <code>ds-{name}</code>
                    <span>
                      {" "}
                      · {light} / {dark} · {description}
                    </span>
                  </div>
                </div>
              ))}
            </Panel>
            <div className="ds-design-stack">
              <Panel
                title="Tipografia"
                subtitle="Inter local; números tabulares em tabelas e KPIs"
                className="ds-typography"
              >
                <DataTable
                  caption="Escala tipográfica"
                  headings={["Uso", "Escala", "Exemplo"]}
                  rows={[
                    [
                      "Título de página",
                      "20px / 28px · 600",
                      <h1 key="title">Planos</h1>,
                    ],
                    [
                      "Título de bloco",
                      "15px / 22px · 600",
                      <h2 key="block">Assinatura e plano</h2>,
                    ],
                    ["Base", "14px / 20px · 400", "Texto de formulário e menu"],
                    [
                      "Corpo de tabela",
                      "13px / 18px · 400",
                      "Rede Farma Exemplo · 3 lojas",
                    ],
                    ["Pequeno", "12px / 16px · 400", "há 4 minutos"],
                    ["Rótulo", "12px / 16px · 500", "SITUAÇÃO"],
                    [
                      "KPI",
                      "24px / 32px · 700",
                      <strong key="kpi" className="kpi-value">
                        R$ 1.234,56
                      </strong>,
                    ],
                  ]}
                />
              </Panel>
              <Panel
                title="Espaçamento e raios"
                subtitle="Grade de 4 px; controles de 36 px (compacto 30 px); alvo de toque de 44 px no celular"
              >
                <div className="ds-design-stack">
                  {[4, 8, 12, 16, 20, 24].map((n, i) => (
                    <div key={n} className="ds-design-row">
                      <code>ds-space-{i + 1}</code>
                      <span
                        style={{
                          width: n,
                          height: 12,
                          background: "var(--ds-accent)",
                          borderRadius: 2,
                        }}
                      />
                      {n} px
                    </div>
                  ))}
                  <div className="ds-design-row">
                    {[4, 6, 8, 10, 9999].map((n) => (
                      <div
                        key={n}
                        style={{
                          border: "2px solid var(--ds-accent)",
                          borderRadius: n,
                          padding: 12,
                        }}
                      >
                        {n === 9999 ? "pill" : `${n}px`}
                      </div>
                    ))}
                  </div>
                </div>
              </Panel>
            </div>
          </div>
          <Panel title="Regras gerais">
            <ul className="ds-design-rules">
              <li>Status sempre com ícone e texto, nunca só cor.</li>
              <li>
                Gráficos sempre com tabela alternativa (“Ver como tabela”).
              </li>
              <li>
                Dados de protótipo são fictícios e marcados com o selo “Dados de
                exemplo”.
              </li>
              <li>
                Ausência de informação aparece como “Sem dados” ou
                “Indisponível”, nunca como zero.
              </li>
              <li>
                Larguras: desktop 1440, tablet 768, celular 360–390 px. O menu
                vira gaveta abaixo de 992 px (345).
              </li>
              <li>
                Ações destrutivas pedem confirmação digitando o nome ou código
                do alvo.
              </li>
              <li>
                Foco visível: contorno de 2 px em destaque e anel de 4 px nos
                campos.
              </li>
              <li>
                Datas e números em pt-BR: R$ 1.234,56 · 14/11/2026 · há 4 min ·
                horário de Brasília.
              </li>
            </ul>
          </Panel>
        </div>
      ) : section === "states" ? (
        <div className="ds-state-grid">
          {stateCatalog.map((state, i) => (
            <StateCard key={state.title} index={i} />
          ))}
        </div>
      ) : (
        <div className="ds-design-stack">
          <Panel
            title="Botão"
            subtitle="Primário (um por tela) · secundário · fantasma · perigo · perigo sólido · desabilitado · compacto 30 px"
          >
            <div className="ds-design-row">
              <Button
                variant="primary"
                onClick={() => setNotice("Plano salvo.")}
              >
                ✓ Salvar plano
              </Button>
              <Button>Cancelar</Button>
              <Button variant="ghost">Ver histórico</Button>
              <Button variant="danger" onClick={() => setDialog(true)}>
                Excluir
              </Button>
              <Button variant="destructive" onClick={() => setDialog(true)}>
                Revogar dispositivo
              </Button>
              <Button variant="primary" disabled>
                Salvando…
              </Button>
              <Button compact>Compacto</Button>
            </div>
          </Panel>
          <Panel
            title="Selo de status"
            subtitle="Ícone + texto; vocabulário fixo por estado"
          >
            <div className="ds-design-row">
              <Badge tone="success">✓ Ativo</Badge>
              <Badge tone="warning">◷ Atrasado</Badge>
              <Badge tone="danger">! Falhou</Badge>
              <Badge tone="accent">↻ Processando</Badge>
              <Badge>Desativado</Badge>
              <Badge tone="warning">◷ Expira em 12 min</Badge>
              <Badge>Fora do plano</Badge>
              <Badge tone="accent">Módulo realtime</Badge>
            </div>
          </Panel>
          <Panel
            title="Faixa"
            subtitle="Erro · atenção · sucesso · informação · neutra"
          >
            <div className="ds-design-stack">
              <Banner
                tone="danger"
                action={
                  <Button
                    compact
                    onClick={() =>
                      setNotice(
                        "Nova tentativa simulada; nenhum dado foi alterado.",
                      )
                    }
                  >
                    Tentar novamente
                  </Button>
                }
              >
                Não foi possível carregar os planos. Nenhum dado foi alterado.
              </Banner>
              <Banner tone="warning">
                Loja HIPER 904 com dados atrasados: último lote processado há 2
                h.
              </Banner>
              <Banner tone="success">{notice || "Plano salvo."}</Banner>
              <Banner tone="info">
                Valores de hoje são parciais e mudam até o fechamento.
              </Banner>
              <Banner>
                Dados de exemplo — não representam uma integração real.
              </Banner>
            </div>
          </Panel>
          <Panel
            title="Campos"
            subtitle="Rótulo sempre visível · erro ligado ao campo (aria-describedby) · somente leitura · seleção · marcação · interruptor"
          >
            <div className="ds-design-fields">
              <label>
                Nome do plano
                <input defaultValue="Plano exemplo" />
                <small>Aparece para a rede no Dash.</small>
              </label>
              <label>
                Código *
                <input
                  defaultValue="basico"
                  aria-invalid="true"
                  aria-describedby="design-code-error"
                />
                <small id="design-code-error">
                  Já existe um plano com esse código.
                </small>
              </label>
              <label>
                Código (imutável)
                <input value="basico" readOnly />
                <small>Não pode ser alterado depois de criado.</small>
              </label>
              <label>
                Intervalo de sincronização
                <select defaultValue="3">
                  <option value="3">3 minutos</option>
                  <option value="5">5 minutos</option>
                </select>
              </label>
            </div>
            <div className="ds-design-row">
              <label>
                <input type="checkbox" defaultChecked /> Módulo core
              </label>
              <label>
                <input type="checkbox" /> Exportação
              </label>
              <label>
                <input type="checkbox" role="switch" defaultChecked /> Plano
                ativo
              </label>
            </div>
          </Panel>
          <Panel
            title="Tabela"
            subtitle="Cabeçalho em maiúsculas · números à direita · rolagem horizontal em telas pequenas"
          >
            <DataTable
              caption="2 de 2 planos · Dados de exemplo"
              headings={["Plano", "Preço", "Limites", "Módulos", "Situação"]}
              numeric={[1]}
              rows={[
                [
                  "Plano exemplo A",
                  "R$ [preço]",
                  "[N] lojas · [N] usuários",
                  <Badge key="modules-a" tone="accent">
                    core · export
                  </Badge>,
                  <Badge key="active" tone="success">
                    ✓ Ativo
                  </Badge>,
                ],
                [
                  "Plano exemplo B",
                  "R$ [preço]",
                  "Ilimitadas · Ilimitados",
                  <Badge key="modules-b" tone="accent">
                    core · realtime
                  </Badge>,
                  <Badge key="disabled">Desativado</Badge>,
                ],
              ]}
            />
          </Panel>
          <Panel
            title="Indicador (KPI)"
            subtitle="Valor, variação com seta e texto; ausência nunca vira zero"
          >
            <div className="kpi-grid">
              <KpiCard
                label="Faturamento líquido"
                value="R$ 48.210,00"
                hint="▲ 6,2% vs. período anterior"
              />
              <KpiCard
                label="CMV"
                value="Indisponível"
                hint="Custo ainda não validado"
              />
              <KpiCard
                label="Ticket médio"
                value="Sem base"
                hint="Sem período anterior para comparar"
              />
            </div>
          </Panel>
          <Panel
            title="Filtro de período e seletor de lojas"
            subtitle="Chip removível; “Limpar filtros”"
          >
            <Filters
              applied={
                store
                  ? [
                      {
                        id: "store",
                        label: "Loja: HIPER 331",
                        onRemove: () => setStore(""),
                      },
                    ]
                  : []
              }
              onClear={() => {
                setStore("");
                setPeriod("Mês atual");
              }}
            >
              <label>
                Período{" "}
                <select
                  value={period}
                  onChange={(e) => setPeriod(e.target.value)}
                >
                  {[
                    "Hoje",
                    "Ontem",
                    "7 dias",
                    "Mês atual",
                    "Mês anterior",
                    "Personalizado",
                  ].map((p) => (
                    <option key={p}>{p}</option>
                  ))}
                </select>
              </label>
              <label>
                Lojas{" "}
                <select
                  value={store}
                  onChange={(e) => setStore(e.target.value)}
                >
                  <option value="">Todas as lojas (3)</option>
                  <option value="331">HIPER 331</option>
                </select>
              </label>
            </Filters>
          </Panel>
          <Panel
            title="Estado vazio"
            subtitle="Vazio inicial · busca sem resultado · fora do plano · sem dados"
          >
            <div className="ds-design-empty">
              <EmptyState icon="plus" title="Nenhum plano cadastrado">
                Cadastre o primeiro plano para criar assinaturas.
              </EmptyState>
              <EmptyState icon="search" title="Nenhum resultado">
                Nenhuma rede corresponde a “farma sul”. Revise a busca.
              </EmptyState>
              <EmptyState icon="lock" title="Disponível em outro plano">
                O módulo realtime não faz parte do plano atual da rede.
              </EmptyState>
              <EmptyState icon="clock" title="Sem dados recebidos">
                A loja ainda não enviou o primeiro lote.
              </EmptyState>
            </div>
          </Panel>
          <Panel
            title="Diálogo, aviso e carregamento"
            subtitle="Confirmação destrutiva digitando o código · aviso de sucesso · salvando · esqueleto"
          >
            <div className="ds-design-grid">
              <div className="ds-design-stack">
                <h2>Excluir plano</h2>
                <p>A exclusão é permanente. Digite exemplo-a para confirmar.</p>
                <Button variant="danger" onClick={() => setDialog(true)}>
                  Abrir confirmação destrutiva
                </Button>
              </div>
              <div className="ds-design-stack">
                <Banner tone="success">Plano salvo.</Banner>
                <Banner>Salvando…</Banner>
                <div role="status">
                  <span className="ds-skeleton" />
                  <span className="ds-skeleton" />
                  Carregando (esqueleto)
                </div>
              </div>
            </div>
          </Panel>
          <Panel
            title="Abas e gráfico de barras"
            subtitle="Uma aba por visão; comparação tracejada; tabela alternativa"
          >
            <Tabs
              label="Exemplo de visões"
              tabs={[
                {
                  id: "chart",
                  label: "Vendas",
                  content: (
                    <BarChart
                      title="Venda líquida por dia"
                      summary="Venda líquida de R$ 48.210,00 no período de exemplo."
                      format={(v) =>
                        v.toLocaleString("pt-BR", {
                          style: "currency",
                          currency: "BRL",
                        })
                      }
                      data={[
                        { label: "01/11", value: 12000, comparison: 11000 },
                        { label: "02/11", value: 16210, comparison: 14000 },
                        { label: "03/11", value: null },
                        { label: "04/11", value: 20000, comparison: 19000 },
                      ]}
                    />
                  ),
                },
                {
                  id: "details",
                  label: "Detalhes",
                  content: (
                    <p>
                      Dados de exemplo. Um dia sem dados não é uma venda zero.
                    </p>
                  ),
                },
              ]}
            />
          </Panel>
        </div>
      )}
      {dialog && (
        <Dialog
          title="Excluir plano"
          confirmation="exemplo-a"
          confirmLabel="Excluir plano"
          onClose={() => setDialog(false)}
          onConfirm={() => {
            setDialog(false);
            setNotice(
              "Plano excluído nesta demonstração; nenhuma operação real foi enviada.",
            );
          }}
        >
          <p>
            A exclusão é permanente. Nenhuma operação real será feita nesta
            página de referência.
          </p>
        </Dialog>
      )}
    </main>
  );
}
