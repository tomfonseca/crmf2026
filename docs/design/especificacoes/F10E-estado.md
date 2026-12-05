# F10E — layout do detalhe do dispositivo

## Entrega

- Worktree: `D:/Dev/casa/crmf-f10e`.
- Branch: `sync/f10e-layout`.
- Base: `main` em `f1f88076e03e1253f98bb4a2f9e422703d66dcc5`.
- Escopo: apresentação do detalhe QG e regressões Chromium. Sem alteração de
  API, regras de sincronização, autenticação, dados ou telas de vendedores.
- Sem push, merge, deploy, acesso à produção ou alteração de bancos persistentes/ERP.

## Reprodução e correção

Os oito cenários novos falharam antes da correção. Em 1440 px, o card tinha
1136 px e a faixa estava limitada a 530 px (46,65% do card). Em telas maiores,
a coluna continuava crescendo, mas a faixa não. A grade fixa de 40 posições
também deixava espaço vazio quando o agente informava apenas quatro ciclos.
O afastamento vertical entre legenda e dica era de 22 px.

Correções:

- Coluna do detalhe limitada a **1100 px**, alinhada à margem de conteúdo do QG,
  como a coluna do D2 092; não é centralizada nem esticada em monitores largos.
- Cabeçalho, ações, sincronização e tabela compartilham essa mesma coluna.
  As ações mantêm espaçamento e podem quebrar linha no celular sem ultrapassá-la.
- Regra de coluna única consolidada em `devices.css`, eliminando a disputa
  entre a antiga divisão 5:3 e a sobrescrita em `device-sync.css`.
- Faixas e eixos ocupam toda a largura interna. Blocos flexíveis distribuem o
  espaço entre os registros existentes, sem criar posições ou dados fictícios.
- Legenda e dica reunidas em um rodapé do card: legenda à esquerda e dica à
  direita quando cabem; quebra e alinhamento à esquerda no celular.
- Tooltip limitado às extremidades da faixa, considerando a quantidade real de
  blocos, em vez da antiga regra fixa a partir do vigésimo filho.

As faixas passam a ocupar **1066/1100 px (96,91%)** do card no desktop e
**324/358 px (90,50%)** em 390 px. O restante corresponde a borda e padding,
não a área morta dentro da faixa.

## Regressões e validação

`web/e2e/device-layout.spec.ts` cobre **1440, 1920, 2560 e 390 px**, cada qual em
**light e dark**, com fixture HTTP fechada e dados exclusivamente sintéticos:

- largura máxima e alinhamento do cabeçalho, ações, card e tabela;
- ambas as faixas com pelo menos 90% da largura do card;
- primeiro/último bloco e início/fim do eixo alinhados às extremidades;
- faixa cheia e faixa curta de quatro ciclos;
- tooltips no primeiro, intermediário e último bloco dentro dos limites;
- legenda/dica próximas e dentro do card;
- ausência de overflow horizontal da página e do painel de lote recusado;
- ausência de erros JavaScript, rotas inesperadas e escritas HTTP.

Validação executada sequencialmente, conforme o runbook:

| Verificação | Resultado |
| --- | --- |
| `pnpm --dir web lint` | passou |
| `pnpm --dir web typecheck` | passou |
| `pnpm --dir web test --maxWorkers=1 --pool=threads` | 296 testes / 44 arquivos passaram |
| `pnpm --dir web build` | passou; avisos de tamanho de chunks do Vite |
| `CI=true pnpm --dir web test:e2e` | **77 testes Chromium passaram**, incluindo os 8 novos |
| `git diff --check` | passou |

Não foram necessários testes backend: nenhuma implementação ou contrato backend
foi alterado. Logs locais: `D:/Dev/casa/f10e-{layout-red,layout-green,lint,type,unit,build,e2e}.log`.

## Comparações D2

Evidências fora do Git em:

`D:/Dev/casa/crmf/.tools/design/fidelidade/f10e/`

- **16 capturas**: `{092,098}-{1440,1920,2560,390}-{light,dark}.png`.
- **16 comparações lado a lado**:
  `comparacao-{092,098}-{1440,1920,2560,390}-{light,dark}.png`.
- Viewports das capturas: largura indicada no nome × 1069 px.
- D2 092/098 são usados no desktop; os equivalentes responsivos 102/106 são
  usados em 390 px. A referência fica à esquerda, a implementação à direita.
- Referências preservadas em escala e paleta originais, inclusive ao comparar
  com dark e com 1920/2560 px. Não há protótipo dark/wide fabricado ou recolorido.
  Por isso os dois lados podem ter larguras diferentes; ambos mantêm pixels nativos.
- Reprodução das capturas: definir `F10E_EVIDENCE_DIR` e executar
  `pnpm --dir web exec playwright test device-layout.spec.ts`.
- Montagem local: `D:/Dev/casa/f10e-compare.py`.

Diferenças intencionais: as faixas agora preenchem o card, diferentemente da
faixa curta desenhada no PNG original, conforme a correção pedida em F10E.
O rodapé agrupa legenda e dica responsivamente. Permanecem os controles
administrativos, identificador copiável, dados operacionais e semântica central
entregues anteriormente. A fixture mostra recusa por checksum e contagem de
linhas, sem inventar ETA, tentativas ou etapas que a central não comprovou.
