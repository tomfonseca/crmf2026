# F1 — Consertar o fixture das suítes de recepção, ingestão e transferência

## Problema
A suíte `reception` de `tests/integration/sales-ingestion.sh` tem **11 falhas preexistentes**
(iguais no commit `cee1340` e depois da E03). Oito `TestDeviceRawReceiver*`,
`TestDeviceReceivedParquetProcessing` e dois `TestDeviceDurableTransfer*`. Mensagem dominante:
`raw reception outside enabled policy` (HTTP 403 `raw_policy_denied` no teste TLS);
`ReservationBudget` recebe recusa de política em vez de orçamento esgotado; os de transferência
terminam em `transfer unconfirmed` / `local intent reset <nil>`.

Causa provável (diagnóstico da E03): `rawSetup` em
`internal/server/deviceauth/raw_receiver_integration_test.go:39–42` faz `setup → pair` direto,
mas a política do receptor (`internal/server/rawreceive/service.go`, `policy`/`CaptureAuthorization`)
exige `core.device_enrollments` com `status='paired'` e `source_store>0` (migração 00033). Os
testes de ingestão e transferência reutilizam o mesmo fixture.

## Objetivo
Deixar a suíte `reception` **verde**, mudando **só os testes** (fixture e auxiliares de teste).
Nenhuma mudança em código de produção, política ou migração. Se a correção exigir mudar
produção, pare e explique.

## Leitura (≈ 1.200 linhas)
`internal/server/deviceauth/raw_receiver_integration_test.go` (454),
`service_integration_test.go` (304, `setup`/`pair`/`access`),
`enrollment_integration_test.go` e `install_preflight_integration_test.go` (como criam a
vinculação com a loja de origem), `internal/server/rawreceive/service.go` linhas 86–133,
`window.go`, `sales_ingestion_integration_test.go` e os `transfer*_integration_test.go`
(só o setup), `migrations/control/00033_device_source_binding.sql`.

## Mudanças
1. Um auxiliar de teste (ex.: `pairBound`) que cria a matrícula com `source_store>0` e a vincula
   ao dispositivo pareado, reaproveitando o que os testes de matrícula já fazem.
2. `rawSetup` e os setups de ingestão/transferência passam a usá-lo.
3. Se alguma falha restante tiver outra causa (ex.: data/fuso da janela), corrigir **no teste**
   (janela calculada pelo relógio do PostgreSQL, não constante) e explicar no relatório.

## Validação
Cópia temporária do `sales-ingestion.sh` com a imagem do README (regra 9). Resultado exigido:
`archive`, `processing` e `reception` verdes, **zero falhas**, executado 2 vezes seguidas.
Também `python scripts\tasks.py lint-backend test-backend`.

## Aceite
Diff só em arquivos `*_test.go` (e auxiliares de teste); suíte inteira verde 2×.
