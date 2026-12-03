# E03 — Registro de tentativas e falhas da recepção bruta

## Objetivo
Registrar na central **cada operação da recepção** (reserva, envio de conteúdo,
conclusão, autorização de captura) com resultado e código curto de falha, para o QG
mostrar "Falhou"/"Parado" (E04 consome). Hoje só há estado `reserved/uploading/
raw_received` e um contador de taxa.

## Atenção ao nome
**`core.raw_reception_attempts` já existe** (migração 00030) e é só o contador de
120 operações por minuto por dispositivo. **Não alterar.** A nova tabela é
`core.raw_reception_events`.

## Fora de escopo
API HQ e QG (E04), agente, processamento (`salesingest`), eventos para chamadas
barradas pelo limite de 120/min (o contador já cobre; **não registrar** para não
virar vetor de inundação).

## Leitura obrigatória (≈ 600 linhas)
| Arquivo | Faixa |
|---|---|
| `internal/server/rawreceive/service.go` | inteiro (357). Erros no topo, `charge` 64, `policy` 86, `Reserve` 134, `Upload` 262, `Complete` 321 |
| `internal/server/rawreceive/window.go` | inteiro (≈60), `CaptureAuthorization` |
| `migrations/control/00030_raw_reception.sql` | inteiro |
| `internal/server/db/control/queries/` | listar; abrir um arquivo de exemplo de INSERT |
| `sqlc.yaml` | inteiro |
| `internal/server/salesingest/store_integration_test.go` | só o cabeçalho (build tag e preparação do PostgreSQL) |
| `internal/server/httpapi/raw_receiver.go` | `grep -n "rawreceive\.Err"` (mapeamento de erros HTTP) |

## Mudanças
1. **Migração** `migrations/control/00036_raw_reception_events.sql` (somente aditiva):
   `core.raw_reception_events(id bigserial PK, occurred_at timestamptz default
   clock_timestamp(), tenant_id uuid, store_id uuid, device_id uuid, request_id uuid
   NULL, reception_id uuid NULL, step text CHECK (step IN ('capture_authorization',
   'reserve','upload','complete','inspect')), outcome text CHECK (outcome IN ('ok',
   'refused','error')), code text CHECK (code ~ '^[a-z0-9_]{1,40}$'), duration_ms int
   CHECK (duration_ms >= 0))`. Índices `(device_id, occurred_at DESC)` e
   `(tenant_id, store_id, occurred_at DESC)`. `GRANT SELECT, INSERT` a `crmf_core`;
   **sem UPDATE/DELETE**. Sem colunas de payload, token, hash ou texto livre.
2. **sqlc**: `internal/server/db/control/queries/raw_events.sql` com `InsertRawEvent` e
   uma consulta de leitura por dispositivo (últimos N), regenerar com
   `python scripts/tasks.py gen`.
3. **Receptor**: função interna `record(ctx, step, started, err, ids...)` chamada ao fim
   de `CaptureAuthorization`, `Reserve`, `Upload`, `Complete` e `Inspect`. Mapeia erro →
   `outcome` e `code` fixo: `ok`, `denied`, `invalid`, `conflict`, `not_found`,
   `hash_mismatch`, `size_mismatch`, `window_invalid`, `policy_denied`, `internal`.
4. **Gravação independente**: o evento é gravado em **transação própria**, depois do
   resultado, como já faz `charge`. Falha ao gravar o evento **nunca muda o resultado**
   da operação (log interno sem dados sensíveis).

## Testes
- Integração (PostgreSQL descartável, padrão do cabeçalho de `store_integration_test.go`):
  1. reserva ok → evento `reserve/ok`; 2. envio com hash divergente → `upload/refused/
  hash_mismatch` e a recepção **não** avança; 3. janela fora da política →
  `reserve/refused/window_invalid`; 4. conclusão ok → `complete/ok`; 5. falha ao gravar o
  evento (simular, p.ex. revogando INSERT) não altera o resultado HTTP; 6. a tabela
  rejeita UPDATE e DELETE pelo papel `crmf_core`.
- Unitário: tabela de mapeamento erro → `code`; nenhum `code` fora do regex.

## Aceite
`make lint-backend test-backend integration` verdes; migração 00036 testada, **não
aplicada**; contrato HTTP do receptor inalterado (nenhum teste existente muda).

## Armadilhas
- Ordem de escrita: o evento vem **depois** do commit da operação; não pode estar na
  mesma transação que `reserve`/`upload` (um rollback apagaria a falha).
- `request_id` e `reception_id` podem ser nulos (falha antes de existirem).
- Retenção: sem purga nesta etapa; registrar em `docs/design` a necessidade (E18).
