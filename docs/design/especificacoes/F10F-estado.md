# F10F — dispositivo em duas colunas

## Entrega

- Worktree: `D:/Dev/casa/crmf-f10f`.
- Branch: `sync/f10f-duas-colunas`.
- Base: `main` em `3d217a45f6fa5a1c06893211b03d303d33865b1a`.
- Referências: página original **079**, conteúdo de Sincronização **D2 092**,
  detalhe de lote **D2 098**; equivalentes mobile **091 / 102 / 106**.
- Escopo exclusivamente de apresentação QG e testes web. Nenhuma alteração de
  contrato/API, extração, política de histórico, backend ou telas do Dash.
- Sem push, merge, deploy, consulta ao ERP ou alteração de bancos persistentes.

## Implementação

A F10E havia introduzido `max-width: 1100px` e uma única coluna no detalhe inteiro,
interpretando a D2 como grade da página. A correção recupera a composição da 079:

- Grade `minmax(0, 2fr) minmax(0, 1fr)`, com 16 px de intervalo, ocupando toda a
  largura útil de `.qg-content`. Não há limite adicional em 1920 ou 2560 px,
  seguindo o conteúdo fluido do shell e das listagens do QG.
- Principal: Sincronização e, logo abaixo, Últimos lotes de vendas.
- Lateral: Origem no ERP, Máquina e Histórico da loja, nessa ordem. O histórico
  continua usando os registros atuais/antigos retornados pela API, ordenados do
  mais novo ao mais antigo, com período, situação e navegação existentes.
- Cabeçalho, identificador, selos e ações ficam acima da grade e utilizam a
  largura total, sem confinar as ações à coluna de Sincronização.
- Em larguras de viewport até 1000 px, uma coluna, principal antes da lateral.
  Em 390 px, a tabela mantém sua rolagem interna; a página não transborda.
- Conteúdo D2 preservado: progresso, erro quando fornecido, duas faixas, legenda,
  tooltips e Dados operacionais. Os oito indicadores continuam dentro do card;
  o E2E abre Dados operacionais e verifica duas linhas de quatro indicadores no
  desktop. No mobile, permanece a apresentação vertical responsiva existente.
- Origem no ERP mostra apenas filial e último acesso quando presentes. Tipo de
  banco e permissão de acesso não são fornecidos pelo contrato atual: as linhas
  foram removidas, inclusive o texto fixo “Somente leitura”. Não foi inferido
  MariaDB a partir do ERP, nem inventado dado para completar o protótipo.
- Máquina omite campos ausentes na apresentação compacta da lateral, inclusive
  no inventário expandido. Mantém dados reais fornecidos, aviso de disco baixo e
  expansão do inventário; as demais apresentações de hardware mantêm seu
  comportamento anterior.

`DeviceSyncPanel.tsx`, `DeviceSyncTracks.tsx`, `DeviceBatchPanel.tsx` e
`device-sync.css` não foram alterados. O painel continua com 440 px, ancorado à
borda direita no desktop, e 390 px/tela inteira no viewport mobile solicitado.

## Evidências e comparação visual

Artefatos locais, fora do Git:

`D:/Dev/casa/crmf/.tools/design/fidelidade/f10f/`

| Artefato | Quantidade / nomes |
| --- | --- |
| Capturas da página | 8: `092-{1440,1920,2560,390}-{light,dark}.png` |
| Capturas do painel | 8: `098-{1440,1920,2560,390}-{light,dark}.png` |
| Comparações da página | 8: `comparacao-pagina-{largura}-{tema}.png` |
| Comparações do painel | 8: `comparacao-painel-{largura}-{tema}.png` |
| Folhas para revisão | `revisao-092.png`, `revisao-098.png` |
| Montagem reproduzível | `compare.py` no mesmo diretório |

As comparações de página têm três imagens lado a lado: **079 + D2 092 + F10F**;
no mobile, **091 + D2 102 + F10F**. As de painel têm **D2 098 + F10F**, usando
**D2 106** em 390 px. As referências mantêm seus pixels/paletas originais: não
foram recoloridas para inventar dark, nem esticadas para inventar wide. As folhas
de revisão são miniaturas; as comparações preservam a escala nativa.

Viewport: largura indicada × 1069 px. Capturas da página usam `fullPage` para
incluir a lateral inteira e a ordem mobile; capturas do painel usam o viewport.
Dados operacionais ficam abertos nas capturas para evidenciar os oito campos.

Fixture HTTP fechada, exclusivamente sintética e **no formato do laboratório**:
versão **0.4.4**, histórico **em andamento** (7 de 12 meses, 62%), um lote de
histórico recusado por `checksum_mismatch`, dia posterior pendente e faixas de
40 registros. Não há acesso, cópia ou publicação de registros do laboratório.
A regressão H1 separada também exercita último erro retornado pela API,
validação estruturada e abertura do respectivo painel.

Revisão visual das oito combinações e das comparações: duas colunas no desktop,
sem área morta causada pelo antigo limite de 1100 px; lateral à direita; uma
coluna no celular; painel preservado. Diferenças deliberadas frente aos PNGs:
proporção 2:1 solicitada, faixas preenchendo o card, indicadores no expansível
existente, campos sem evidência omitidos, datas/nomes/quantidades sintéticos.
Não se fabricam ETA, tentativas ou eventos ausentes para imitar a D2.

Reprodução, a partir da worktree (Git Bash):

```sh
F10F_EVIDENCE_DIR=D:/Dev/casa/crmf/.tools/design/fidelidade/f10f \
  CI=true pnpm --dir web exec playwright test device-layout.spec.ts
python D:/Dev/casa/crmf/.tools/design/fidelidade/f10f/compare.py
```

## Regressões e validação

`web/e2e/device-layout.spec.ts` cobre as quatro larguras em light/dark:

- grade na largura útil total, cabeçalho/ações alinhados às duas colunas;
- lateral à direita, topo alinhado e proporção 2:1 no desktop;
- lateral depois dos lotes e mesma largura em 390 px;
- ordem dos três cards laterais;
- oito indicadores dentro de Sincronização, em quatro colunas no desktop;
- ambas as faixas com **≥ 90%** da largura do card, inclusive com apenas quatro
  ciclos, alinhamento de blocos/eixos e tooltips nas extremidades;
- painel com dimensões/ancoragem preservadas, sem overflow interno;
- ausência de overflow horizontal da página, erros JS, escritas ou rotas HTTP
  não autorizadas pela fixture.

Os testes antigos de instalação e recusa foram atualizados para não exigirem
mais o texto fixo de acesso nem a composição de uma coluna. Na revisão do teste
mobile, a medição vertical do card passou a ser refeita após foco/rolagem; o
seletor do tooltip passou a apontar para o bloco focado, sem confundi-lo com
outro tooltip aberto por hover. Nenhuma mudança de produto foi necessária para
esses dois ajustes de automação.

Validação sequencial conforme `docs/runbooks/local-development.md`:

| Comando | Resultado final |
| --- | --- |
| `pnpm --dir web lint` | passou |
| `pnpm --dir web typecheck` | passou |
| `pnpm --dir web test --maxWorkers=1 --pool=threads` | **297 testes / 44 arquivos passaram** |
| `pnpm --dir web build` | passou; aviso de tamanho de chunk do Vite |
| `CI=true pnpm --dir web test:e2e` | **85 testes Chromium passaram**, suíte completa, sem skips |
| `git diff --check` | passou |

A primeira execução completa expôs as asserções antigas e foi interrompida pelo
limite de tempo do comando combinado; a execução final acima foi repetida por
inteiro e terminou em 4,4 minutos. Lint/typecheck foram repetidos após os ajustes
finais de E2E. Logs locais: `D:/Dev/casa/f10f-{install,layout,lint,type,unit,build,e2e}.log`.
Nenhum teste backend foi necessário, pois não houve mudança backend/contratual.
