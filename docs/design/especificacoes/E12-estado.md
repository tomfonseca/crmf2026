# E12 — ponto de parada

## Retomada

- Worktree: `D:\Dev\casa\crmf-e12`.
- Ramo: `sync/e12-ciclo-continuo`; base: `8e35498`.
- Commit 1 (servidor): `72f458f685cadda94c774cb5673003e3adf069c0`.
- Sessão Pi: `01a23df9-6455-7657-b4ab-51debb7916fb` (OpenAI).
- **Entrega parcial: E12 não atende ao aceite integral.** Parada entre commits,
  por decisões de comportamento necessárias no algoritmo normativo, não por
  falta de Go/pnpm/Docker ou por limite de contexto.
- Antes do commit 2, obter decisão do líder sobre os dois bloqueios abaixo.
  A configuração/execução do agente permanece inalterada: ele ainda não anuncia
  `delta-sync-v1` nem executa captura contínua por essa autorização.

## Feito — commit 1

- `agentcontrol/capabilities.go`: um cabeçalho com lista de tokens conhecidos;
  desconhecidos, vazios, duplicados ou cabeçalhos repetidos voltam ao legado.
- `agentcontrol/protocol.go`: `capture_authorized=true` requer política estendida
  completa (history/realtime/intervalo não nulos), sem comandos/conector; o digest
  muda com a autorização e preserva os digests/bytes de observação existentes.
- `deviceauth/operational.go`: captura delta só com capacidade por requisição e
  `CRMF_DELTA_SYNC_ENABLED=1`; qualquer outro valor mantém o portão desligado.
- `app/device_policy.go`: consulta sob a sessão original; exige tenant trial/active,
  provisionamento ready, esquema >=4, assinatura trialing/active, módulo core efetivo,
  loja ativa America/Sao_Paulo e enrollment original paired com source_store>0.
  Critérios adicionais de loja/fuso/core seguem a admissão delta já existente.
- Contrato OpenAPI e clientes Go/TS regenerados; testes unitários e HTTP/TLS/PG.
- Nenhuma migração nova, mudança no endpoint inline ou instalação/deploy/push.

## Bloqueios normativos — decisões do líder

### 1. Sobreposição ocupa toda a página

`source.ReadCycle` chama `readDeltaTx`, que seleciona
`movment_id > max(watermark-overlap,0) ORDER BY movment_id LIMIT limit`.
Com watermark=1000, IDs 1..1001, K=1000 e limit=1000, retorna 1..1000 com
`Truncated=true`. O maior ID confirmado continua 1000. Repetir a mesma chamada
não alcança 1001: não existe cursor de leitura independente no algoritmo escrito.
A reconciliação horária pode ocasionalmente trazer o ID novo, mas não resolve a
paginação delta em geral nem o bloqueio 2.

**Decidir:** autorizar cursor de varredura separado do watermark confirmado e
aplicar overlap só na primeira página, ou separar a leitura de IDs novos da
sobreposição. A página seguinte não pode reutilizar W/K indiscriminadamente.
O watermark persistido continua avançando somente com recibo processed.

### 2. Uma hora maior que 1000 linhas não tem continuação

`source.ReadHours(day,hours,limit)` ordena por `(data_hora,movment_id)` e retorna
sempre o prefixo limitado; não aceita cursor. Uma hora com 1001 linhas produz as
mesmas primeiras 1000 a cada chamada/ciclo. Não confirmar a hora repete o prefixo;
confirmar o checksum completo após enviar só o prefixo perde a última linha.
Isso impede primeira execução integral, correções e retomada depois do teto de
lotes. Separar a chamada por hora não resolve uma única hora grande.

**Decidir:** permitir uma primitiva de paginação horária por chave composta e
estado durável de progresso/confirmação da hora, ou definir outra estratégia
limitada que prove cobertura. Definir como a leitura das páginas e o checksum
observado lidam com mutações entre snapshots, sem marcar como confirmado um
estado que não foi efetivamente enviado. Não remover os limites de memória/lote.

## Falta após as decisões

2. Migração local aditiva, estado/checkpoints e planejador puro com toda a matriz
   de testes normativa, incluindo páginas >1000 e retomada entre ciclos/restarts.
3. Integração no serviço: autorização antes do ERP, single-flight, pending antes
   de captura, inspection bloqueante/status, recibo antes do avanço, retenção 24h
   só inline processed, limites de tempo/lotes/disco; preservar cycle-arm.
4. E2E MariaDB sintético -> central, inserção/cancelamento/alteração, convergência
   dos fatos/agregados e **medição de tempo por ciclo**. Ainda não implementados.

Diagrama alvo (ainda não integrado):
`config autorizada -> inspection?/pending -> relógio ERP -> delta + horas ->`
`lote por dia -> PrepareInline -> SendInline -> processed -> checkpoint -> retenção`.

## Validação executada no worktree

Com PATH acrescido de `D:\Dev\casa\crmf\.tools\go\bin`:

- `pnpm --dir web install --frozen-lockfile`: OK (pnpm 10.29.3; Go 1.27.4).
- `python scripts/tasks.py gen`: OK; sqlc/oapi-codegen nas versões fixadas,
  binários de ferramentas copiados para `.tools/bin` ignorado deste worktree.
- `python scripts/tasks.py lint-backend`: OK, 0 issues; repetido após ajuste final.
- `python scripts/tasks.py test-backend`: OK; Go + Python (72, 23 skips previstos).
- `python scripts/tasks.py lint-web`: OK (inclui typecheck dos clientes gerados).
- `python scripts/tasks.py test-web`: OK, 37 arquivos/228 testes.
- `go test ./cmd/agent -count=3`: OK, 168 execuções no Windows.
- `bash tests/integration/sales-ingestion.sh`: OK, suítes archive/processing/reception,
  imagem por digest já corrigida em F2; sem cópia temporária necessária.
  Testes novos passaram em GET e POST para 18 cenários de capacidade/elegibilidade,
  além de duas variantes de vínculo original ausente/source_store nulo.
- Primeira execução do harness detectou erro no teste: tentativa de alterar
  source_store imutável (SQLSTATE 23514). Corrigido construindo reservas realmente
  sem source_store desde o início; nenhuma alteração em trigger/contrato.
- `TestDeviceInlineDeltaEndToEnd` existente passou (0,34 s no harness final), mas
  **isso não é tempo de ciclo E12**. Ciclos E12 ainda não foram medidos.
- Logs locais ignorados: `.tools/e12-*.log`; `git diff --check`: OK.
- PostgreSQL somente descartável/network-none do harness. ERP real/laboratório,
  `E:\crmf\db` e contêiner `crmf-local-db-1` não foram acessados.

## Leituras extras além da lista de P-E12

Necessárias para reaproveitar elegibilidade, fixtures, contratos e geração:

- `api/ingest.openapi.yaml` (faixas de config/capacidades e schemas próximos).
- `internal/server/rawreceive/{delta_policy.go,delta_policy_test.go}`.
- `internal/server/app/{stores.go:90-149,limits.go:1-100}`.
- `internal/server/deviceauth/service.go:175-239`.
- `internal/server/deviceauth/service_integration_test.go:1-120`.
- `internal/server/deviceauth/{policy_negotiation_integration_test.go,policy_integration_test.go}`.
- `internal/server/deviceauth/{delta_ingestion_integration_test.go:1-90,install_preflight_integration_test.go:1-55}`.
- `internal/shared/agentcontrol/{capabilities_test.go,policy_test.go,protocol_test.go}`.
- `internal/server/db/control/plans.sql.go:1-15`.
- `scripts/tasks.py`, `tests/integration/sales-ingestion.sh` e logs locais da validação.
- Spec geral da raiz para arquitetura/convenções; skills locais graphify,
  diagnosing-bugs, caveman-commit e writing-for-agents. Sem grafo existente;
  nenhuma geração/varredura de grafo foi feita.
