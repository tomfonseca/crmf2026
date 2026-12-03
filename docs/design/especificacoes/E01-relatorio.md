# E01 — Entrega local

- Worktree: `D:\Dev\casa\crmf-e01`; ramo: `sync/e01-validacao-plano`; base: `cee1340`; sem push.
- Backend: `plan_policy.go` centraliza limites 10–86400 s, 1–12 meses e realtime até 30 s; catálogo e limites efetivos usam a regra, após overrides/normalização no segundo caso.
- Migração: `00035_plan_policy_bounds.sql`, três checks NOT VALID, consulta operacional no cabeçalho e Down irreversível. Nenhuma alteração de dados existentes.
- Contrato: `api/app.openapi.yaml`, Go `appcontract/generated.go` e TS `app.generated.ts` regenerados.
- Web: `Plans.tsx`, `PlanPresentation.tsx`, novo `plan-interval.ts`; segundos/minutos/horas, preservação exata de intervalo inalterado, labels curtos, histórico max=12 e dica não bloqueante de realtime.
- Testes: tabelas Go, HTTP POST/PUT com erro sanitizado, migração PostgreSQL, Vitest de conversão/preservação/dica e atualização dos seletores Playwright.
- `pnpm --dir web install --frozen-lockfile`: passou. Junctions locais gerados com `D:\dev` foram normalizados para `D:\Dev`, eliminando React duplicado no Windows; nenhuma configuração versionada foi alterada para isso.
- `python scripts/tasks.py gen`: passou; regeneração repetida e comparação dos gerados staged/working tree limpa.
- `python scripts/tasks.py lint-backend`: somente QF1001 preexistente em `internal/agent/privatefs/parent_lease_windows.go:115`, exceção expressamente autorizada; arquivo não alterado. Checagens seguintes executadas separadamente: `python scripts/check_connector_sql.py` e `terraform fmt -check -recursive infra`, ambas passaram.
- `python scripts/tasks.py test-backend`: passou na repetição (Go completo + Python: 72 testes, 23 skips previstos); primeira execução concorrente teve timeout SCM preexistente, não modificado.
- `python scripts/tasks.py lint-web`: passou (oxlint, Prettier, TypeScript).
- `VITEST_MAX_WORKERS=2 python scripts/tasks.py test-web`: 36 arquivos / 216 testes passaram. Sem limitar workers, dois testes de dispositivos excederam seus timeouts locais; nenhum desses testes foi alterado.
- `go test -tags=integration ./internal/server/httpapi -run 'Test(HQPlan|CatalogPagination|ConcurrentCatalog)' -count=1 -v`: 14 testes/subtestes passaram.
- `go test -tags=integration ./tests/integration -run 'TestEffective|TestControlConstraints' -count=1 -v`: 13 testes/subtestes passaram, incluindo política efetiva e migração.
- `pnpm --dir web exec playwright test e2e/plans.spec.ts e2e/plans-layout.spec.ts --workers=1`: 3 passaram. Execução concorrente com lint/Vitest teve timeout; repetição isolada passou.
- PostgreSQL 16 descartável: contêiner exclusivo `crmf-e01-policy-test`, dados em tmpfs, removido após testes; preservação de linha inválida anterior, constraints não validadas e rejeição de inserts/updates inválidos verificadas. Nenhuma migração em ambiente real.
- Fora: E02/agente/receptor/ERP/MSI, deploy, push, mudanças de assinatura além do cálculo efetivo. Anúncio v1 inalterado.
- Risco operacional esperado: políticas legadas inválidas falham fechadas em uso/edição; operador deve revisar a consulta antes de VALIDATE CONSTRAINT. Nenhuma decisão adicional de escopo.

## Leituras extras (além da lista da etapa)
- `CRMF — Spec de implementação (fase 1).md`; `scripts/tasks.py`; `compose.yaml` (somente preparação/isolamento de testes).
- `web/apps/hq/src/PlanPresentation.tsx`, `plans-client.test.ts`, `qg-layout.test.tsx` (campos reais e testes vizinhos).
- `web/vitest.config.ts`, `web/playwright.config.ts`, `web/e2e/plans.spec.ts`, `web/e2e/plans-layout.spec.ts` (execução e seletores).
- `internal/server/httpapi/plans_integration_test.go`, `plans.go`, `auth_integration_test.go:41–100`, `router.go:61–72` (fixture e formato sanitizado).
- `tests/integration/control_constraints_test.go`; `migrations/control/00034_device_installation_presence.sql` (padrões de integração e Down).
- `deploy/postgres/00-init.sql`, `deploy/postgres/10-app-roles.sql` (bootstrap sintético já existente, sem copiar credenciais para novos arquivos).
- Consulta pontual ao runtime instalado `web/node_modules/vitest/dist/chunks/*` para localizar `VITEST_MAX_WORKERS`; logs e snapshots locais das falhas para diagnóstico, não versionados.
