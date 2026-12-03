# E08 — Central aceita lotes delta (inclui E07: histórico pelo plano)

## Objetivo
Ligar na central o caminho do modo delta, de ponta a ponta no servidor:
1. **Política v2 com janela pelo histórico do plano** (era a E07): anúncio v2 `mode=delta`
   aceito quando `window_from ≥ history_from` (mesma conta da `app.DevicePolicy` da E02) e
   `window_to ≤ hoje` (fuso `America/Sao_Paulo`, relógio do PostgreSQL). v1 continua exatamente
   como hoje (hot = hoje, cold = ontem). `mode=snapshot` continua recusado (fica para E15).
2. **Processamento v2** grava pelo `salesingest.ApplyRows` (E06), **uma única vez por lote**.
3. **Caminho curto** `POST /v1/batches/inline`: reserva + conteúdo + processamento + recibo
   numa chamada, idempotente pela `Idempotency-Key`.

## Fora de escopo
Cliente do agente (E09), ciclo do agente (E12), snapshot/reparo (E15), backfill (E16),
ativação na VPS (gateway e captura ficam desligados; a rota entra só no Caddyfile candidato).

## Base e leitura (≈ 1.500 linhas)
Base `1ac83a7`. Leia: `internal/server/rawreceive/service.go`, `window.go`, `events.go`,
`internal/server/salesingest/received.go`, `apply.go`, `decode.go`, `row.go`,
`internal/server/httpapi/raw_receiver.go`, `internal/server/app/device_policy.go`
(`DevicePolicy`/`HistoryFrom`), `internal/batchmeta/announcement.go`,
`migrations/control/00036_raw_reception_events.sql`, `migrations/tenant/00003_sales_ingestion.sql`,
`deploy/vps/Caddyfile.device-pipeline`, `api/ingest.openapi.yaml` (rotas `/v1/batches*`).

## Contrato do caminho curto (normativo; a E09 implementa o cliente contra ele)
`POST /v1/batches/inline`
- Cabeçalhos: `Authorization: Bearer <token de dispositivo>`, `Idempotency-Key: <uuid>`,
  `Content-Type: application/octet-stream`, `X-CRMF-Announcement: <base64url sem padding do
  JSON canônico do anúncio v2>` (o JSON decodificado ≤ 4096 bytes, validado por `batchmeta.Decode`).
- Corpo: Parquet bruto (`rawsales`), 1 byte a **256 KiB**, SHA-256 e tamanho iguais aos do anúncio.
- 200: mesmo JSON de `rawprotocol.Processing` usado em `/v1/batches/{id}/processing`
  (recibo + `processed=true`).
- Repetir com a mesma chave **e** o mesmo anúncio devolve o mesmo resultado, sem reaplicar.
  Mesma chave com anúncio diferente → 409 (conflito), como a reserva atual.
- Erros com os mesmos tipos/problem+json do receptor atual; nenhuma mensagem com dado bruto.
- Conta no limite de 120 operações/min por dispositivo como uma operação.

## Regras de dados do delta
- Linhas: `filial_id` = loja vinculada, `movment_id` canônico, sem duplicata, `movment_id ≤
  watermark_to`; **sem limite inferior** (a sobreposição do agente relê IDs já enviados).
- `data_hora` de cada linha dentro de `[window_from, window_to]` (dias locais).
- Contagem, tamanho e SHA-256 do corpo conferem com o anúncio.
- **Aplicar uma única vez**: o lote (`batch_id` da reserva interna) é registrado em
  `ingested_sales_batches` **na mesma transação** de `ApplyRows`. Lote já registrado com o mesmo
  SHA → devolve o relatório gravado, sem reaplicar; SHA diferente → conflito. Refatore
  `ApplyRows` para ter uma variante interna que recebe a transação (a pública continua igual).
- **Ordem**: documente no código que a ausência de regressão depende de (a) aplicação única por
  lote (aqui) e (b) envio de um lote por vez por loja no agente (E12). Não invente sequência nova.

## Mudanças
1. `rawreceive`: política v2 (janela pelo histórico) em arquivo novo; `policy` despacha por versão.
2. `rawreceive` + `salesingest`: `Inline(...)` no serviço; `Receiver.Process` despacha v1 →
   `Import` (inalterado) e v2 → decodificação delta + `ApplyRows` com registro único.
3. Eventos (E03): passo novo `inline`. **Migração `control/00037_raw_event_inline_step.sql`**,
   aditiva, trocando a CHECK de `step` para incluir `inline`. Down irreversível. Não aplicar.
4. HTTP: rota `/v1/batches/inline` no listener de máquina; limites de corpo e cabeçalho.
5. OpenAPI de ingestão: rota e cabeçalhos; `gen`; commitar só gerados de ingestão.
6. `deploy/vps/Caddyfile.device-pipeline`: incluir `/v1/batches/inline` no `@batch_machine`
   (arquivo **candidato**, não ativa nada na VPS).
7. Documentação curta em `docs/implementation/` de como atualizar as redes existentes para a
   tenant 00004 (rodada de provisionamento idêntico, conforme `tenant-provisioning.md`), sem
   executar nada.

## Testes
- Unitários: janela v2 (limites de histórico de 1, 6 e 12 meses; amanhã recusado; v1 intacto;
  snapshot recusado); decodificação delta (fora da janela, acima de `watermark_to`, filial errada,
  duplicata, SHA/tamanho errados).
- Integração (harness `bash tests/integration/sales-ingestion.sh`, que já roda no Windows):
  inline feliz grava fatos e agregado; mesma chave 10× = um registro, mesmos fatos; mesma chave
  com anúncio diferente = 409; dois lotes delta sobrepostos convergem; cancelamento via delta
  some do agregado; evento `inline` registrado; rede ainda na tenant 3 → erro claro (sem 500 mudo).
- `gen`, `lint-backend`, `test-backend`, harness inteiro verde.

## Aceite
Tudo acima verde; v1 sem mudança observável (testes antigos intactos); migração 00037 testada em
PostgreSQL descartável e **não aplicada**.
