# E02 — implementação local com negociação compatível

- Ramo: `sync/e02-politica-agente`, base `86b0ea2`.
- Implementação inicial: `7df27fe5d42d1dd0aee66c88a8a60254e97d3731`; ajuste de negociação no commit subsequente deste ramo.
- Sessão: `pi:01a23d4d-022f-73f4-a5ad-3a6da2678970` (OpenAI).
- Trabalho restrito a `D:\Dev\casa\crmf-e02`. Sem push, deploy, MSI ou acesso ao ERP; migrações executadas somente no PostgreSQL descartável dos testes.

## Feito

- `app.DevicePolicy` fornece intervalo, início do histórico e módulo realtime efetivos, incluindo overrides. Sem plano retorna nil; `DeviceConfiguredInterval` permanece disponível sem consulta adicional ao relógio.
- O snapshot chama-se `DevicePolicySnapshot`: Go não permite função e tipo `DevicePolicy` no mesmo pacote.
- Histórico usa `clock_timestamp()` do PostgreSQL e o mês civil em `America/Sao_Paulo`. Dia um antes da subtração evita overflow no fim do mês. Testes cobrem 1/6/12 meses, virada de ano, ano bissexto, fronteira UTC/local e horário de verão histórico.
- `Config` aceita `history_from` e `realtime` opcionais/nullable; o digest inclui valores presentes e preserva exatamente o legado quando ausentes. O decodificador continua rejeitando campos desconhecidos, duplicados e obrigatórios ausentes.
- Configuration e Heartbeat entregam a política somente com declaração de capacidade por requisição. Testes cobrem planos de 6/12 meses, realtime falso/verdadeiro, overrides, mudança do digest, ausência de plano e decodificação pelo cliente TLS do agente.
- Perfil/preflight aceita 10–86400 s; contrato compartilhado e teste PostgreSQL acompanham a mudança. Nenhuma alteração no mínimo de captura do agente (E13).
- Regenerados somente os artefatos de ingestão com diferenças: `internal/shared/apiclient/ingestcontract/generated.go` e `web/packages/api-client/src/ingest.generated.ts`.

## Validação e reprodução

Usar Go em `D:\Dev\casa\crmf\.tools\go\bin` no PATH. Dependências web instaladas neste worktree com `pnpm --dir web install --frozen-lockfile`.

- `python scripts/tasks.py gen`: PASS, inclusive segunda geração.
- `GOMAXPROCS=2 GOFLAGS=-p=2 python scripts/tasks.py test-backend`: PASS; todos os pacotes Go e 72 testes Python (23 skips). Primeira execução concorrente teve timeout em `TestSCMStopCancelsActiveOperationalQueueRead`; duas repetições limitadas passaram.
- `python scripts/tasks.py lint-backend` no Windows: FAIL preexistente, `internal/agent/privatefs/parent_lease_windows.go:115`, staticcheck QF1001. Nenhuma mudança nesse arquivo. Uma tentativa inicial também encontrou lock de outro golangci-lint.
- `GOOS=linux python scripts/tasks.py lint-backend`: PASS, zero issues, checagem de conectores e Terraform. Para executar o analisador Windows com alvo Linux, foi instalado localmente o binário pinado em `.tools/bin/golangci-lint-v2.15.0.exe`.
- `python scripts/tasks.py lint-web`: PASS, repetido ao final.
- `python scripts/tasks.py test-web`: FAIL por timeouts/espera de UI na execução paralela (última execução após negociação: 214/216). `pnpm --dir web exec vitest run --maxWorkers=1`: PASS, 36 arquivos / 216 testes. Código web de UI não foi modificado.
- `sales-ingestion.sh` executado por cópia temporária fora do repositório, alterando apenas `image=` para `postgres@sha256:cd0e9518bda5f2ea667ff84d22795d089720c883f288e215d97ce57437e8ef37`: archive e processing PASS; reception FAIL em 12 testes de topo.
- Diferentemente dos 11 antecipados pelo prompt, esta base também falha em `TestDeviceRawEventsOutcomesAndNoReplay`. Recompilação com overlay dos seis arquivos originais alterados e remoção do teste novo confirmou exatamente os mesmos 12 nomes na base `86b0ea2`, sem mudar o worktree nem outro ramo.
- Harness `device-auth.sh` com wrapper `-test.run='^(TestOperational|TestInstallation)'`: PASS, 11 testes de topo, incluindo o teste novo de negociação com decodificador congelado. Contêiner com rede desabilitada, filesystem read-only, sem capabilities, usuário 999 e PostgreSQL temporário.
- `agent-portable.sh`, cópia externa com somente a imagem corrigida: bloqueado por `cmd/updater` inexistente nesta base. Execução suplementar com os pacotes existentes: PASS nas 9 suítes agent, agentcontrol, connector, custody, deviceclient, managed, runlog, source e spool; não se afirma execução dos pacotes ausentes.
- `git diff --check`: PASS.

Cópias externas: `%TEMP%/e02-sales-ingestion.sh` e `%TEMP%/e02-agent-portable.sh`. A invocação `bash -c 'source "$1"' D:/Dev/casa/crmf-e02/tests/integration/sales-ingestion.sh C:/Users/tomfo/AppData/Local/Temp/e02-sales-ingestion.sh` mantém `$0` original para o `cd` do script sem editar mais nenhuma linha. O portátil usa a mesma forma com seu nome.

Logs locais em `%TEMP%/e02-*.log`, incluindo `e02-policy-integration.log`, `e02-baseline-integration.log`, `e02-sales.log`, `e02-portable-existing.log`, `e02-test-web-serial.log`, `e02-test-backend-final.log` e `e02-lint-linux-final.log`. Binaries/overlays/wrapper ficam em `.tools/` ignorado; não são artefatos versionados.

## Decisão do líder implementada: capacidade por requisição

O bloqueio de compatibilidade foi resolvido por negociação explícita. Foi escolhido o header opcional `X-CRMF-Config-Capabilities: effective-policy-v1` em **GET /v1/devices/config e POST /v1/devices/heartbeat**. Isso muda menos o contrato que heartbeat schema 4: não altera os corpos v1/v2/v3, não exige migração da constraint de observações, não persiste capacidade e funciona antes do primeiro heartbeat. O header é somente capacidade de decodificação, nunca autorização de captura.

- Exatamente um header com o valor indicado habilita `history_from`, `realtime` e o digest estendido naquela resposta. Sem plano, os campos continuam ausentes.
- Ausência, valor vazio/desconhecido, lista combinada ou header repetido mantêm a resposta legada (campos novos omitidos e digest original). A declaração não gruda no dispositivo/sessão: downgrade ou outro processo sem declaração continua recebendo legado.
- Os métodos públicos originais `Service.Configuration` e `Service.Heartbeat` preservam o caminho legado. Os métodos `*WithCapabilities` recebem a declaração explícita extraída pelo handler HTTP.
- O `OperationalClient` recompilado usado pelo agente declara o header em GET e POST, sem modificar schema/telemetria de heartbeat. O decodificador aceita respostas de centrais antigas que ignoram esse header e de centrais atualizadas. Não há replay ou fallback de POST.
- `internal/testlegacyconfig/config.go` congela Config/Valid/Digest/object/DecodeConfig de `cee1340`, removendo somente declarações/imports de heartbeat. O teste TLS/PostgreSQL valida GET e POST sem capacidade com esse decodificador antigo, digest original e reserialização byte a byte, incluindo ordem dos campos e newline do HTTP, usando os mesmos timestamps voláteis da amostra. Opt-in seguido de ausência comprova falta de persistência; header repetido/desconhecido também não habilita extensão.
- OpenAPI documenta o header nos dois endpoints; somente gerados de ingestão mudaram. Consumo dos campos para captura continua E13; perfil de 10 s requer instalador atualizado.

### Revalidação após negociação

`gen`, `test-backend` (Go + 72 Python / 23 skips), `GOOS=linux lint-backend`, `lint-web`, integração focada (11 testes) e portátil suplementar (9 suítes): PASS. Web serial: 216/216 PASS. Windows lint mantém somente QF1001 preexistente; web paralela mantém instabilidade (214/216). Harness sales mantém as mesmas 12 falhas de reception verificadas na base, archive/processing PASS. Harness portátil original mantém `cmd/updater` ausente, encaminhado à F2 por decisão do líder. Logs novos: `%TEMP%/e02-cap-{gen,test-backend,lint-linux,lint-windows,lint-web,test-web,test-web-serial,sales,integration,portable-harness,portable-existing}.log`.

Pendências externas de aceite: tratar/dispensar lint Windows preexistente e instabilidade web paralela; integrar F1/F2 para harnesses gerais. Não há mais decisão de comportamento pendente nesta tarefa. Não foram corrigidos arquivos fora do escopo para obter verde artificialmente.

## Leituras extras

Além da lista obrigatória do prompt:

- `internal/server/app/network_profiles.go:1–35`: confirmar incorporação de `time/tzdata` no pacote.
- `internal/shared/installprotocol/preflight.go` e `preflight_test.go`: validadores reais de perfil e limites de intervalo.
- `internal/shared/deviceclient/operational_test.go:1–115`: teste do cliente TLS/decodificador do agente; busca localizada identificou seu uso de `agentcontrol.DecodeConfig`.
- `internal/server/deviceauth/service_integration_test.go`: fixture PostgreSQL, plano de 6 meses e pareamento.
- `internal/server/deviceauth/install_preflight_integration_test.go`: reserva sintética e preflight.
- `scripts/tasks.py`: geração, ferramentas pinadas e gates seguros; `tests/integration/{sales-ingestion,agent-portable,device-auth}.sh`: execução descartável e mounts.
- `web/package.json`: geração dos dois contratos e runner web.
- Ajuste de negociação: `internal/server/httpapi/device_operational.go`, `internal/shared/deviceclient/operational.go`, `internal/agent/managed/{operational,observation_session}.go` (caminho real de declaração do agente); trechos localizados de constraints de `migrations/control/00031_device_observations.sql` e `00032_device_enrollments.sql`; versão `cee1340` de `internal/shared/agentcontrol/protocol.go` para fixture congelada.
- Histórico Git, nomes de arquivos/pacotes e versões originais dos seis arquivos em overlay; logs locais de testes/lint. Nenhuma leitura de mapeamento ERP ou evidência real.
- Skills locais `graphify` (sem geração/consulta: tarefa explícita de implementação, sem grafo no worktree) e `caveman-commit` (formato de mensagem; atribuição da sessão exigida pelo prompt prevalece).
