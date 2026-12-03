# E03 — Implementado; onze falhas Linux reproduzidas na base

## Identificação

- Worktree: `D:\Dev\casa\crmf-e03`.
- Ramo: `sync/e03-eventos-recepcao`; base `cee1340`.
- Continuação do registro de bloqueio `1b4a797`, após autorização expressa para leituras extras e uso do runner Python no Windows.

## Feito

- Migração aditiva `migrations/control/00036_raw_reception_events.sql`: metadados operacionais sem payload, token, hash ou texto livre; constraints, dois índices temporais, SELECT/INSERT e USAGE da sequência para `crmf_core`, sem UPDATE/DELETE.
- Consultas `InsertRawEvent` e `ListDeviceRawEvents` em `internal/server/db/control/queries/raw_events.sql` e gerados sqlc.
- Eventos nas cinco operações em `internal/server/rawreceive/{service.go,window.go}`, com implementação auxiliar em `events.go`. Nenhuma alteração em `policy` ou em `charge`/`raw_reception_attempts`.
- Transação autenticada própria após o retorno das transações de negócio. A gravação usa contexto independente, limitado a dois segundos; falha apenas emite log constante, sem erro bruto, IDs ou credenciais. O resultado da operação não muda.
- Códigos de vocabulário fechado; `storage_uncertain` acrescentado conforme autorização. Hash/tamanho divergentes são observados pelo receptor no mesmo fluxo consumido por Put, sem pré-leitura, novo envio ou alteração dos erros HTTP. Leitura incompleta/com erro ou cancelamento não vira falso mismatch.
- Nenhum evento quando o contador de 120/min barra a operação. A negativa legada de CaptureAuthorization sem janela permanece a mesma; sua tentativa só é registrada se passar pelo contador autenticado.
- Testes unitários e `internal/server/deviceauth/raw_events_integration_test.go` (integration && linux): reserva, correlação, hash/tamanho divergentes, ausência de avanço para raw_received e de replay, janela inválida, conclusão, inspeção, autorização de captura, exclusão de eventos de rate limit, falha de INSERT sem mudar HTTP 201 e permissões append-only.
- Script reproduzível `scripts/test_raw_events_migration.py`: contêiner nonce-owned, PostgreSQL 16, rede desativada, sem portas/volumes persistentes, removido com seu volume anônimo em finally.

## Validação executada

- `pnpm --dir web install --frozen-lockfile`: passou; necessário para o gerador OpenAPI local. Nenhuma alteração web/lockfile.
- `python scripts/tasks.py gen`: passou após instalar as dependências; a primeira tentativa terminou por timeout e a seguinte detectou a falta de openapi-typescript. Gerados finais incluídos no ramo.
- `python scripts/test_raw_events_migration.py`: passou. Aplicou todas as migrações control disponíveis até 00036 (00001–00034 e 00036; 00035 pertence a E01 e não foi criada). Verificou constraints, defaults/IDs opcionais, índices, SELECT/INSERT, uso da sequência e falha real de UPDATE/DELETE com SET ROLE crmf_core. Contêiner removido.
- `GOOS=linux go vet -tags=integration ./internal/server/deviceauth/...`: passou; GOOS definido somente para esse comando, sem persistência.
- `go test -count=1 ./internal/server/rawreceive/... ./internal/server/deviceauth/... ./internal/server/httpapi/...`: passou no Windows; testes integration && linux não são executados por esse comando.
- `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run --timeout 5m ./internal/server/rawreceive/... ./internal/server/deviceauth/...`: passou, zero problemas.
- `python -m unittest discover -s tests -v`: passou, 72 testes, 23 skips dos cenários opt-in.
- `python scripts/check_connector_sql.py`, `terraform fmt -check -recursive infra` e `git diff --check`: passaram.
- `python scripts/tasks.py lint-backend`: não passou globalmente. A primeira execução encontrou o lock de outro golangci-lint; nova execução com TEMP/TMP exclusivos encontrou QF1001 em `internal/agent/privatefs/parent_lease_windows.go:115`, arquivo não alterado por E03. As verificações posteriores do alvo foram executadas separadamente e passaram.
- `python scripts/tasks.py test-backend`: não passou em duas execuções, ambas em `cmd/agent/TestSCMStopCancelsActiveOperationalQueueRead`, `service_fixture_windows_test.go:161`, "queue config not reached" e lease.lock em uso na limpeza; arquivos não alterados por E03. Os demais pacotes passaram. O runner para antes do unittest Python nessa falha; por isso Python foi executado separadamente.

## Tentativa anterior de execução Linux (bloqueio superado)

- Lidos `tests/integration/device-auth.sh`, `sales-ingestion.sh`, `agent-portable.sh` e `docs/implementation/device-authentication.md`, conforme nova autorização.
- Compilação concluída com `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 GOTOOLCHAIN=local GOPROXY=off GOMAXPROCS=2 go test -p 1 -tags=integration -c -o .tools/e03-linux/deviceauth.test ./internal/server/deviceauth`. GOOS e demais opções definidos somente para o comando.
- Confirmado por `file`: binário ELF x86-64 estaticamente ligado, aproximadamente 37 MiB. Artefato local ignorado pelo Git; não foi commitado.
- Nota F2: os scripts agora usam a referência recuperável `postgres@sha256:cd0e9518bda5f2ea667ff84d22795d089720c883f288e215d97ce57437e8ef37` (PostgreSQL 16.16), permitindo pull automático. As tentativas abaixo são evidência histórica anterior à correção, não instruções atuais.
- Na execução original, os dois scripts modelo fixavam exatamente `sha256:e1e9c270edcb6932a13b8daab656a14e939b1420dbe230a5bf9f6ee1149e82ea`. `docker image inspect` desse ID retornou `No such image`.
- Tentativa de recuperar o mesmo digest por `docker pull postgres@sha256:e1e9c270edcb6932a13b8daab656a14e939b1420dbe230a5bf9f6ee1149e82ea`: falhou com `not found` no Docker Hub. A referência dos scripts é um ID local sem repositório; não há origem de download recuperável indicada neles. A tentativa via repositório postgres não demonstra que o hash seja um digest de manifesto publicado.
- Não houve substituição por outra imagem ou alteração dos scripts. Nenhum contêiner foi iniciado nesta tentativa. O harness completo, incluindo TestDeviceRawEvents e a regressão do receptor, **não foi executado**; nenhum teste foi marcado como aprovado a partir da compilação.
- Necessário fornecer a imagem original (por exemplo, um arquivo para docker load) ou sua referência de origem recuperável. A execução deve preservar UID 999:999, rede none, rootfs read-only, cap-drop ALL, no-new-privileges, limites de memória/CPU/PIDs, tmpfs restrito e mounts read-only dos scripts modelo. Não foi usado o alvo genérico integration.

## Execução Linux completa com troca controlada de referência

Após autorização expressa, foi executada a suíte completa do script sales-ingestion, sem filtros e sem alterações nos scripts versionados.

- `docker pull postgres:16-bookworm`: passou (imagem atualizada).
- `docker image inspect postgres:16-bookworm --format '{{index .RepoDigests 0}}'`: retornou `postgres@sha256:cd0e9518bda5f2ea667ff84d22795d089720c883f288e215d97ce57437e8ef37`. Essa referência de registro, não o ID local, foi usada na validação.
- `psql --version` executado dentro de contêiner dessa mesma referência: `psql (PostgreSQL) 16.16 (Debian 16.16-1.pgdg12+1)`.
- Criada cópia temporária de `tests/integration/sales-ingestion.sh` fora do repositório, com substituição somente da linha `image=`. A cópia foi executada por `GO_BIN='D:/dev/casa/crmf/.tools/go/bin/go.exe' bash -c 'source "$1"' tests/integration/sales-ingestion.sh '<cópia temporária>'`; o argumento zero preserva a resolução original do diretório do projeto. A cópia foi removida ao final.
- A própria cópia compilou `archive`, `processing` e `reception` para Linux/amd64, CGO desativado, tags integration, usando as demais opções originais. Os binários ficaram em `.tools/sales-ingestion/`, ignorados pelo Git.
- Preservadas todas as restrições do script: UID/GID 999:999, network none, rootfs read-only, cap-drop ALL, no-new-privileges, 768 MiB, 2 CPUs, 128 PIDs, tmpfs /tmp de 192 MiB com nosuid/nodev/noexec e bind mounts read-only. O Docker avisou que o kernel não suporta limite de swap; o limite de memória foi aplicado, sem limite de swap.
- `archive`: PASS, 11 testes top-level aprovados, zero falhas/skips.
- `processing`: PASS, 7 testes top-level aprovados, zero falhas/skips.
- `reception`: FAIL, 53 testes top-level aprovados, 11 falhas, zero skips. Código final do comando: 1.
- Os três testes novos passaram: `TestDeviceRawEventsOutcomesAndNoReplay`, `TestDeviceRawEventsInsertFailureDoesNotChangeHTTP` e `TestDeviceRawEventsAppendOnlyRole`.
- Os oito testes antigos TestDeviceRawReceiver falharam: `OpaqueConservationRestartAndNoReplay`, `FailedBodiesRemainOneShot`, `ReceiptSurvivesDatabaseFinishFailure`, `IsolationRevocationAndDurableRate`, `LivePolicyAndImmutableReservation`, `ConcurrentReservationAndUpload`, `ReservationBudget`, `AgentSpoolRealTLSAndBrowserGuards`. Os erros foram recusas de política (`raw reception outside enabled policy`, inclusive HTTP 403 no teste TLS); ReservationBudget esperava ErrLimit e recebeu ErrDenied.
- As outras três falhas top-level foram `TestDeviceReceivedParquetProcessing` (recusa de política), `TestDeviceDurableTransferExplicitCompleteAfterSealedDatabaseFailure` ("local intent reset <nil>") e `TestDeviceDurableTransferSealedSpoolTLSAndLostAcknowledgements` ("transfer unconfirmed" nos três subcasos normal/lost_reservation_ack/lost_upload_ack).
- Os fixtures antigos e a política não foram alterados para tornar a suíte verde. A comparação posterior com o commit-base está documentada na próxima seção.
- O harness device-auth foi executado integralmente para processing e reception, com seus próprios clusters descartáveis e limpeza. Os contêineres usaram --rm; nenhum contêiner desta execução foi mantido. Não houve uso do alvo genérico integration nem acesso ao ERP/banco real.
- `git diff --exit-code -- tests/integration/sales-ingestion.sh tests/integration/agent-portable.sh`: passou, ambos permanecem intactos. A correção das referências versionadas continua fora deste ramo.

## Comparação controlada com a base cee1340

- Criado worktree temporário detached com `git worktree add ../crmf-base-check cee1340 --detach`.
- Repetido exatamente o harness completo (archive, processing, reception), com o mesmo GO_BIN, opções de compilação/isolamento, cópia temporária externa alterando somente image= e referência `postgres@sha256:cd0e9518bda5f2ea667ff84d22795d089720c883f288e215d97ce57437e8ef37`. Confirmado que sales-ingestion.sh na base é idêntico ao do ramo E03. Sem filtros ou mudanças nos fontes.
- Base: archive 11 PASS/0 FAIL; processing 7 PASS/0 FAIL; reception 50 PASS/11 FAIL; zero skips; saída global 1.
- E03: archive 11 PASS/0 FAIL; processing 7 PASS/0 FAIL; reception 53 PASS/11 FAIL; zero skips; saída global 1. A diferença de três aprovados corresponde aos três novos TestDeviceRawEvents.
- As onze falhas têm exatamente os mesmos nomes e mensagens diagnósticas (incluindo arquivo/linha) na base e na E03. Nenhuma falha exclusiva de qualquer dos dois conjuntos. A comparação desconsiderou somente os tempos de execução dos cabeçalhos PASS/FAIL.

| Teste (falhou em ambos) | Diagnóstico idêntico na base e E03 |
| --- | --- |
| `TestDeviceRawReceiverOpaqueConservationRestartAndNoReplay` | `raw_receiver_integration_test.go:102: raw reception outside enabled policy` |
| `TestDeviceRawReceiverFailedBodiesRemainOneShot` | `raw_receiver_integration_test.go:152: raw reception outside enabled policy` |
| `TestDeviceRawReceiverReceiptSurvivesDatabaseFinishFailure` | `raw_receiver_integration_test.go:172: raw reception outside enabled policy` |
| `TestDeviceRawReceiverIsolationRevocationAndDurableRate` | `raw_receiver_integration_test.go:203: raw reception outside enabled policy` |
| `TestDeviceRawReceiverLivePolicyAndImmutableReservation` | `raw_receiver_integration_test.go:240: raw reception outside enabled policy` |
| `TestDeviceRawReceiverConcurrentReservationAndUpload` | `raw_receiver_integration_test.go:287: raw reception outside enabled policy` |
| `TestDeviceRawReceiverReservationBudget` | `raw_receiver_integration_test.go:325: expected zero result and raw reception budget exhausted; preserve sealed local batch, got raw reception outside enabled policy` |
| `TestDeviceRawReceiverAgentSpoolRealTLSAndBrowserGuards` | `raw_receiver_integration_test.go:410: TLS reserve: 403 {"status":403,"title":"Recepção fora do perfil habilitado; preserve o lote local","type":"raw_policy_denied"}` |
| `TestDeviceReceivedParquetProcessing` | `sales_ingestion_integration_test.go:72: raw reception outside enabled policy` |
| `TestDeviceDurableTransferExplicitCompleteAfterSealedDatabaseFailure` | `transfer_finish_integration_test.go:35: local intent reset <nil>` |
| `TestDeviceDurableTransferSealedSpoolTLSAndLostAcknowledgements` | `transfer_integration_test.go:101: durable send failed transfer unconfirmed; preserve sealed local batch and original identity; inspect explicitly; no automatic write retry`<br>`transfer_integration_test.go:124: positive explicit query failed transfer unconfirmed; preserve sealed local batch and original identity; inspect explicitly; no automatic write retry`<br>`transfer_integration_test.go:124: positive explicit query failed transfer unconfirmed; preserve sealed local batch and original identity; inspect explicitly; no automatic write retry` |

### Causa provável, sem correção

O fixture antigo parece desatualizado em relação à exigência de matrícula com vínculo de origem: `internal/server/deviceauth/raw_receiver_integration_test.go:39–42` chama setup e pair diretamente, sem reserveInstaller. O setup genérico (`service_integration_test.go:86–112`) cria plano/rede/loja/código, mas não cria matrícula. Já `internal/server/rawreceive/service.go:114–118`, igual na base e na E03, exige uma linha de core.device_enrollments com status paired e source_store > 0 e retorna ErrDenied quando ela não existe. Isso explica a recusa antes de chegar ao comportamento-alvo dos testes.

Os testes de ingestão (`sales_ingestion_integration_test.go:24,72`) e transferência (`transfer_finish_integration_test.go:15,35`; `transfer_integration_test.go:88,101,124`) reutilizam rawSetup; a recusa na reserva é uma causa provável em cascata para ausência de upload e resultado unconfirmed. Os novos testes E03 usam reserveInstaller antes de pair (`raw_events_integration_test.go:24–26`) e passaram.

Não há indício principal de data/fuso: o metadado do fixture (`raw_receiver_integration_test.go:63`) e a política (`rawreceive/service.go:99–100`) consultam a data do mesmo PostgreSQL em America/Sao_Paulo, sem dia fixo nesse caminho. A causa do fixture é inferida da leitura do código, não de uma alteração experimental; nenhuma correção ou mutação de teste foi aplicada.

- Leituras desta comparação: scripts sales-ingestion da base/E03 e logs próprios; na base, trechos de rawreceive/service.go e dos testes raw_receiver, service, sales_ingestion, transfer_finish, transfer e install_preflight; na E03, trecho do novo fixture raw_events.
- Cópia temporária externa removida; worktree removido com `git worktree remove ../crmf-base-check`, sem force, e ausência confirmada por git worktree list. Nenhum código, fixture ou script versionado corrigido.

## Leituras adicionais autorizadas utilizadas

- `internal/server/deviceauth/service.go`: contrato de transações e autenticação.
- `internal/rawbatch/store.go`, `internal/rawbatch/read.go`: consumo limitado do corpo e erros de armazenamento.
- `internal/server/deviceauth/raw_receiver_integration_test.go`, `service_integration_test.go`: fixture descartável e testes HTTP/receptor.
- Auxiliares do mesmo pacote: `enrollment_integration_test.go` e `install_preflight_integration_test.go`, para criar a vinculação de origem obrigatória antes do pareamento.
- `scripts/tasks.py`, `Makefile` e trecho PostgreSQL de `compose.yaml`: alvos e referência de imagem/configuração; nenhum compose foi iniciado.
- Também foram inspecionados os novos gerados e logs dos próprios comandos de validação.

## Pendente para o operador/líder

- As 11 falhas da regressão Linux de reception foram reproduzidas na base cee1340, com mensagens idênticas. Conforme instrução, nenhuma correção foi aplicada neste ramo. O líder deve considerar esse baseline ao decidir o aceite; a suíte global não está verde, mas nenhuma dessas onze falhas é exclusiva da E03. A execução e a comparação do harness desta rodada foram concluídas.
- Tratar as duas falhas globais fora do diff antes de considerar o aceite global verde. Não houve tentativa de corrigir agente/Windows nesta etapa.
- Integrar E01/00035 e repetir as migrações no fixture da rodada. Não existe migração fictícia 00035 neste ramo.
- Sem execução do alvo genérico integration, conforme esclarecimento do usuário: ele não executa esse fixture e iniciaria serviços não necessários.

## Retenção — dependência E18

A tabela cresce sem purga nesta etapa. E18 deve definir prazo de retenção, capacidade, monitoramento e eventual mecanismo de expurgo com papel operacional separado. Não conceder DELETE/UPDATE ao runtime para resolver retenção. Eventos são telemetria best-effort, não prova de recebimento nem autorização de reenvio/exclusão. Falha de gravação, sessão expirada/revogada antes da reautenticação ou indisponibilidade do banco podem deixar lacunas. A escrita independente acrescenta até dois segundos ao tempo da resposta, sem mudar seu status/conteúdo.

## Fora de escopo e segurança

Sem API HQ/QG, agente, salesingest, MSI, mudanças de política, deploy ou push. Não foi acessado ERP real, E:\crmf\db ou crmf-local-db-1. Migração aplicada somente no contêiner descartável próprio, nunca no ambiente real. A implementação está no ramo; a integração Linux completa foi executada, mas a validação global não está verde, pelos resultados descritos acima.
