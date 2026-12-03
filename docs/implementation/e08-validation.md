# E08 — validação local

Base `1ac83a7`, ramo `sync/e08-central-delta`, worktree `crmf-e08`.
Execução exclusivamente sintética/descartável; sem push, deploy, ERP ou migração real.

## Resultados

- `pnpm --dir web install --frozen-lockfile`: OK.
- `python scripts/tasks.py gen`: OK; somente os gerados de ingestão mudaram.
- `python scripts/tasks.py lint-backend`: OK, zero issues. Primeira tentativa
  encontrou outro golangci-lint em execução; repetição passou sem mudar configuração.
- `python scripts/tasks.py test-backend`: OK; testes Python incluem 23 skips
  intencionais de gates externos/produção não solicitados.
- `python scripts/tasks.py lint-web`: OK, incluindo typecheck.
- `python scripts/tasks.py test-web`: 37 arquivos, 228 testes OK.
- `bash tests/integration/sales-ingestion.sh`: OK, três suítes, 98 testes
  de nível superior. `GO_BIN` aponta para o Go instalado fora do worktree.
  Docker usou o digest já corrigido na base, sem alterar o harness.
- `git diff --check`: OK.

O harness aplica control 00037 somente no PostgreSQL descartável e confirma o
novo evento `inline`. Cobre tenant 3 recusada com erro claro, posterior atualização
sintética para 4, replay 10 vezes com recibo igual/uma aplicação, conflito 409,
sobreposição, cancelamento, replay antigo após correção, caminho longo v2,
janela do plano de 1/6/12 meses, snapshot recusado e rollback inclusive quando
falha a escrita do ledger. As suítes v1 continuam verdes.

## Leituras extras ao orçamento obrigatório

Necessárias para reutilizar fixtures, conferir contratos e operar as validações:

- `CRMF — Spec de implementação (fase 1).md`, linhas 1–160 (direção/arquitetura).
- `internal/server/rawreceive/{received.go,service_test.go,window_test.go}`.
- `internal/server/salesingest/{store.go,decode_test.go,store_integration_test.go,apply_integration_test.go}`.
- `internal/server/deviceauth/{service_integration_test.go,raw_receiver_integration_test.go,sales_ingestion_integration_test.go,raw_events_integration_test.go}` (faixas necessárias às fixtures).
- `internal/server/httpapi/device_ingress.go` (deadlines e limites).
- `internal/batchmeta/contract_test.go` (allowlist de rotas).
- `migrations/tenant/00004_source_sale_rows.sql` (ledger de versões e privilégios).
- `docs/implementation/tenant-provisioning.md` (procedimento idêntico autorizado).
- `tests/integration/{sales-ingestion.sh,device-auth.sh}` (isolamento/harness).
- Buscas restritas nos testes de deviceauth/httpapi, `cmd/server`,
  `scripts/tasks.py` e nas definições de política para localizar wiring/validação;
  sem varredura da raiz ou leitura de evidência ERP.
- Skills locais de navegação e commit; nenhum grafo existente no worktree.

## Limites e decisões

- E09/E12, snapshot, backfill, MSI e ativação VPS permanecem fora de escopo.
- Ordem continua last-applied-wins: aplicação única por lote na central e um
  lote por vez por loja no agente E12; não há nova sequência distribuída.
- Controle, filesystem e tenant não têm transação distribuída. A aplicação e
  seu ledger são atômicos no tenant; falhas incertas de armazenamento não
  autorizam substituir/adotar bytes órfãos. Conservar o lote local.
- Provisionamento real para tenant 4 exige autorização separada; procedimento
  em `delta-tenant-upgrade.md`. Sem decisão adicional de escopo pendente.
