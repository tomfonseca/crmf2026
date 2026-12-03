# E04 — QG: falhas, situação "Parado" e frescor por loja

## Objetivo
O Monitor de envios e o Lote mostram as tentativas e falhas registradas pela E03
(`core.raw_reception_events`) e o **frescor** de cada loja ("último envio há N s").

## Estado atual
- `internal/server/app/sales_batches.go` + `internal/server/httpapi/sales_batches.go`:
  `/v1/hq/batches` (lista, filtros rede/loja/período) e `/v1/hq/batches/{id}`; estados
  `receiving`/`received`/`processed`.
- QG: `web/apps/hq/src/Batches.tsx`, `batches-client.ts`, `batches.css`, testes
  `Batches.test.tsx` e `web/e2e/batches.spec.ts`. O detalhe hoje diz que tentativas e falhas não
  são registradas.
- E03: `core.raw_reception_events(step, outcome ok|refused|error, code, duration_ms,
  request_id, reception_id, device_id, tenant_id, store_id, occurred_at)` e a consulta sqlc
  `ListDeviceRawEvents`.

## Leitura (≈ 1.400 linhas)
Os arquivos acima, `internal/server/db/control/queries/raw_events.sql`,
`api/app.openapi.yaml` (schema `HQSalesBatch` e as duas rotas), e o padrão de permissão
`RequirePlatform` em `stores.go`.

## Mudanças
1. **Lote**: `HQSalesBatch` ganha `attempts` (lista curta: etapa, resultado, código, instante,
   duração) pelos eventos com `reception_id` = lote ou `request_id` = requisição do lote; e
   `last_error_code` quando o último evento não for `ok`.
2. **Estados**: `failed` quando o último evento do lote é `refused`/`error` e o lote não chegou a
   `raw_received`; `stalled` quando está `receiving` há mais de 15 min sem evento novo. Os
   demais como hoje.
3. **Frescor**: rota nova `GET /v1/hq/stores/freshness?tenant_id=` → por loja: último evento
   `ok` de envio, último evento de qualquer tipo, último código de falha. Consulta sqlc nova com
   índice da E03 (`tenant_id, store_id, occurred_at DESC`); limite de lojas como as outras listas.
4. **QG**: situação "Falhou" e "Parado" nos filtros e na tabela; no detalhe, a linha do tempo de
   tentativas no lugar do aviso "não registradas", com códigos traduzidos (tabela de textos em
   português, código desconhecido mostra o próprio código); no topo do Monitor, cartões por loja
   com "último envio há …" e destaque quando passar de 3× o intervalo do plano (se não houver
   intervalo, sem destaque).
5. OpenAPI do app, `gen`, cliente TS validado estritamente como o `checkedBatch` atual.

## Testes
Go: unitários do mapeamento de estado; integração HTTP (padrão de `stores_integration_test.go`)
com eventos inseridos, permissão de suporte só leitura. Web: Vitest do cliente e das telas;
Playwright 1440 e 360 px para Falhou, Parado e frescor.

## Aceite
`gen`, `lint-backend`, `test-backend`, `lint-web`, `test-web` (`VITEST_MAX_WORKERS=2` se precisar)
e Playwright das telas de lote verdes. Nenhuma migração nova (os índices da E03 bastam; se não,
parar e justificar).
