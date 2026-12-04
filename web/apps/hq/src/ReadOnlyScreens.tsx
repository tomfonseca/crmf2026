import { Banner, KpiCard } from "@crmf/ui";
import { Heading, NetworkCard } from "./NetworkPresentation";
import { GridTable, Pill } from "./OperationalScreens";
import "./read-only.css";

// Presentation only: these routes have no read API yet. Synthetic values are
// opt-in at the DEV preview boundary, never inferred from other control data.
export function ReadOnlyScreen({
  family,
  preview = false,
  empty = false,
  support = false,
  navigate,
}: {
  family: string;
  preview?: boolean;
  empty?: boolean;
  support?: boolean;
  navigate: (path: string) => void;
}) {
  const demo = preview && !empty;
  const overview = family === "overview";
  const users = family === "users";
  const event = family === "auditEvent";
  return (
    <section className="qg-read-only">
      <Heading
        trail={
          overview
            ? "VISÃO GERAL"
            : event
              ? "ADMINISTRAÇÃO › AUDITORIA"
              : "ADMINISTRAÇÃO"
        }
        title={
          overview
            ? "Painel operacional"
            : users
              ? "Usuários internos"
              : event
                ? "Evento de auditoria"
                : "Auditoria"
        }
        subtitle={
          overview
            ? "Saúde das redes, lojas, dispositivos e envios."
            : users
              ? "Equipe da plataforma com acesso ao QG."
              : event
                ? "Detalhes do evento registrado na plataforma."
                : "Registro de ações na plataforma."
        }
        action={
          event || (users && support) ? undefined : (
            <button disabled title="Serviço ainda indisponível">
              {overview
                ? "Atualizar"
                : users
                  ? "Convidar usuário"
                  : "Exportar CSV"}
            </button>
          )
        }
      />
      {!preview && (
        <Banner tone="info">
          Indisponível — integração prevista. Esta tela não consulta o ERP, não
          envia comandos e não altera dados.
        </Banner>
      )}
      {support && <Banner>Acesso de suporte: somente leitura.</Banner>}
      {overview ? (
        <>
          <div className="qg-read-kpis">
            {[
              "Redes ativas",
              "Lojas",
              "Dispositivos",
              "Lotes falhos (24 h)",
            ].map((label, i) => (
              <KpiCard
                key={label}
                label={label}
                value={demo ? ["3", "20", "44", "5"][i] : "Indisponível"}
                hint={
                  demo
                    ? [
                        "1 suspensa · 1 em preparação",
                        "de 3 redes ativas",
                        "38 saudáveis",
                        "em 2 lojas",
                      ][i]
                    : "Sem dados operacionais"
                }
              />
            ))}
          </div>
          <div className="qg-two">
            <NetworkCard
              title="Alertas"
              subtitle="Cada alerta abre o problema correspondente"
            >
              {demo ? (
                <ul className="qg-reference-alerts">
                  {[
                    [
                      "3 lotes falharam na HIPER 904 (Rede Farma Exemplo)",
                      "nas últimas 24 h · erro de processamento",
                      "Ver lotes",
                      "/batches",
                    ],
                    [
                      "Dispositivo da loja 0012 offline há 2 h",
                      "Rede Sul Exemplo · último heartbeat às 12:31",
                      "Ver dispositivo",
                      "/devices",
                    ],
                    [
                      "Rede Norte Exemplo com assinatura em atraso",
                      "tolerância até 05/12/2026",
                      "Ver assinatura",
                      "/tenants",
                    ],
                    [
                      "Preparação da rede Centro Exemplo falhou",
                      "passo aplicar migrações",
                      "Ver preparação",
                      "/tenants",
                    ],
                  ].map(([text, detail, label, path], i) => (
                    <li key={text}>
                      <Pill tone={i < 2 ? "danger" : "warn"}>
                        {i < 2 ? "Crítico" : "Atenção"}
                      </Pill>
                      <div>
                        {text}
                        <small>{detail}</small>
                      </div>
                      <button onClick={() => navigate(path)}>{label}</button>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="qg-unavailable">
                  Alertas indisponíveis. Nenhum estado saudável foi presumido.
                </p>
              )}
            </NetworkCard>
            <NetworkCard
              title="Saúde dos dispositivos"
              subtitle="saudável · atrasado · offline · sem vendas · aguardando instalação"
            >
              {demo && (
                <div className="qg-health-bar" aria-hidden="true">
                  {["ok", "warn", "danger", "accent", "muted"].map(
                    (tone, i) => (
                      <i
                        key={tone}
                        style={{
                          flex: [38, 3, 1, 1, 1][i],
                          background: `var(--ds-${tone})`,
                        }}
                      />
                    ),
                  )}
                </div>
              )}
              <dl className="qg-health-list">
                {[
                  "Saudável",
                  "Atrasado",
                  "Offline",
                  "Sem vendas · integração ok",
                  "Aguardando instalação",
                ].map((label, i) => (
                  <div key={label}>
                    <dt>
                      <Pill tone={["ok", "warn", "danger", "plan", "warn"][i]}>
                        {label}
                      </Pill>
                    </dt>
                    <dd>{demo ? [38, 3, 1, 1, 1][i] : "Indisponível"}</dd>
                  </div>
                ))}
              </dl>
            </NetworkCard>
          </div>
          <NetworkCard
            title="Faturamento agregado por rede"
            subtitle="Mês atual até ontem"
          >
            <GridTable
              title="Faturamento agregado por rede"
              columns={[
                "Rede",
                "Lojas",
                "Faturamento líquido (mês)",
                "Variação",
                "Dados",
              ]}
              rows={
                demo
                  ? [
                      [
                        "Rede Farma Exemplo",
                        "3",
                        "R$ 412.380,00",
                        "▲ 4,1%",
                        <Pill key="health" tone="ok">
                          Saudável
                        </Pill>,
                      ],
                      [
                        "Rede Sul Exemplo",
                        "12",
                        "R$ 1.208.900,00",
                        "▼ 1,3%",
                        <Pill key="health" tone="danger">
                          Offline · 1 loja
                        </Pill>,
                      ],
                      [
                        "Rede Norte Exemplo",
                        "5",
                        "R$ 389.020,00",
                        "▲ 0,8%",
                        <Pill key="health" tone="warn">
                          Atrasado
                        </Pill>,
                      ],
                      [
                        "Rede Centro Exemplo",
                        "—",
                        "Sem dados (em preparação)",
                        "Sem base",
                        <Pill key="health">Sem dados recebidos</Pill>,
                      ],
                    ]
                  : []
              }
            />
            <p className="qg-read-footer">
              Agregado diário por rede; sem vendas individuais nem clientes.
              {preview && " Dados de exemplo."}
            </p>
          </NetworkCard>
        </>
      ) : users ? (
        <>
          <Banner>
            Usuários de redes clientes não aparecem aqui e nunca acessam o QG. O
            primeiro administrador de cada rede é convidado na página da rede.
          </Banner>
          <div className="qg-read-table">
            <GridTable
              title="Usuários internos"
              columns={[
                "Usuário",
                "Papel",
                "Situação",
                "Último acesso",
                "Ações",
              ]}
            />
          </div>
        </>
      ) : event ? (
        <>
          <div className="qg-two">
            <NetworkCard title="Evento">
              <dl className="qg-info">
                {[
                  "Quando",
                  "Ator",
                  "Ação",
                  "Recurso",
                  "Resultado",
                  "Origem",
                  "Correlação",
                ].map((label) => (
                  <div key={label}>
                    <dt>{label}</dt>
                    <dd>Indisponível</dd>
                  </div>
                ))}
              </dl>
            </NetworkCard>
            <NetworkCard title="Detalhes">
              <p className="qg-unavailable">Detalhes indisponíveis.</p>
              <small>
                Somente detalhes técnicos sanitizados; sem credenciais nem
                conteúdo da requisição.
              </small>
            </NetworkCard>
          </div>
          <div>
            <button onClick={() => navigate("/audit")}>
              ← Voltar para a auditoria
            </button>
          </div>
        </>
      ) : (
        <>
          <div className="qg-audit-filters" aria-label="Filtros de auditoria">
            <input
              aria-label="Buscar por ator ou recurso"
              placeholder="Buscar por ator ou recurso"
              disabled
            />
            {["Rede", "Ação", "Período", "Resultado"].map((label) => (
              <label key={label}>
                {label}
                <select disabled>
                  <option>
                    {label === "Período" ? "Últimas 24 h" : "Todos"}
                  </option>
                </select>
              </label>
            ))}
          </div>
          <div className="qg-read-table">
            <GridTable
              title="Auditoria"
              columns={[
                "Quando",
                "Ator",
                "Ação",
                "Recurso afetado",
                "Resultado",
              ]}
            />
          </div>
          <p className="qg-read-footer">
            A auditoria é somente consulta: eventos não podem ser editados nem
            apagados.
          </p>
        </>
      )}
    </section>
  );
}
