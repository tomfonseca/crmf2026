# F2 — Reparos implementados; aceite Docker bloqueado

## Identificação e limites

- Worktree `D:\Dev\casa\crmf-f2`, ramo `sync/f2-reparos-base`, base `86b0ea2`.
- Sessão Pi `01a23d8f-00d6-72b8-8e98-4391a4a7874a`, OpenAI, modelo informado pelo harness: `gpt-6.1-sol`.
- Cinco commits locais, um por item, sem push. Sem alterações em outros worktrees, ERP, serviços, credenciais, migrações, MSI ou autorização/fixture da F1.
- Única alteração em fonte de produção: equivalência booleana solicitada no item 2. Nenhuma mudança de comportamento de produção.

## 1. Referências de imagem — implementado, execução bloqueada

- `tests/integration/{sales-ingestion,agent-portable}.sh`: substituído o ID local pela referência de registro `postgres@sha256:cd0e9518bda5f2ea667ff84d22795d089720c883f288e215d97ce57437e8ef37`, fornecida pela spec como postgres:16-bookworm / PostgreSQL 16.16.
- Pull automático permitido; preservados rede none, rootfs read-only, UID/GID, capabilities, tmpfs, recursos e mounts.
- Documentação atualizada em `docs/implementation/prototype-sales-ingestion.md` e nota no registro histórico `E03-estado.md`, sem apagar evidências antigas.
- Executado `GO_BIN='D:/Dev/casa/crmf/.tools/go/bin/go.exe' bash tests/integration/sales-ingestion.sh`: compilou as três suítes Linux; falhou na chamada Docker.
- Executado o comando equivalente para `agent-portable.sh`: antes do item 5 falhou em `./cmd/updater`; depois compilou as nove suítes e falhou apenas na chamada Docker.
- `docker info` e os scripts: pipe `//./pipe/docker_engine` inexistente, daemon indisponível. Não houve pull nem execução em contêiner; recuperabilidade do manifesto não foi verificada nesta sessão. Não foi iniciado/reiniciado serviço para contornar o bloqueio.
- A execução completa, inclusive contagem de falhas preexistentes de reception, permanece pendente. As 11 falhas citadas na spec não foram revalidadas nem alteradas.

## 2. QF1001 — concluído

- `internal/agent/privatefs/parent_lease_windows.go`: De Morgan na checagem do proprietário; mantidos short-circuit de owner nil e proteção de installer nil.
- `python scripts/tasks.py lint-backend`: passou no Windows, zero issues, verificação SQL e Terraform fmt incluídos.
- `GOOS=linux python scripts/tasks.py lint-backend`: passou, zero issues, mesmas verificações adicionais.
- Primeira tentativa Linux tentou executar um linter ELF via `go run` no Windows. Resolvido instalando o próprio linter nativo fixado por tasks.py: `GOBIN='D:/Dev/casa/crmf-f2/.tools/bin' go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0`, copiando `golangci-lint.exe` para `golangci-lint-v2.15.0.exe` no mesmo diretório ignorado. A tentativa anterior de `go build ...@versão` também falhou; não se alterou o runner por isso.

## 3. Teste SCM — correção restrita ao teste, concluída

- `cmd/agent/service_fixture_windows_test.go`: limpeza registrada após a fixture e antes da goroutine; fecha requests e aguarda encerramento antes de TempDir/TLS serem removidos, mesmo após Fatal. Canal de término separado do resultado evita consumir o resultado na limpeza.
- Prontidão passou de 8s para 60s (produção já permite 30s para abrir estado e 25s para presença inicial); encerramento prematuro informa o código. A asserção de cancelamento HTTP continua com 5s.
- Antes da mudança: `go test ./cmd/agent -run TestSCMStopCancels -count=20` passou isolado e junto de `go test ./...`. Portanto, o atraso original não foi reproduzido e sua causa exata não é afirmada como comprovada.
- Evidência de defeito no teste: injeção temporária de Fatal após alcançar a requisição bloqueada, com Stop de segurança atrasado 5s. Sem registrar a limpeza, houve também `TempDir RemoveAll cleanup: unlinkat`; com a limpeza, somente a asserção intencional falhou. Injeção e desativação temporária da limpeza removidas antes da validação final.
- Depois: 20 repetições isoladas passaram; outras 20 junto de `python scripts/tasks.py test-backend` passaram; 20 junto de `go test ./... -count=1` e test-web também passaram (última execução: 28,894s para as 20).
- Não foi observada corrida de produção; nenhum código de serviço foi alterado. Se o problema voltar, investigar o atraso de startup separadamente, sem inferir que a ausência de falha prova ausência de corrida.

## 4. Web — concluído

- `web/vitest.config.ts`: um worker por padrão, preservando overrides explícitos CLI e `VITEST_MAX_WORKERS`.
- `web/apps/{dash/src/LiveDashboard,hq/src/Devices}.test.tsx`: somente as duas consultas iniciais que falharam receberam espera de 3s em vez de 1s. Sem alterar timeout global, desativar teste ou mudar assertions.
- Baseline `python scripts/tasks.py test-web`: 2 falhas / 214 passes com workers padrão. Dois workers sob carga de lint/compilação ainda falharam iniciando dois forks. Um worker passou isolado; sob carga forte ainda houve uma falha na consulta inicial do dashboard antes do ajuste localizado de espera.
- Validação final `python scripts/tasks.py test-web`: 36 arquivos / 216 testes passaram, em 75,68s, simultaneamente com `go test ./... -count=1` e as 20 repetições SCM.
- `python scripts/tasks.py lint-web`: passou após as mudanças finais (oxlint, Prettier e TypeScript).
- Risco residual: um worker reduz paralelismo em máquinas maiores; quem precisar pode sobrescrever explicitamente. Não foi prometida imunidade a carga arbitrária do host.

## 5. Pacotes removidos — implementado, execução bloqueada

- Conferido `ls cmd internal/agent`. Em `tests/integration/agent-portable.sh`, removidos somente updater, release e update, todos ausentes. Mantidos os nove pacotes existentes; comentário não anuncia mais updater.
- Checagem dos nove caminhos via pathlib: todos existem. `bash -n tests/integration/sales-ingestion.sh tests/integration/agent-portable.sh`: passou.
- Executado script inteiro desde o começo: compilação Linux concluída, execução das suítes bloqueada pelo daemon Docker, conforme item 1. Não se declarou compilação como execução de testes.

## Validações gerais e continuação

- `pnpm --dir web install --frozen-lockfile`: passou; Go 1.27.4 windows/amd64, pnpm 10.29.3, Python 3.14.2 disponíveis. PATH com Go local autorizado e Git Bash antes do WSL.
- `python scripts/tasks.py test-backend`: passou, todos os pacotes Go e 72 testes Python (23 skips opt-in preexistentes). Também `go test ./... -count=1` passou sem cache, em paralelo com SCM 20x e web.
- `git diff --check`: passou. Logs locais ignorados em `.tools/f2-logs/`; binários Linux e linter nativo também apenas em `.tools/`.
- Sem mudança SQL/OpenAPI; geração não aplicável. Nenhum acesso a dados ERP foi necessário.
- Falta somente reexecutar os dois scripts com um daemon Docker disponível e acesso à imagem, preservando todas as restrições. Não usar o alvo genérico integration nem iniciar Compose/ERP para isso. Registrar o resultado de reception sem incorporar a correção da F1 neste ramo.

## Leituras adicionais para diagnóstico seguro

Além do prompt P-F2 e dos arquivos-alvo nele indicados: `AGENTS.md`, `GLOSSARY.md`, `README.md`, `docs/runbooks/local-development.md`, `scripts/tasks.py`, `cmd/agent/service_windows.go`, `cmd/agent/service_cycles.go`, `web/package.json`, `web/test/setup.ts`, `web/apps/dash/src/LiveDashboard.test.tsx`, `web/apps/hq/src/Devices.test.tsx`, `docs/design/especificacoes/E03-estado.md`, trecho de reprodução de `docs/implementation/prototype-sales-ingestion.md` e logs locais dos testes. Busca textual limitada a docs, tests/integration e README para localizar citações do ID/scripts; listagens de cmd, internal/agent e docs/adr. Sem varredura de node_modules ou geração de grafo. Skills locais consultadas: graphify (sem consulta/rebuild de grafo, tarefa de execução delimitada), diagnosing-bugs e caveman-commit.
