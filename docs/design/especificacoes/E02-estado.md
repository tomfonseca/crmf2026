# E02 — implementação local; aceite pendente

- Ramo: `sync/e02-politica-agente`, base `86b0ea2`.
- Implementação: `7df27fe5d42d1dd0aee66c88a8a60254e97d3731`.
- Sessão: `pi:01a23d4d-022f-73f4-a5ad-3a6da2678970` (OpenAI).
- Trabalho restrito a `D:\Dev\casa\crmf-e02`. Sem push, deploy, MSI ou acesso ao ERP; migrações executadas somente no PostgreSQL descartável dos testes.

## Feito

- `app.DevicePolicy` fornece intervalo, início do histórico e módulo realtime efetivos, incluindo overrides. Sem plano retorna nil; `DeviceConfiguredInterval` permanece disponível sem consulta adicional ao relógio.
- O snapshot chama-se `DevicePolicySnapshot`: Go não permite função e tipo `DevicePolicy` no mesmo pacote.
- Histórico usa `clock_timestamp()` do PostgreSQL e o mês civil em `America/Sao_Paulo`. Dia um antes da subtração evita overflow no fim do mês. Testes cobrem 1/6/12 meses, virada de ano, ano bissexto, fronteira UTC/local e horário de verão histórico.
- `Config` aceita `history_from` e `realtime` opcionais/nullable; o digest inclui valores presentes e preserva exatamente o legado quando ausentes. O decodificador continua rejeitando campos desconhecidos, duplicados e obrigatórios ausentes.
- Configuration e Heartbeat entregam a política. Testes cobrem planos de 6/12 meses, realtime falso/verdadeiro, overrides, mudança do digest, ausência de plano e decodificação pelo cliente TLS do agente.
- Perfil/preflight aceita 10–86400 s; contrato compartilhado e teste PostgreSQL acompanham a mudança. Nenhuma alteração no mínimo de captura do agente (E13).
- Regenerados somente os artefatos de ingestão com diferenças: `internal/shared/apiclient/ingestcontract/generated.go` e `web/packages/api-client/src/ingest.generated.ts`.

## Validação e reprodução

Usar Go em `D:\Dev\casa\crmf\.tools\go\bin` no PATH. Dependências web instaladas neste worktree com `pnpm --dir web install --frozen-lockfile`.

- `python scripts/tasks.py gen`: PASS, inclusive segunda geração.
- `GOMAXPROCS=2 GOFLAGS=-p=2 python scripts/tasks.py test-backend`: PASS; todos os pacotes Go e 72 testes Python (23 skips). Primeira execução concorrente teve timeout em `TestSCMStopCancelsActiveOperationalQueueRead`; duas repetições limitadas passaram.
- `python scripts/tasks.py lint-backend` no Windows: FAIL preexistente, `internal/agent/privatefs/parent_lease_windows.go:115`, staticcheck QF1001. Nenhuma mudança nesse arquivo. Uma tentativa inicial também encontrou lock de outro golangci-lint.
- `GOOS=linux python scripts/tasks.py lint-backend`: PASS, zero issues, checagem de conectores e Terraform. Para executar o analisador Windows com alvo Linux, foi instalado localmente o binário pinado em `.tools/bin/golangci-lint-v2.15.0.exe`.
- `python scripts/tasks.py lint-web`: PASS, repetido ao final.
- `python scripts/tasks.py test-web`: FAIL por timeouts/espera de UI na execução paralela (última repetição: 215/216). `pnpm --dir web exec vitest run --maxWorkers=1`: PASS, 36 arquivos / 216 testes. Código web de UI não foi modificado.
- `sales-ingestion.sh` executado por cópia temporária fora do repositório, alterando apenas `image=` para `postgres@sha256:cd0e9518bda5f2ea667ff84d22795d089720c883f288e215d97ce57437e8ef37`: archive e processing PASS; reception FAIL em 12 testes de topo.
- Diferentemente dos 11 antecipados pelo prompt, esta base também falha em `TestDeviceRawEventsOutcomesAndNoReplay`. Recompilação com overlay dos seis arquivos originais alterados e remoção do teste novo confirmou exatamente os mesmos 12 nomes na base `86b0ea2`, sem mudar o worktree nem outro ramo.
- Harness `device-auth.sh` com wrapper `-test.run='^(TestOperational|TestInstallation)'`: PASS, 10 testes de topo, incluindo os dois novos. Contêiner com rede desabilitada, filesystem read-only, sem capabilities, usuário 999 e PostgreSQL temporário.
- `agent-portable.sh`, cópia externa com somente a imagem corrigida: bloqueado por `cmd/updater` inexistente nesta base. Execução suplementar com os pacotes existentes: PASS nas 9 suítes agent, agentcontrol, connector, custody, deviceclient, managed, runlog, source e spool; não se afirma execução dos pacotes ausentes.
- `git diff --check`: PASS.

Cópias externas: `%TEMP%/e02-sales-ingestion.sh` e `%TEMP%/e02-agent-portable.sh`. A invocação `bash -c 'source "$1"' D:/Dev/casa/crmf-e02/tests/integration/sales-ingestion.sh C:/Users/tomfo/AppData/Local/Temp/e02-sales-ingestion.sh` mantém `$0` original para o `cd` do script sem editar mais nenhuma linha. O portátil usa a mesma forma com seu nome.

Logs locais em `%TEMP%/e02-*.log`, incluindo `e02-policy-integration.log`, `e02-baseline-integration.log`, `e02-sales.log`, `e02-portable-existing.log`, `e02-test-web-serial.log`, `e02-test-backend-final.log` e `e02-lint-linux-final.log`. Binaries/overlays/wrapper ficam em `.tools/` ignorado; não são artefatos versionados.

## Bloqueio de comportamento: agentes já instalados

**Não considerar pronto para rollout.** Na base `86b0ea2`, `agentcontrol.DecodeConfig` exige exatamente os 12 campos v1, rejeita desconhecidos e `Valid()` recalcula o digest antigo. Um executável já instalado com esse código rejeitará a resposta nova. Tornar campos opcionais no servidor/contrato não altera esse executável. O decodificador recompilado nesta tarefa aceita configs antigas e novas; isso não comprova compatibilidade binária retroativa.

O líder precisa escolher rollout prévio do decodificador compatível ou negociação explícita da extensão (com resposta/digest antigos para clientes não aderentes). Negociação exige decisão de contrato fora das mudanças listadas na E02. Nenhuma solução foi presumida. O perfil de 10 s também requer instalador recompilado; consumo de intervalo/histórico/realtime para captura continua E13.

Pendências de aceite: decidir compatibilidade/rollout; tratar ou dispensar formalmente o lint Windows preexistente e instabilidade dos testes web paralelos; integrar F1/F2 para os harnesses gerais. Não foram corrigidos arquivos fora do escopo para obter verde artificialmente.

## Leituras extras

Além da lista obrigatória do prompt:

- `internal/server/app/network_profiles.go:1–35`: confirmar incorporação de `time/tzdata` no pacote.
- `internal/shared/installprotocol/preflight.go` e `preflight_test.go`: validadores reais de perfil e limites de intervalo.
- `internal/shared/deviceclient/operational_test.go:1–115`: teste do cliente TLS/decodificador do agente; busca localizada identificou seu uso de `agentcontrol.DecodeConfig`.
- `internal/server/deviceauth/service_integration_test.go`: fixture PostgreSQL, plano de 6 meses e pareamento.
- `internal/server/deviceauth/install_preflight_integration_test.go`: reserva sintética e preflight.
- `scripts/tasks.py`: geração, ferramentas pinadas e gates seguros; `tests/integration/{sales-ingestion,agent-portable,device-auth}.sh`: execução descartável e mounts.
- `web/package.json`: geração dos dois contratos e runner web.
- Histórico Git, nomes de arquivos/pacotes e versões originais dos seis arquivos em overlay; logs locais de testes/lint. Nenhuma leitura de mapeamento ERP ou evidência real.
- Skills locais `graphify` (sem geração/consulta: tarefa explícita de implementação, sem grafo no worktree) e `caveman-commit` (formato de mensagem; atribuição da sessão exigida pelo prompt prevalece).
