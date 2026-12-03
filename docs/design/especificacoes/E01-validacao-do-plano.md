# E01 — Validação do plano (intervalo, histórico, módulo realtime)

## Objetivo
Impor no catálogo de planos e no cálculo de limites efetivos três regras aprovadas:
1. `sync_interval_seconds` entre **10 e 86400**.
2. `history_months` entre **1 e 12**.
3. Intervalo efetivo **≤ 30 s exige o módulo `realtime`** habilitado (efetivo, depois
   dos overrides da assinatura).
Também a tela Planos do QG precisa permitir informar **segundos** (hoje só minutos).

## Fora de escopo
Entrega da política ao agente (E02), agente, receptor, qualquer mudança em assinaturas
além do cálculo de limites efetivos.

## Leitura obrigatória (≈ 700 linhas)
| Arquivo | Faixa |
|---|---|
| `internal/server/app/plans.go` | inteiro (264). `validatePlanDetails` na linha 80 |
| `internal/server/app/limits.go` | inteiro (160). `calculateLimits` na linha 81 |
| `internal/server/app/plans_test.go`, `limits_test.go` | inteiros (67 e 120) |
| `migrations/control/00002_identity_and_control.sql` | linhas 8–22 (`core.plans`) |
| `api/app.openapi.yaml` | linhas ≈ 1495–1520 (schema dos campos do plano) |
| `web/apps/hq/src/Plans.tsx` | `grep -n "parseMinutes\|syncLabel\|history" ` e faixas 570–600 e as de `parseMinutes`/`syncLabel` |
| `docs/implementation/effective-limits.md` | inteiro (curto) |
Não ler: `device_*`, `raw*`, agente, demais telas.

## Mudanças
1. **Regra única** em `internal/server/app` (função exportada ou compartilhada entre
   `validatePlanDetails` e `calculateLimits`): constantes `MinSyncIntervalSeconds=10`,
   `MaxSyncIntervalSeconds=86400`, `MaxHistoryMonths=12`, `RealtimeMaxIntervalSeconds=30`.
2. `validatePlanDetails`: aplicar as três regras; erro `ErrInvalidPlan`.
3. `calculateLimits`: após aplicar overrides, validar as mesmas regras sobre os valores
   **efetivos**; qualquer violação devolve `ErrInvalidPlan` (falha fechada). Overrides
   continuam rejeitando nulos e chaves desconhecidas, como hoje.
4. **Migração** `migrations/control/00035_plan_policy_bounds.sql`: constraints em
   `core.plans` com `NOT VALID` para não quebrar linhas existentes
   (`sync_interval_seconds BETWEEN 10 AND 86400`, `history_months BETWEEN 1 AND 12`,
   `sync_interval_seconds > 30 OR 'realtime' = ANY(modules)`). Incluir, no cabeçalho da
   migração, a consulta que lista linhas violadoras (para o operador revisar antes de
   `VALIDATE CONSTRAINT`). Down: irreversível, como as outras. **Não aplicar.**
5. **OpenAPI** `api/app.openapi.yaml`: `sync_interval_seconds` com `minimum: 10`,
   `maximum: 86400`; `history_months` com `minimum: 1`, `maximum: 12`. Documentar a
   regra do `realtime` na descrição. Regenerar (`python scripts/tasks.py gen`) e
   commitar os gerados (Go `appcontract` e cliente TS).
6. **QG** `Plans.tsx`: o campo de intervalo passa a ter valor + unidade (`segundos`,
   `minutos`, `horas`), preservando o comportamento de "não mudou, não reenviar"
   (hoje compara com `original/60`). `syncLabel` mostra `10 s`, `30 s`, `5 min`, `1 h`.
   Campo de histórico com `max=12`. Dica visual (não validação) quando intervalo ≤ 30 s e
   `realtime` desmarcado; **a validação autoritativa é a do servidor**. Textos em português.

## Testes
- Go: tabela de casos em `plans_test.go` e `limits_test.go`: 9 s e 86401 s recusados; 10 s
  e 86400 s aceitos; histórico 0 e 13 recusados, 1 e 12 aceitos; 30 s sem `realtime`
  recusado, com `realtime` aceito; 31 s sem `realtime` aceito; override que tira
  `realtime` de plano de 30 s recusado; override de histórico 13 recusado.
- Integração (padrão dos testes existentes de planos em `internal/server/httpapi/
  plans_integration_test.go`): POST/PUT com valores fora da faixa devolvem 400 com
  mensagem sem vazar detalhes.
- Web: Vitest para conversão valor+unidade (inclui 10 s e 30 s, e "não alterado") e
  Playwright existente da tela Planos continua verde.

## Aceite
`make lint-backend test-backend lint-web test-web` verdes; `git diff --exit-code` dos
gerados limpo; migração 00035 testada em PostgreSQL descartável (sobe e as constraints
rejeitam violações novas) e **não aplicada**; nenhum plano existente muda de
comportamento além de passar a ser validado nas próximas edições.

## Armadilhas
- A tela edita hoje em **minutos**; um plano de 30 s não pode virar 0 por divisão.
- `Modules` vem ordenado e compactado em `calculateLimits`: validar depois disso.
- Não relaxar a rejeição de chaves desconhecidas nos overrides.
