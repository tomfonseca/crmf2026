# T1 — Serena/LSP no Pi e retirada do graphify

Data: 2026-12-05 UTC (04/12 no horário local). Branch: `tooling/lsp-serena`.
Worktree: `D:\Dev\casa\crmf-t1`, criada de `main` em `b0a4dd0` e rebased sobre `c71d0d8` no ajuste de navegação registrado abaixo.

## Resultado — decisão de fechamento

**Serena não adotada no projeto: aumentou tokens em 2 de 2 medições**.

- Integração MCP e configuração Serena removidas do projeto; consultas com `rg` + leitura de trecho, sem grafos.
- Serena (uv tool) e gopls continuam instalados no PC, sem registro global da Serena no Pi.
- As seções de implantação e provas abaixo são registro histórico do experimento, não instruções de adoção. A ativação manual excepcional está no fechamento ao final.
- Skill/perfil ativos do graphify removidos. Históricos e metadados não executáveis foram preservados, conforme discriminado abaixo.
- **Economia de tokens não comprovada:** +83,9% no primeiro ensaio; **+56,4% na nova tarefa média de histórico**, após o ajuste de navegação. Não confundir funcionamento semântico com ganho de custo.
- Nenhuma alteração de aplicação, ERP/MariaDB, VPS ou credenciais. Sem push. Checkout principal e arquivos das outras worktrees não foram editados por esta tarefa.

## Documentação consultada e diferenças do prompt

Consultadas antes das respectivas instalações/configurações:

- Pi instalado: `README.md`, `docs/packages.md`, `docs/mcp.md`, `docs/security.md`, ajuda de CLI, sob `~/.pi/agent/install/releases/1.8.0/node_modules/@earendil-works/pi-coding-agent/`.
- [Instalação uv](https://docs.astral.sh/uv/getting-started/installation/); instalador oficial inspecionado antes de executar.
- [Instalação gopls](https://go.dev/gopls/) e [Go](https://go.dev/doc/install).
- Serena: documentação e configuração do código-fonte da tag **v2.1.0**, commit **`5e4f5cd173c7ff3eed37ee3f1de6c266b937c5dc`**, especialmente `docs/02-usage/{010_installation,020_running,050_configuration}.md`, contexto `ide`, template do projeto e adaptadores Go/TypeScript.
- [pi-mcp-extension](https://github.com/irahardianto/pi-mcp-extension): README atual; metadados npm dos três candidatos abaixo. Nenhum pacote de terceiros foi instalado nesta tarefa.

### Escolha da ponte

| Opção consultada | Versão publicada encontrada | Decisão |
| --- | --- | --- |
| MCP nativo do Pi instalado | 1.8.0 | **Escolhido:** stdio, configuração por projeto confiável, descoberta por codemode e controle de exposição já existem. |
| `pi-mcp-extension` | 1.16.8 | Implementa funções já disponíveis. Seu README pede desabilitar o MCP nativo no Pi 1.x; instalar adicionaria código/dependências e substituiria integração funcional. |
| `@bacnh85/pi-serena` | 0.10.1 | Não necessário; não houve falha do transporte nativo no Windows. |
| `pi-serena-mcp` | 0.1.0 | Mesmo motivo; evitado cliente específico adicional. |

A premissa “Pi não traz MCP” diverge da versão instalada. Seguiu-se a documentação atual, como autorizado pelo prompt. Não foi necessário executar `pi install`/`pi remove`, nem auditar fonte de pacote novo antes de instalá-lo, pois nenhum foi instalado. O `pi list` antes/depois contém somente os três pacotes preexistentes: `@devkade/pi-plan`, `@spences10/pi-skills`, `pi-rtk-optimizer`.

Outras diferenças da versão atual da Serena:

- O template usa **`language_servers: [go, typescript]`**, não a antiga chave `languages`.
- `ide` é o contexto genérico para agentes com leitura/edição/shell próprios e restringe a sessão a um projeto. `agent` não é a opção equivalente; `codex` também remove duplicações, mas não é necessário identificar Pi como Codex.
- `--project-from-cwd` reconhece `.git` como arquivo de worktree; evita caminho absoluto fixo.
- A documentação recomenda instalação persistente de `serena-agent`, mas ainda documenta `uvx`. Usamos `uvx -p 3.13 --from git+https://github.com/oraios/serena@<commit>` com **commit imutável**, cacheado na preparação, conforme a exigência de pin do prompt.
- O adaptador TypeScript instala automaticamente `typescript` e `typescript-language-server`; nenhuma instalação npm global adicional.
- Dashboard e abertura do navegador são opções distintas: ambas foram desligadas, junto com a janela GUI de logs. `--agent-interface tools` mantém as operações individuais, em vez do REPL introduzido em v2.

## Inventário e remoção do graphify

O inventário foi mostrado na sessão **antes** da remoção. A busca cobriu nomes de arquivos/diretórios e referências nas configurações, skills, commands/agents/hooks quando existentes, extensões/prompts, instruções e registros MCP dos escopos solicitados.

### Removido no perfil do usuário

1. `C:\Users\tomfo\.pi\agent\skills\graphify\` inteiro:
   - `SKILL.md`, `SKILL.md.bak`, `.graphify_version`;
   - `references/{add-watch,exports,extraction-spec,github-and-merge,hooks,query,transcribe,update}.md`.
2. `C:\Users\tomfo\.pi\agent\my-pi-settings.json`: removido `graphify@pi-native` de `packages.skills.profiles.default.include`; demais propriedades preservadas.

### Ausência de instalação/configuração ativa

- `~/.claude/`, `~/.codex/`, `~/.agents/`: nenhuma skill, hook, comando, instrução ou configuração MCP ativa do graphify encontrada. Também conferidos `~/.claude.json`, `~/.claude/{settings.json,CLAUDE.md}` e `~/.codex/{config.toml,AGENTS.md}`. Os arquivos opcionais ausentes não foram criados.
- O CLI `claude` não está no PATH desta sessão: `claude mcp list` não pôde ser executado. Os registros locais user/project em `.claude.json` e arquivos MCP/configuração dos repositórios foram pesquisados diretamente; nenhum registro graphify encontrado. Não se presume verificação de contas/instalações inacessíveis.
- Pi: nenhum pacote graphify no `pi list`; nenhum servidor graphify em `~/.pi/agent/mcp.json`, extensões, settings ou `.pi/` dos repositórios.
- `pip`/`pipx` não estavam no PATH. Verificação equivalente com `uv pip show --python <interpretador> graphifyy graphify` nos ambientes Python 3.11.16 gerenciado por uv e `.../uv/tools/versions/serena-agent/Scripts/python.exe`: **pacotes não encontrados**. `uv tool list --show-paths`: somente `serena-agent v2.1.0` preexistente; nenhum graphify. `pipx list` indisponível, não reportado como executado.
- Repo principal, worktree T1 e diretórios irmãos `crmf-*`: nenhum `graphify-out/`, `.graphify*`, hook ativo, entrada de ignore ou instrução operacional a remover. Não foram modificadas worktrees de outras sessões.
- Rebusca após remoção: nenhum caminho `*graphify*` nas áreas de instalação/configuração examinadas; nenhuma referência nos arquivos operacionais/skills/extensions pesquisados. `AGENTS.md` e `.gitignore` da T1 não contêm menção ao graphify.

### Referências deliberadamente preservadas

- Relatórios `E02-estado.md`, `E04-estado.md`, `F2-estado.md`, `E11-relatorio.md` e suas cópias nas worktrees; não foram reescritos.
- Prompt `docs/design/especificacoes/prompts/P-T1-lsp-serena.md`, presente como arquivo não versionado no checkout principal, e este inventário.
- Logs históricos `~/.codex/.sandbox/sandbox.2026-11-{27,29}.log`, transcrições/caches históricos de sessões e um texto de catálogo externo em `~/.claude/plugins/plugin-directory-cache-v2.json`: anúncio de **outro** projeto, `graph-query-mcp`, cuja descrição cita graphify. Não é instalação nem registro MCP do graphify; não se apagou plugin alheio ou histórico do usuário por coincidência textual.

Assim, “remoção total” refere-se à instalação e instruções **ativas** encontradas. Não significa apagar toda ocorrência da palavra em dados históricos ou catálogos de terceiros.

## Versões e mudanças locais

| Componente | Estado verificado |
| --- | --- |
| Pi | 1.8.0 preexistente, MCP nativo |
| Node.js | v24.16.0 preexistente |
| uv/uvx | 0.13.13, instalados por instalador oficial em `~/.local/bin/` |
| Go | go1.27.4 windows/amd64, runtime existente copiado de `.tools/go` para `~/.local/share/go` para não depender do checkout principal |
| gopls | v0.24.0, instalado com `go install golang.org/x/tools/gopls@latest`, em `~/go/bin/` |
| Serena em execução | v2.1.0, commit fixo acima, via uvx |
| Python da Serena fixada | 3.13.18, gerenciado por uv |
| TypeScript | 5.9.3, instalação gerenciada pela Serena |
| typescript-language-server | 5.1.3, instalação gerenciada pela Serena |

Os dois pacotes TS foram conferidos pelos `package.json` reais em `~/.serena/language_servers/static/TypeScriptLanguageServer/ts-lsp/node_modules/`.

PATH **do usuário**, preservando demais entradas: adicionados `~/.local/bin`, `~/go/bin`, `~/.local/share/go/bin`. Os processos das provas herdaram essas três entradas; `go env GOROOT` apontou para o runtime global copiado. Processos/terminais já abertos não recebem retroativamente esse PATH. Somente `D:\Dev\casa\crmf-t1` foi acrescentado a `~/.pi/agent/trust.json`; nenhum trust amplo para outras worktrees.

Estado/cache local esperado: `~/.serena/`, cache uv e `.serena/cache/` da worktree. Nada disso foi versionado. O `serena-agent` já listado em `uv tool list` não foi removido ou substituído; a configuração versionada não o usa sem pin.

## Arquivos da configuração experimental — removida no fechamento

| Arquivo | Mudança |
| --- | --- |
| `.pi/mcp.json` | Stdio por uvx fixado, `cwd: "."`, projeto pelo cwd, LSP, interface tools, dashboard/browser/GUI desligados, exposição padrão hidden com allowlist explícita de sete ferramentas codemode, timeout 180 s. Sem credenciais ou caminho de usuário. |
| `.serena/project.yml` | Go + TypeScript; ignores requeridos; somente sete operações por símbolo, incluindo as três de navegação e quatro de edição/rename. |
| `.gitignore` | Ignora estado local inteiro de `.serena/`, exceto `project.yml`. |
| `AGENTS.md` | Seção curta: Serena para referências entre arquivos, visão geral de arquivo grande e refatoração; consultas pontuais com `rg` e leitura de trecho, sem grafos e com fallback documentado. |
| `docs/design/especificacoes/T1-estado.md` | Este relatório. |

## Provas

### Conexão e isolamento

- `pi mcp list --json`, executado na T1 **depois de conceder trust só à T1**: `serena`, scope `project`, `state: connected`, sete ferramentas, `errors: []`.
- Antes do trust persistente, esse comando avisou corretamente que ignorava `.pi/mcp.json`. As sessões de prova/benchmark usaram `--approve`, que é explícito e vale só para a execução. Abrir sessão nova sem trust não basta.
- Sessão nova não interativa do Pi executou chamadas MCP reais. `/mcp` também foi invocado em print mode; não houve saída de status nesse modo. Não se declara inspeção visual do TUI; a evidência de conexão é a CLI e as chamadas reais abaixo.
- A mesma função `serena.cli.find_project_root` utilizada por `--project-from-cwd` foi executada, somente leitura, a partir de cada uma das **11 worktrees registradas**; todas resolveram para si próprias. O log do servidor das provas registra `D:\Dev\casa\crmf-t1` como projeto ativo. Não foram inicializados servidores que escrevessem `.serena/` nas worktrees alheias.

### Símbolos solicitados

Sessão Pi nova `01a243b6-ebef-7757-a2a8-b2f3b3f0c500`, modelo `openai/gpt-6.1-sol`, instruída a trabalhar somente em leitura; nenhuma edição executada:

| Prova | Resultado retornado pela Serena |
| --- | --- |
| `find_symbol NewReceivedSalesReader` | `internal/server/app/received_sales.go:32–34` |
| Referências do construtor | `cmd/server/main.go:215`, dentro de `run` |
| `find_symbol applyReceivedStore` | `internal/server/app/received_metrics.go:10–31` |
| Referências de `applyReceivedStore` | `internal/server/app/dashboard.go:171` e `received_metrics_test.go:11,26` |
| Componente TS do Dash | `App`, `web/apps/dash/src/App.tsx:56–59` |

As primeiras consultas amplas/paralelas atingiram timeout; a Serena serializa trabalho e a descoberta fria do gopls carregou contextos adicionais, inclusive Darwin e módulo local de deploy. Consultas delimitadas por arquivo/diretório, repetidas individualmente, concluíram. Isso não significou acessar VPS: o módulo é código local. Evitar iniciar várias buscas globais em paralelo na primeira utilização.

### Indexação e configuração

- Comando: `uvx -p 3.13 --from git+https://github.com/oraios/serena@5e4f5cd173c7ff3eed37ee3f1de6c266b937c5dc serena project index` na raiz T1.
- Primeira tentativa interrompida pelo limite de 300 s do executor, durante preparação do runtime Go global; a cópia inicial também havia excedido limite e foi concluída via robocopy antes da repetição.
- Primeira indexação **concluída**: **8 min 31 s** de progresso, **869 arquivos (Go 711, TypeScript 158)**, mais aproximadamente 8 s de encerramento. Não é benchmark frio puro: a tentativa anterior deixou cache parcial e havia provas simultâneas.
- Encerramento mostrou timeout ao parar os dois language servers e fallback de término forçado pela própria Serena no Windows, após imprimir a conclusão. As chamadas posteriores conectaram e passaram.
- Smoke test com `Project.load(...).is_ignored_path(..., is_file=True)` confirmou os ignores de `node_modules`, `web/**/dist`, `dist`, `bin`, `.tools`, `experiments` e cache; confirmou inclusão dos dois fontes de prova e de `project.yml`.
- A CLI `project is_ignored_path` inicialmente retornou “IS NOT” para caminhos fictícios: nessa versão, o método sem `is_file` ignora a verificação quando o caminho **não existe**. O smoke usa explicitamente `is_file=True`; não se alterou código da Serena nem se deixou arquivo de teste no repo.
- `git check-ignore` confirmou cache/memórias ignorados e configuração compartilhada não ignorada. `git diff --check` passou.
- Não houve mudanças QG/Dash de aplicação; testes frontend/Chromium não se aplicam a esta alteração de tooling. Não foram executados serviços nem consultas ERP.

## Comparação de tokens — ensaio inicial, antes do ajuste final

Pergunta idêntica, sem dicas adicionais:

> onde e como o Dash decide entre o leitor de lote recebido e o DashboardSnapshot?

Duas sessões novas na mesma T1 e mesma base, modelo `openai/gpt-6.1-sol`, thinking `low`. Mesmas ferramentas `read,bash,codemode,mcp__serena__*`, mesmos arquivos de contexto, skills desativadas e somente extensões nativas MCP/codemode explicitamente carregadas, para não introduzir viés dos pacotes locais. A sessão sem Serena acrescentou somente `--no-mcp`. As ferramentas nativas `edit`/`write` não foram habilitadas; a allowlist MCP inclui também edição por símbolo, mas nenhuma operação de edição foi chamada. A instrução de fallback foi exercitada na sessão sem Serena.

| Medida do Pi | Sem Serena | Com Serena |
| --- | ---: | ---: |
| Chamadas ao modelo | 5 | 7 |
| Entrada, incluindo cache read/write | 24.056 | 44.585 |
| Saída | 827 | 1.168 |
| **Total de tokens** | **24.883** | **45.753** |
| Custo informado pelo Pi (USD, estimativa do catálogo) | 0,0292249 | 0,0486720 |
| Tempo de sessão | 21,299 s | 133,251 s |

Soma de `usage` de mensagens assistant completas no JSONL do Pi, **não estimativa por caracteres**. Na ausência de painel TUI, esses são os números nativos registrados pelo Pi. Detalhe auditável dos contadores: sem Serena `input=15, cacheRead=16324, cacheWrite=7717, output=827`; com Serena `input=21, cacheRead=31025, cacheWrite=13539, output=1168`.

- Sem Serena: sessão `01a243bc-acbc-726f-bc36-47a3b6945f18`, 01:06:08.192Z–01:06:29.491Z.
- Com Serena: sessão `01a243bc-ae4b-7786-8cd2-903553ffaf57`, 01:06:08.588Z–01:08:21.839Z.
- Ambas acertaram o ponto principal: reader habilitado toma o ramo exclusivo; ausência/erro do lote não provoca fallback ao snapshot. A resposta com Serena trouxe mais detalhes, portanto comprimentos de saída não são idênticos.
- **Resultado: +20.870 tokens / +83,9%, não redução.** Descoberta de schemas, busca ampla de `DashboardSnapshot`, corpo grande de `Dashboard.Read` e mais rodadas ampliaram contexto. Uma amostra, sem seed determinística, com indexação simultânea: não permite concluir efeito geral de latência/custo. Não houve repetição selecionada para substituir o resultado desfavorável deste ensaio inicial; a nova tarefa pedida pelo usuário está registrada separadamente abaixo.

Comando reproduzível (PowerShell; omitir apenas `--no-mcp` para o caso com Serena e usar outro caminho de sessão):

```powershell
pi --approve --no-extensions --extension builtin:mcp --extension builtin:codemode `
  --no-skills --no-mcp --tools 'read,bash,codemode,mcp__serena__*' `
  --model openai/gpt-6.1-sol --thinking low --mode json `
  --session "$env:TEMP\t1-sem-serena-nova.jsonl" --print `
  'onde e como o Dash decide entre o leitor de lote recebido e o DashboardSnapshot?'
```

Artefatos brutos **locais, não versionados** em `%TEMP%`: `crmf-t1-{with,without}-final.jsonl`, `crmf-t1-proof-symbols.jsonl`, `crmf-t1-mcp-trusted.json`, `crmf-t1-index-retry.log`, `crmf-t1-config-smoke.{py,txt}`, `crmf-t1-worktree-detection.txt`. Mantidos para auditoria local; não publicar transcrições sem revisão. Tentativas inválidas de CLI/Git Bash foram descartadas do benchmark: `/mcp` sofreu conversão MSYS de caminho e `pi -a mcp list` foi interpretado como prompt, não subcomando. O comando correto é `pi mcp list`; no Git Bash, `MSYS2_ARG_CONV_EXCL='/mcp'` evita converter o slash command.

## Ajuste de navegação anterior ao fechamento — histórico Go/web

Revisão de 2026-12-05 UTC, após o primeiro ensaio acima:

- Rebase de `tooling/lsp-serena` sobre **`c71d0d86e79a1d070ab8c29b40fffd5abad451b2`** (main solicitada), sem conflitos. `git merge-base --is-ancestor c71d0d8 HEAD` passou. O commit inicial da T1 foi reescrito como `3207047`; o hash anterior `abc6e59` não é mais a ponta da branch.
- `AGENTS.md`: removida a regra universal “Serena primeiro”. Serena para referências de símbolo entre arquivos, visão geral de arquivo grande e refatoração por símbolo; consultas pontuais com `rg` + `read` de trecho. Sem grafos; fallback documentado preservado.
- `.pi/mcp.json`: **`exposure: hidden` por padrão**, com `toolExposure: codemode` apenas para `find_symbol`, `find_referencing_symbols`, `get_symbols_overview`, `replace_symbol_body`, `insert_after_symbol`, `insert_before_symbol` e `rename_symbol`. Ferramentas adicionais, inclusive futuras, ficam inacessíveis à descoberta/chamada pelo default hidden.
- A allowlist explícita do Pi complementa `fixed_tools` da Serena, que já anunciava somente sete ferramentas no ensaio inicial. Portanto **não houve redução de sete para um número menor**; o ganho desta mudança é tornar o bloqueio do restante explícito também no cliente.
- `pi mcp list --json`: Serena conectada, escopo project, exatamente as sete operações com override codemode, nenhum erro. Assert local confirmou a igualdade exata da allowlist e o default hidden. Sessão nova descobriu/chamou uma dessas ferramentas com sucesso.
- Detecção por cwd revalidada, somente leitura, nas **12 worktrees agora registradas**, incluindo `crmf-r1-1`; todas resolveram para si mesmas. Nenhuma alteração nas outras worktrees.
- Nenhuma instalação nova, alteração de aplicação/ERP ou push. `git diff --check` passou; testes frontend não se aplicam ao ajuste de instruções/configuração.

### Nova medição — tarefa média real

Prompt **exato**, sem instruções adicionais ou dicas de símbolos:

> liste todos os lugares que calculam o início do histórico (Go e web) e o que cada um faz

Duas sessões novas **sequenciais**, na mesma worktree já rebased e com os mesmos arquivos de contexto/configuração. Modelo `openai/gpt-6.1-sol`, thinking `low`, `--approve --no-extensions --extension builtin:mcp --extension builtin:codemode --no-skills --tools 'read,bash,codemode,mcp__serena__*' --mode json`. A sessão sem Serena acrescentou **somente `--no-mcp`**; caminhos de sessão/saída distintos. Não foram usados `--continue` ou histórico de conversa anterior.

As sessões terminaram antes de editar este relatório. Não havia indexação CLI simultânea. Caches locais anteriores foram mantidos; a instância LSP da sessão com Serena iniciou naquele processo e carregou o projeto atualizado pelo rebase. Não é uma comparação com cache zerado, nem com LSP permanentemente aquecido. As ferramentas de edição MCP estavam permitidas pela configuração final, mas nenhuma edição foi chamada.

| Medida registrada pelo Pi | Sem Serena | Com Serena |
| --- | ---: | ---: |
| Chamadas ao modelo | 7 | 9 |
| Entrada, incluindo cache read/write | 86.514 | 135.954 |
| Saída | 1.765 | 2.082 |
| **Total de tokens** | **88.279** | **138.036** |
| Custo informado pelo Pi (USD, estimativa do catálogo) | 0,0782197 | 0,1000251 |
| Tempo de sessão | 55,578 s | 91,051 s |

Contagem: soma de `usage` das mensagens assistant completas do JSONL, sem contar eventos de streaming em duplicidade. Contadores brutos:

- Sem Serena: `input=21, cacheRead=64877, cacheWrite=21616, output=1765, totalTokens=88279`.
- Com Serena: `input=27, cacheRead=108611, cacheWrite=27316, output=2082, totalTokens=138036`.
- Sem Serena: sessão **`01a243d7-4b2d-7061-bd24-b32986d41e22`**, 01:35:12.686Z–01:36:08.264Z.
- Com Serena: sessão **`01a243d8-94fd-717b-82c7-070e8562c796`**, 01:36:37.119Z–01:38:08.170Z.

**Resultado: +49.757 tokens / +56,4% com Serena**; custo informado aproximadamente **27,9% maior**. Este segundo ensaio também **não comprovou economia**. Não se deve comparar diretamente seus totais com o ensaio inicial: mudaram tarefa, base de código e regra de navegação.

### Cobertura e limitações da tarefa

Ambas as respostas identificaram:

- `internal/server/app/device_policy.go:93` / `historyFrom`: dia 1 do mês de N meses atrás em São Paulo; usado pela política do dispositivo e evidência cold.
- `internal/server/app/dashboard.go:112` / `historyStart`: preserva o dia, com clamp ao fim do mês, no fuso da loja; aplicado no corte do Dash.
- A divergência real: 20/07/2026 menos seis meses resulta em **01/01/2026** na política e **20/01/2026** no Dash. A tarefa apenas a inventariou; não alterou essa regra.
- Consumidores/aplicação em `DevicePolicy`, `device_cold.go`, `Dashboard.Read`, `deviceauth/operational.go`, `rawreceive/delta_policy.go` e ajustes do limite recebido em `internal/agent/history/runner.go` (`Next` e `Progress`).
- Na web, `monthRange` e seleção anual montam períodos; HQ edita/exibe `history_months`, mas não calcula uma terceira data inicial do histórico contratado.

A resposta com Serena também detalhou `firstRange` e `currentMonth` em `LiveDashboard.tsx`; a resposta sem Serena mencionou a variante de mês em `demo/data.ts`. Portanto as saídas não têm escopo/comprimento perfeitamente idênticos, e não se declara prova automática de exaustividade de todos os auxiliares de período/fixtures.

A sessão com Serena fez **uma descoberta `searchTools` e uma chamada MCP `find_symbol(historyFrom)`**, bem-sucedida; não utilizou `find_referencing_symbols` nem `get_symbols_overview`. O resto da inspeção foi `rg` e leituras de trechos. O log LSP registra aproximadamente **40,6 s** para essa chamada no primeiro carregamento do projeto. Buscas textuais repetidas/volumosas e duas rodadas adicionais aumentaram principalmente o contexto cacheado. A disponibilidade da ferramenta, sozinha, não garante a estratégia de navegação mais econômica; não se forçou uma estratégia nem se selecionou outra rodada mais favorável. Uma amostra por condição não estabelece efeito geral nem isola a contribuição causal de cada ajuste.

### Reprodução e artefatos locais

PowerShell; executar novamente com outro arquivo de sessão e **remover apenas `--no-mcp`** para a condição com Serena:

```powershell
pi --approve --no-extensions --extension builtin:mcp --extension builtin:codemode `
  --no-skills --no-mcp --tools 'read,bash,codemode,mcp__serena__*' `
  --model openai/gpt-6.1-sol --thinking low --mode json `
  --session "$env:TEMP\t1-historico-sem-serena-nova.jsonl" --print `
  'liste todos os lugares que calculam o início do histórico (Go e web) e o que cada um faz'
```

Artefatos não versionados em `%TEMP%`: `crmf-t1-history-{with,without}.jsonl` (sessões), `.json` (eventos) e `.err`; `crmf-t1-final-adjust-mcp.json` (conexão/exposição) e `crmf-t1-final-adjust-worktrees.txt` (cwd). Todos os números acima vieram dessas duas sessões concluídas. As buscas de conferência da sessão principal não entram na medição.

## Fechamento — Serena fora do projeto

**Serena não adotada no projeto: aumentou tokens em 2 de 2 medições**.

| Ensaio preservado | Sem Serena | Com Serena | Variação |
| --- | ---: | ---: | ---: |
| Escolha de reader no Dash | 24.883 | 45.753 | +83,9% |
| Início do histórico em Go/web | 88.279 | 138.036 | +56,4% |

A decisão é de adoção neste projeto, baseada nos dois ensaios registrados; não uma afirmação universal sobre a ferramenta. Metodologia, IDs, custos, limitações e resultados originais acima foram mantidos.

### Estado final do repositório e do PC

- Branch `tooling/lsp-serena`, ainda descendente de `c71d0d8`; novo commit de fechamento, sem rebase adicional e sem push.
- Removidos `.pi/mcp.json`, todo o diretório `.serena/` desta worktree (incluindo caches/memórias locais do experimento) e o bloco Serena do `.gitignore`. Não foi criada outra configuração automática em substituição.
- `AGENTS.md`: apenas **“Consultas com `rg` + leitura de trecho; não gerar grafo do repo.”** para navegação, preservando as referências do projeto.
- Mantidos no PC: **`serena-agent v2.1.0`** em `uv tool list --show-paths` e **`gopls v0.24.0`** em `~/go/bin/`. Nenhum uninstall executado; uv, Go, caches globais e PATH também preservados.
- `~/.pi/agent/mcp.json`, `settings.json`, `my-pi-settings.json` e extensões globais inspecionados: **nenhum registro da Serena**. Não era necessário removê-lo do escopo global, pois nunca havia sido adicionado. Mantido o MCP alheio `atlassian-rovo`; nenhum outro serviço foi desconfigurado.
- Nova execução de `pi mcp list --json` na T1: somente `atlassian-rovo` global, conectado, sem erros; nenhuma Serena. `pi list` continua com os três pacotes preexistentes, nenhum cliente/extension Serena.
- Conferidas as **12 worktrees registradas**: nenhuma contém `.pi/mcp.json` neste fechamento. Só a T1 foi alterada. Após integrar o fechamento, não há passo de ativação a realizar nas outras worktrees.
- Sessões novas não carregam Serena por padrão. Sessões antigas que já a tivessem carregado devem ser encerradas ou usar `/reload`; remover o arquivo não altera retroativamente uma sessão viva. A entrada de trust da T1, sozinha, não instala nem registra MCP.
- `git diff --check` e asserts de ausência da configuração/diretório/instruções Serena passaram. Nenhuma alteração de código da aplicação, ERP, VPS ou segredos; testes frontend não se aplicam.

Artefato de verificação local: `%TEMP%\crmf-t1-closed-mcp.json`, não versionado. As referências anteriores a arquivos compartilhados, conexão automática e provas dizem respeito **somente ao experimento removido**, não ao estado final.

### Ativação manual excepcional — somente para refatoração grande

**Não executar como parte do fechamento.** A integração só deve voltar mediante decisão explícita para uma tarefa concreta, preferencialmente numa worktree descartável própria. A instalação uv tool não é um registro MCP e não inicia Serena sozinha.

Receita opt-in local, baseada na ajuda atual de `pi mcp add/remove` e no comando fixado já testado. Usa `--local` para **nunca** registrar globalmente. Não versionar os arquivos temporários; não executar esta receita onde já houver configuração/estado local a preservar.

PowerShell, na raiz da worktree escolhida:

```powershell
if ((Test-Path .pi/mcp.json) -or (Test-Path .serena)) {
  throw "Use uma worktree sem configuração MCP/estado Serena preexistentes."
}
$env:Path = "$env:USERPROFILE\.local\bin;$env:USERPROFILE\go\bin;$env:USERPROFILE\.local\share\go\bin;$env:Path"
New-Item -ItemType Directory .serena | Out-Null
@'
project_name: crmf-manual
language_backend: LSP
agent_interface: tools
language_servers: [go, typescript]
ignore_all_files_in_gitignore: true
ignored_paths: ["**/node_modules/**", "web/**/dist/**", "dist/**", "bin/**", ".tools/**", "experiments/**"]
fixed_tools:
  - find_symbol
  - find_referencing_symbols
  - get_symbols_overview
  - replace_symbol_body
  - insert_after_symbol
  - insert_before_symbol
  - rename_symbol
'@ | Set-Content -Encoding utf8 .serena/project.yml

pi mcp add serena-manual --local --exposure codemode -- uvx -p 3.13 `
  --from git+https://github.com/oraios/serena@5e4f5cd173c7ff3eed37ee3f1de6c266b937c5dc `
  serena start-mcp-server --context ide --project-from-cwd `
  --language-backend LSP --agent-interface tools `
  --enable-web-dashboard false --open-web-dashboard false --enable-gui-log-window false
pi --approve
```

A instância é stdio, limitada à worktree pelo cwd, com sete ferramentas por símbolo e dashboard/browser desligados. O pin é o mesmo commit v2.1.0 dos ensaios; não depende de atualizar a instalação uv tool existente. Dentro dessa sessão, `/mcp` permite conferir a conexão. A inicialização LSP a frio pode ser lenta; não se recomenda para consultas pontuais.

**Ao terminar, sair do Pi e remover o opt-in local**:

```powershell
pi mcp remove serena-manual --local
# Só remover o arquivo se não houver outro servidor adicionado durante a tarefa.
if (Test-Path .pi/mcp.json) {
  $config = Get-Content -Raw .pi/mcp.json | ConvertFrom-Json
  if (-not $config.mcpServers -or @($config.mcpServers.PSObject.Properties).Count -eq 0) {
    Remove-Item -LiteralPath .pi/mcp.json
  }
}
# Exclusivamente o estado criado por esta receita, não dados locais preexistentes.
Remove-Item -LiteralPath .serena -Recurse -Force
pi mcp list
git status --short
```

Conferir ausência de `serena-manual` antes de abrir outra sessão. Não executar `pi mcp add` sem `--local`, não colocar Serena em `~/.pi/agent/mcp.json` e não incluir o opt-in em commit. Os comandos de ativação acima foram **documentados, não executados** no fechamento.
