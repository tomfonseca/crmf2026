# E03 — Implementado; validação Linux pendente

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

## Leituras adicionais autorizadas utilizadas

- `internal/server/deviceauth/service.go`: contrato de transações e autenticação.
- `internal/rawbatch/store.go`, `internal/rawbatch/read.go`: consumo limitado do corpo e erros de armazenamento.
- `internal/server/deviceauth/raw_receiver_integration_test.go`, `service_integration_test.go`: fixture descartável e testes HTTP/receptor.
- Auxiliares do mesmo pacote: `enrollment_integration_test.go` e `install_preflight_integration_test.go`, para criar a vinculação de origem obrigatória antes do pareamento.
- `scripts/tasks.py`, `Makefile` e trecho PostgreSQL de `compose.yaml`: alvos e referência de imagem/configuração; nenhum compose foi iniciado.
- Também foram inspecionados os novos gerados e logs dos próprios comandos de validação.

## Pendente para o operador/líder

- No fixture Linux nonce-owned de rede desativada, com CRMF_DEVICE_TEST=1, PGHOST=/tmp/crmf-device-<nonce>, porta 55432 e cluster_name=crmf-device-fixture-v1: executar `go test -tags=integration ./internal/server/deviceauth/... -run '^TestDeviceRawEvents' -count=1 -v`. A execução real desses testes não foi realizada no Windows; somente go vet cruzado. Executar também a regressão completa do receptor nesse fixture.
- Tratar as duas falhas globais fora do diff antes de considerar o aceite global verde. Não houve tentativa de corrigir agente/Windows nesta etapa.
- Integrar E01/00035 e repetir as migrações no fixture da rodada. Não existe migração fictícia 00035 neste ramo.
- Sem execução do alvo genérico integration, conforme esclarecimento do usuário: ele não executa esse fixture e iniciaria serviços não necessários.

## Retenção — dependência E18

A tabela cresce sem purga nesta etapa. E18 deve definir prazo de retenção, capacidade, monitoramento e eventual mecanismo de expurgo com papel operacional separado. Não conceder DELETE/UPDATE ao runtime para resolver retenção. Eventos são telemetria best-effort, não prova de recebimento nem autorização de reenvio/exclusão. Falha de gravação, sessão expirada/revogada antes da reautenticação ou indisponibilidade do banco podem deixar lacunas. A escrita independente acrescenta até dois segundos ao tempo da resposta, sem mudar seu status/conteúdo.

## Fora de escopo e segurança

Sem API HQ/QG, agente, salesingest, MSI, mudanças de política, deploy ou push. Não foi acessado ERP real, E:\crmf\db ou crmf-local-db-1. Migração aplicada somente no contêiner descartável próprio, nunca no ambiente real. A implementação está pronta no ramo; a validação global não está verde e a integração de execução Linux continua pendente.
