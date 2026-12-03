# E04 — implementação concluída; ressalva no gate Windows

## Feito
- Ramo `sync/e04-qg-falhas`, base `86b0ea2`, worktree exclusivo `crmf-e04`.
- Lotes: até 20 eventos mais recentes (ordem decrescente por instante/id), correlacionados por recepção ou requisição e restritos à mesma rede/loja/dispositivo. Último evento determina falha; recebimento durável/processamento não regridem. Parado após mais de 15 minutos sem evento, usando criação quando não há histórico.
- Frescor: GET `/v1/hq/stores/freshness?tenant_id=`, até 100 lojas e sinal `truncated`. Último envio significa `upload/ok`, não reserva, consulta ou autorização. Última falha histórica é preservada mesmo após sucesso. Intervalo efetivo considera override da assinatura; zero significa não informado.
- QG: Falhou/Parado nos filtros/tabela/legenda, cartões por loja, alerta após 3× intervalo conhecido, atualização do frescor a cada 30 s e idade a cada segundo, tentativas em ordem cronológica no detalhe e códigos em português com fallback literal.
- Contrato e gerados do app/SQL atualizados; nenhum gerado de ingestão modificado, nenhuma migração nova, nenhum acesso ao ERP ou serviço persistente.

## Validação
Com Go no PATH conforme o prompt e dependências instaladas com `pnpm --dir web install --frozen-lockfile`:
- `python scripts/tasks.py gen`: passou; gerados de ingestão sem diff.
- `python scripts/tasks.py test-backend`: passou (Go completo; Python 72 testes, 23 skips condicionais).
- `python scripts/tasks.py lint-web`: passou (oxlint, Prettier e TypeScript).
- `VITEST_MAX_WORKERS=2 python scripts/tasks.py test-web`: 37 arquivos, 228 testes passaram.
- `pnpm --dir web exec playwright test e2e/batches.spec.ts`: 2 passaram (1440/360 px, Falhou, Parado, frescor, detalhe e overflow).
- HTTP: compilação Linux `go test -p 1 -tags=integration -c -o .tools/e04/httpapi.test ./internal/server/httpapi`; execução de `TestHQBatchFailuresAndFreshness` passou em PostgreSQL 16.16 descartável, `--network none`, filesystem read-only e tmpfs, sem mounts de dados persistentes. Harness temporário fora do repo: cópia de `tests/integration/device-admin.sh`, trocando somente o filtro final para `^TestHQBatchFailuresAndFreshness$`. Imagem `postgres@sha256:cd0e9518bda5f2ea667ff84d22795d089720c883f288e215d97ce57437e8ef37`. Teste cobre acesso anônimo/tenant/suporte, correlação/isolamento/limite, estados, override e frescor sem confundir consulta com envio.
- `GOOS=linux python scripts/tasks.py lint-backend`: passou, zero issues (linter Windows v2.15.0 instalado em `.tools/bin` para execução nativa com análise do alvo Linux).

## Pendência / decisão do líder
`python scripts/tasks.py lint-backend` nativo Windows encontra QF1001 em `internal/agent/privatefs/parent_lease_windows.go:115`. A linha já existe idêntica em `86b0ea2` (confirmado via `git show`); não pertence à E04 e não foi alterada. Gate Windows permanece com essa ressalva; decidir correção separada antes do aceite integral. Sem deploy/push, sem migrações aplicadas fora da fixture. Nenhuma outra pendência funcional conhecida; suíte geral de integração/reception não executada nesta tarefa.

## Leituras extras à lista do prompt
- Ferramentas/instruções: skills `graphify/SKILL.md` e `caveman-commit/SKILL.md`; não há grafo existente, nenhuma geração de grafo executada.
- Ambiente/validação: `scripts/tasks.py`, `README.md` (1–120), `docs/runbooks/local-development.md` (1–120), `docs/data/README.md`, `web/playwright.config.ts`, `.golangci.yml` (busca pontual), scripts `tests/integration/{sales-ingestion,device-admin,device-auth}.sh`.
- Definições/fixtures: `migrations/control/00030_raw_reception.sql`, `00036_raw_reception_events.sql`, `internal/server/rawreceive/events.go`, `internal/server/db/control/queries/networks.sql`, gerado `raw_events.sql.go`, testes HTTP `auth_integration_test.go` e `device_admin_integration_test.go` (1–150), `internal/server/deviceauth/raw_events_integration_test.go` (1–150), `web/apps/hq/src/stores-client.test.ts` (1–90).
- Buscas restritas por símbolos em `api`, `migrations/control`, `internal/server`, testes vizinhos e diffs/gerados; leitura pontual da linha preexistente de privatefs via Git. Tentativas de leitura de `queries/subscriptions.sql` e `batches-client.test.ts` antes de sua criação: arquivos inexistentes, sem conteúdo lido.
