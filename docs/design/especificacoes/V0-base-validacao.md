# V0 — base compartilhada: implementação e validação

Ramo: `sync/v0-fidelidade`, criado da `main`, em `D:/Dev/casa/crmf-v0`.
Sem deploy, push, migração, acesso ao ERP ou mudança de contrato/regra de indicador.

## Evidência local (fora do git)

Diretório: `D:/Dev/casa/crmf-v0/.tools/design/fidelidade/base/`.
`manifest.json` relaciona 36 comparações lado a lado, em **1440 e 390 px**:
338 (fundamentos), 339 (conjunto e nove recortes de componentes), 340 (23 estados),
345 (abas/gráfico, diálogo modal e cascas QG/Dash), além das cascas antes da mudança.
Há também capturas isoladas claras/escuras e o registro `antes-design-ausente-*`.
Os arquivos `antes-*` foram capturados antes das alterações de implementação.

Os catálogos 338–340 só foram fornecidos como PNG desktop de 1440 px: na coluna
esquerda da comparação de 390 px, o PNG é **reduzido proporcionalmente**, não um
protótipo mobile redesenhado. A coluna direita é um viewport Chromium real de 390 px.
As cascas são comparadas às pranchas 142/227, somente em sua área estrutural;
o conteúdo de negócio dessas telas é V1/V2 e não foi declarado visualmente aprovado.

Reprodução, com frontends DEV já iniciados e PNGs locais autorizados:

```sh
node web/scripts/design-fidelity.mjs D:/Dev/casa/crmf/docs/design/telas http://127.0.0.1:5197 http://127.0.0.1:5195
```

O script bloqueia chamadas `/v1/`, verifica erros de página, aguarda fontes locais e
o gráfico assíncrono, captura cada componente e compõe os PNGs no próprio Chromium.
Não copia protótipos para o repositório. Os comparativos não são testes de igualdade pixel a pixel.

## Diferenças observadas no baseline → correção → restante

| Tela/componente | Antes | Correção V0 | Restante e motivo |
|---|---|---|---|
| 338: cores | Dash escuro/teal por padrão; QG com paleta escura própria | Tokens azuis e pares claro/escuro únicos em `ui/src/tokens.css`; claro como padrão | Sem alteração de preferência escura já salva pelo usuário |
| 338: tipografia, espaços, raios | Fonte dependente do SO; raios/espaços incompletos; KPI ausente tratado parcialmente | Inter 400/500/600/700 hospedada localmente, grade 4 px, cinco raios, rótulo 12/16, título 20/28, KPI 24/32 e ausência 20 px | Inter é pedido da V0, embora 338 use fonte de sistema; 24/32 segue 345, embora 338 mostre 28/36 |
| 345: casca Dash | Menu 256/72, mas gaveta só abaixo de 760; tema inicial escuro; faltavam notificações reais/rodapé na área autenticada | Gaveta abaixo de 992, recolhimento inicial entre 992–1279, cabeçalho 56, marca mobile, seletor compacto acessível, versão e notificações sem contagem presumida | Busca mobile não ocupa campo no cabeçalho; navegação continua disponível na gaveta; V1 ajusta conteúdo e ações das telas |
| 345: casca QG | Paleta escura divergente; altura do cabeçalho somava padding; sem versão; sino desabilitado | Tokens comuns, cabeçalho 56, marca mobile, versão, painel de notificações e bloqueio de scroll da gaveta | Busca global continua prevista/desabilitada: escopo aberto em 346 e nenhuma API de busca existente |
| 339: botões | Variantes duplicadas entre aplicações | `Button`: primário, secundário, fantasma, perigo, destrutivo sólido, desabilitado e compacto | Portar cada botão de negócio para a nova API fica com V1/V2, evitando reescrever formulários nesta etapa |
| 339: selo/faixa | Badge existente, sem faixa compartilhada | Selos textuais e `Banner` com ícone, texto, ação opcional e `alert`/`status` | Feed de notificações fica “Indisponível”: não há fonte para inventar alertas/contagem |
| 339: campos | Estilos de campos dispersos | Tokens comuns, exemplo de erro associado, somente leitura, checkbox e switch, alvos móveis 44 px e fonte 16 px | Validação e regras dos formulários reais não mudam |
| 339: tabela | Implementações próprias por tela | `DataTable`: cabeçalho 12 px maiúsculo, corpo 13 px, números à direita, primeira coluna `scope=row`, região rolável/focável e coluna fixa no celular | Tabelas específicas, cartões mobile e paginação existentes preservados para V1/V2 |
| 339: KPI | Valor 28/36; “Indisponível” não recebia o tratamento de ausência | `KpiCard` 24/32, números tabulares; ausência textual 20 px, sem conversão para zero | Valores longos podem quebrar no catálogo a 390 px para preservar o texto completo; compactação de moeda depende do contexto da tela |
| 339/345: filtros | Não havia conjunto compartilhado com chips | `Filters` com controles, remoção individual, “Limpar filtros” e callbacks ao dono do estado | Serialização em URL continua responsabilidade da tela; não se altera contrato de navegação nem filtros autenticados |
| 339: vazio/carregando | Um ícone genérico para todos os vazios; sem catálogo único | Ícones de busca/cadeado/relógio/adição, esqueletos e ausência explícita | Esqueletos estáticos respeitam movimento reduzido e não atrasam o conteúdo |
| 339/345: diálogo | Diálogos diferentes por aplicação; sem base reutilizável comum | `Dialog` nativo até 560 px, tela cheia no celular, confirmação exata, botão vermelho, Escape, contenção nativa de foco e retorno ao acionador | Catálogo usa acionador para abrir modal real em vez de manter diálogo artificialmente aberto no fluxo da página |
| 345: abas | Padrões locais sem API comum | `Tabs`: sublinhado 2 px, tablist, aria-selected, painel associado, setas/Home/End | Abas de rotas existentes não foram convertidas em abas locais: endereços e histórico preservados |
| 345: barras | Barras multicoloridas; gráfico base com destaque teal | Barras compartilhadas em azul, comparação cinza tracejada, lacuna tracejada, frase principal e tabela alternativa; paleta/fontes dos gráficos existentes alinhadas | A composição e escolha dos gráficos de cada tela pertencem a V1/V2; dados ausentes não são sintetizados |
| 340: estados | Sem referência interna com os 23 estados | Catálogo de 23 amostras nomeadas, com carregamento, erro, ausência, permissão/plano, conflito, pendência e confirmação separados | Amostras são exclusivamente sintéticas; não implementam novas regras de atraso, offline, CMV, plano ou segurança |
| 338–340: `/__design` | Rota de referência inexistente | Página compartilhada com três seções, carregada sob `import.meta.env.DEV` nos dois apps | Navegação do catálogo, selo de exemplo e seção de abas/gráfico acrescentam altura frente ao PNG; são ferramentas de inspeção, não novas telas do produto |
| 345: responsivo | Cortes distintos entre QG e Dash | Quatro faixas; menu 256/72/gaveta, KPIs em linha/3/2 colunas, cartões duplos até 960 px, diálogo móvel, campos/toques 44 px | Sem protótipo mobile específico de cada componente, composição aplica 345, não uma reprodução desktop em miniatura |

## Superfície alterada e uso nas próximas etapas

- `web/packages/ui/src/{tokens.css,styles.css,foundation.css,foundation.tsx,components.tsx,index.ts,Notifications.tsx}`:
  base pública para V1/V2. `Filters` e `Tabs` não consultam API; o dono mantém URL e dados.
- `web/packages/ui/src/DesignReference.tsx` e export `@crmf/ui/design`:
  catálogo carregado de forma lazy somente em DEV, sem fallback de autenticação.
- `web/packages/auth/src/auth.css`: remove duplicação de tokens `ds-*`, preserva tokens `auth-*`.
- Cascas e pontos de entrada em `web/apps/{dash,hq}/src`; `web/packages/charts/src/charts.tsx`:
  alinhamento visual, sem alterar semântica de métricas, autorização ou respostas de API.
- Dependência Inter fixada em `web/packages/ui/package.json` e `web/pnpm-lock.yaml`.
- Testes novos em `ui/src/foundation.test.tsx` e `e2e/design-foundation.spec.ts`;
  expectativas antigas de tema ajustadas sem remover verificações.
- Chromium limitado a dois workers em `web/playwright.config.ts` para não disputar
  os carregamentos iniciais do Vite com seis instâncias no Windows. CLI pode sobrescrever.

## Validação

Logs locais: `.tools/v0-{lint,types,unit,build,e2e,backend-lint,backend-test,comparisons}.log`.

- `pnpm --dir web lint`: oxlint sem avisos e Prettier verdes.
- `pnpm --dir web typecheck`: todos os pacotes verdes.
- `pnpm --dir web test --maxWorkers=1 --pool=threads`: **265 testes / 41 arquivos verdes**.
- `pnpm --dir web build`: QG e Dash compilados; fontes locais incluídas.
- `pnpm --dir web test:e2e`: **55 testes Chromium verdes**, incluindo todas as referências
  anteriores e casos novos nos dois apps, a 1440/1100/800/390 px, além de 320/360 já cobertos.
- `python scripts/tasks.py lint-backend`: **0 issues**, privacidade SQL e Terraform formatados.
- `python scripts/tasks.py test-backend`: Go verde; Python **99 testes, 23 skips**
  condicionais de aceitação/ambientes externos não solicitados. Nenhum deploy real foi executado.
- `git diff --check`: verde. Artefatos DEV ausentes dos bundles de produção verificados localmente.

O E2E encontrou e comprovou a correção de um bug de diálogo no replay de efeitos do
React StrictMode: não se deve enfileirar `close()` no cleanup de um modal que será
reaberto pelo replay; o acionador original também precisa sobreviver ao replay para
restaurar o foco. A asserção de foco e a de confirmação digitada permanecem no teste.

## Leituras adicionais à especificação visual

Necessárias para integração segura, sem varredura de dados reais:
`README.md` (introdução), `docs/runbooks/local-development.md`, introdução da spec de fase 1;
`web/{package.json,playwright.config.ts,vitest.config.ts,test/setup.ts}`;
`web/packages/ui/{package.json,src/{styles.css,index.ts,components.tsx}}`;
`web/packages/auth/src/auth.css`, `web/packages/charts/{package.json,src/charts.tsx}`;
`web/apps/dash/src/{App.tsx,App.test.tsx,main.tsx,DashboardShell.tsx,LiveDashboard.tsx,LoginPage.tsx,dashboard.css,live.css}`;
`web/apps/hq/src/{App.tsx,main.tsx,Shell.tsx,Shell.test.tsx,QGPreview.tsx,qg-layout.css,hq.css}`;
`web/e2e/{dashboard.spec.ts,plans-layout.spec.ts}` e `scripts/tasks.py`.
A referência 346 e a casca mobile 297 esclareceram decisões pendentes e uso dos controles.
Os contextos de falha do Playwright e logs foram lidos somente em `.tools`/`web/test-results`.
