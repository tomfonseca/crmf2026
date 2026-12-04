# F5B — heartbeat v4 e resumo QG

Base: `0e6563b` (F4), worktree `crmf-f5b`, branch `sync/f5b-api-resumo`.
Contrato: F5 §1/§2, incluindo a revisão de campos omitidos e histórico opcional.
Nenhum deploy, push, alteração do ERP ou migração em banco persistente.

## Contrato e decisões

- `00039_device_sync_observations.sql` amplia os checks para v4; v1/v2/v3 permanecem válidas.
  O limite HTTP continua 4096 bytes; `sync` tem limite de 1024 bytes, campos exatos,
  enums fechados e rejeição de nulos, duplicados e desconhecidos. JSONB usa a margem
  de armazenamento de v3 (8192), pois sua representação acrescenta espaços.
- Config/heartbeat autenticados anunciam `heartbeat-sync-v4` no header
  `X-CRMF-Config-Capabilities`. O contrato compartilhado é compatível com a F5A local.
- Novos GETs: `/v1/hq/devices/overview` (tenant_id obrigatório) e
  `/v1/hq/stores/{id}/devices/{device_id}/sync`. Apenas sessão de plataforma.
  O histórico existente de dispositivos inclui nome quando há matrícula e revogados.
- Campos desconhecidos são omitidos; não há `null` nem histórico sintético.
  `interval_seconds` do overview é do plano efetivo (overrides validados); no detalhe
  é o intervalo observado, se houver v4. Ausência de plano também é desconhecida.
- `SyncState` é a regra única; contato desconhecido conta como `no_contact`.
  Sem data_through, usa processed_at do último lote comprovadamente aplicado.
  Sem ambos, idade desconhecida não vira late; sem history, nunca initial.
- Ordenação: no_contact, inspection, late, initial, pending, none, ok; depois nome/id.
  Cursor carrega chave final e fingerprint dos filtros, sem offset. Não é snapshot:
  mudança real de estado entre páginas pode mudar a posição de uma loja.
- Contadores são da rede inteira e contam lojas, inclusive revoked (lojas com ≥1 revogado).
  Attention = no_contact/inspection/late/initial. Pending tem o mesmo significado
  no contador de estado e no filtro, portanto uma única chave JSON.
- Uma consulta de ledger por rede, via ReadStore de uma loja resolvida no controle,
  e consulta tenant sqlc com a lista de lojas da mesma rede. Sem N+1 por loja.
  Havendo recepções, ausência/falha do leitor tenant retorna indisponibilidade,
  nunca aplicação ou inspeção fictícia por ignorar o ledger.
- Lotes: ledger prevalece como applied; bruto recebido ainda não aplicado fica
  inspection; tentativa recusada sem recibo durável fica rejected. Reservas normais
  em andamento não entram na lista. Recebido usa created_at do registro existente.
  A lista mostra no máximo 10; inspection_count considera todos os lotes pendentes.
- **Limite dos dados existentes:** report/raw_rows não provam contagens de novas vendas,
  cancelamentos e ajustes. `summary` é opcional no OpenAPI e permanece omitido.
  Só `rows` é retornado. Tipo v2 vem de mode; v1 não prova initial/history/repair,
  então seu tipo é omitido, não inferido de track.
- Revogados preservam sua observação; idade, eventos e ledger são avaliados até
  revoked_at. O plano retornado é a configuração atual, não um snapshot histórico
  de faturamento (não existe snapshot de plano por dispositivo).

## Validação

`python scripts/tasks.py gen`, `lint-backend`, `test-backend`, `lint-web`, `test-web`;
`bash tests/integration/sales-ingestion.sh` em PostgreSQL 16.16 descartável isolado.
O harness inclui heartbeat v4 persistido, limpeza por v1, prioridades, limites,
legados 1/2/3 com fallback ao ledger, 300 lojas, filtros/busca/cursor, contadores,
pendente, revogado, autorização e limite de 10 lotes. Mede a requisição HTTP completa.
A fixture F4 foi fixada em UpTo(38), para testar o Down da própria migração e
não passar a testar acidentalmente o Down da nova 39.

## Leituras complementares

Além das specs: `docs/data/README.md`, spec de implementação fase 1;
`internal/shared/agentcontrol/{protocol,telemetry,capabilities,sync}.go` e testes,
`internal/shared/machineinfo` (tipos via testes), contrato sync da worktree F5A;
`internal/server/app/{stores,limits,device_admin,device_policy,received_sales,sales_batches}.go`;
`internal/server/httpapi/{device_admin,device_operational,raw_receiver,router}.go`,
fixtures/testes auth, networks, device_admin, device_enrollment, device_replacement;
`internal/server/deviceauth/{operational,telemetry_integration_test,source_binding_migration_integration_test}.go`;
`internal/server/{salesingest,rawreceive}` (store/decode/received/events);
`internal/server/tenancy/store_read.go`, `internal/batchmeta/announcement.go`;
SQL control/tenant relacionado (00002, 00030–00038, tenant 00003, queries e gerados);
`sqlc.yaml`, `scripts/tasks.py`, `tests/test_migration_policy.py` e harnesses
`tests/integration/{device-admin,sales-ingestion}.sh`. Só fixtures sintéticas.
