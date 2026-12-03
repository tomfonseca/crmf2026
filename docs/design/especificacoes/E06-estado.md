# E06 — implementada; aceite global do harness pendente

## Ramo e escopo

Worktree `D:\dev\casa\crmf-e06`, ramo `sync/e06-linhas-idempotentes`,
base `ceb49d6`. O bloqueio inicial da imagem foi superado pela autorização
posterior: usar `postgres:16-bookworm` por digest em cópia temporária do harness.

## Implementado

- `migrations/tenant/00004_source_sale_rows.sql`: origem por loja/movimento,
  array JSONB de exatamente 12 textos/null, hashes SHA-256, proveniência,
  índice por dia, histórico somente-anexação e Down irreversível.
- `internal/shared/rawsales/version.go` e `version_test.go`: serialização
  inequívoca por marcador NULL/texto e tamanho uint64 big-endian, vetores fixos.
- `internal/server/salesingest/row.go` e `row_test.go`: mapeamento puro extraído
  de `Decode`, com tabela comparando os resultados. Sem novas regras de ERP.
- `internal/server/salesingest/apply.go`: validação prévia, transação única,
  advisory lock por loja, aplicação idempotente, trilha de mudanças, substituição
  dos fatos alterados e reprojeção integral dos dias antigo/novo; recupera também
  a data de fatos criados apenas por `Import`. Não fabrica cobertura.
- `apply_integration_test.go` e `apply_limits_integration_test.go`: repetição
  10 vezes, sobreposição invertida, isolamento de loja, cancelamento/restauração,
  mudança de dia, remoção de dia vazio, rejeição de lote inválido, rollback de
  persistência, histórico restrito, correção após Import, 1.000 linhas,
  concorrência, constraints JSONB e Down irreversível.
- `internal/server/tenancy/provision.go`: revogação de UPDATE/DELETE/TRUNCATE do
  histórico após os grants abrangentes do provisionador. A migração revoga os
  grants herdados dos default privileges de tenants existentes; trigger impede
  mutação mesmo diante de grant abrangente posterior.

`Import`, `store.go`, testes preexistentes e harness versionado intocados.
`Decode` apenas delega a validação/mapeamento de linha extraídos, mantendo
framing, janela, rejeição de duplicatas e resultado. Sem wiring HTTP/v2.

Hash indica igualdade, não ordem temporal: versões diferentes do mesmo
movimento são last-applied-wins, pois a assinatura da biblioteca não fornece
versão monotônica de origem. Sobreposições com versões iguais são comutativas;
proveniência mantém o primeiro lote observado e o último que alterou a linha.
Repetições inalteradas não atualizam fatos, agregados, trilha ou timestamps.

## Ferramentas e comandos

Go `go1.27.4 windows/amd64`, pnpm `10.29.3`, Docker Engine `29.9.2`.
PATH usado: `/d/dev/casa/crmf/.tools/go/bin:$PATH`.

- `pnpm --dir web install --frozen-lockfile`: passou, sem mudança no lockfile.
  Necessário para o gerador OpenAPI TypeScript; a primeira tentativa de `gen`
  falhou por ausência de node_modules, depois foi repetida com sucesso.
- `python scripts/tasks.py gen`: passou (repetido após todos os testes novos).
  Nenhum gerado teve alteração de conteúdo; web não foi modificada.
- `python scripts/tasks.py test-backend`: passou (Go e 72 testes Python,
  23 skips previstos; repetido após as alterações finais).
- `python scripts/tasks.py lint-backend`: somente QF1001 preexistente em
  `internal/agent/privatefs/parent_lease_windows.go:115`, exceção autorizada.
- `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run
  --timeout 5m --new-from-rev=ceb49d6`: passou, zero issues.
- Mesmo lint com `--build-tags integration --new-from-rev=ceb49d6
  ./internal/server/salesingest/... ./internal/shared/rawsales/...`: passou.
- `git diff --check`: passou.

O executor tasks.py aceita um alvo por chamada; a tentativa inicial de passar
`lint-backend test-backend` juntos exibiu usage. Os alvos foram executados
individualmente. Uma tentativa extra de lint via `go run` com GOOS=linux não
pôde executar o binário Linux no Windows; o lint com tag integration foi
executado com sucesso no host, e os testes Linux rodaram no container.

## Integração descartável

```sh
docker pull postgres:16-bookworm
docker image inspect postgres:16-bookworm --format '{{index .RepoDigests 0}}'
```

Digest usado nas duas execuções completas do harness:
`postgres@sha256:cd0e9518bda5f2ea667ff84d22795d089720c883f288e215d97ce57437e8ef37`.

Versão conferida com container descartável sem rede e `postgres --version`:
`PostgreSQL 16.16 (Debian 16.16-1.pgdg12+1)`.

Cópia criada com `mktemp /tmp/e06-sales-ingestion-XXXXXX.sh`, substituindo
**somente** a linha `image=`. Executada a partir do worktree com:

```sh
bash -c 'source "$1"' tests/integration/sales-ingestion.sh "$tmp"
```

O argumento zero preserva o caminho original usado por `dirname "$0"`;
o conteúdo do harness temporário não precisou alterar o `cd`. A cópia foi
removida após a execução. Mantidas as restrições de rede, mounts somente-leitura,
usuário não-root, limites e PostgreSQL em tmpfs do harness original.

Resultado final:

| Suíte | Resultado |
|---|---|
| archive | PASS, 11 testes de topo |
| processing | PASS, 16 testes de topo; inclui os 8 novos de integração E06 |
| reception | FAIL, 50 testes de topo passaram e 11 falharam |

As falhas de reception começam com `raw reception outside enabled policy`;
o teste TLS recebe HTTP 403 `raw_policy_denied`. Há também falhas de transferência
não confirmada. O harness completo retorna código 1; não se declara aceite verde.

Para isolar regressão, foi recompilada a suíte reception com Go overlay externo
restaurando os dois arquivos preexistentes alterados (`salesingest/decode.go` e
`tenancy/provision.go`) para o conteúdo de `ceb49d6`, sem trocar arquivos no
worktree. O binário foi executado no mesmo fixture descartável e digest:
**as mesmas 11 falhas de topo**, pelos mesmos motivos. O receptor não chama a
biblioteca ApplyRows nova. Não foi alterado seu código/política para contornar
as falhas. A causa da rejeição de política não foi diagnosticada nesta etapa.

Logs locais da rodada (fora do Git): `/tmp/e06-integration-final.log`,
`/tmp/e06-baseline.log`, `/tmp/e06-gen-final.log`, `/tmp/e06-test-final.log`,
`/tmp/e06-lint.log`, `/tmp/e06-lint-new.log`, `/tmp/e06-integration-lint.log`.

## Pendente para o líder

Avaliar as falhas preexistentes da suíte reception neste ambiente/imagem e
coordenar sua correção fora da E06. A biblioteca e seus testes estão concluídos;
o aceite global permanece pendente da suíte reception. Nenhuma migração foi
aplicada fora do PostgreSQL descartável.

## Leituras extras

Além das leituras obrigatórias do prompt:

- `CRMF — Spec de implementação (fase 1).md`, contexto/convenções, faixas 1–220
  (saída conjunta parcialmente truncada; releitura 1–62).
- `docs/data/README.md`.
- `internal/server/salesingest/decode_test.go` (inalterado).
- `internal/linxbig/soldmap/map.go`.
- `internal/linxbig/soldcore/project.go` e `source_values.go`.
- `internal/server/tenancy/provision.go`, linhas 310–384.
- `tests/integration/device-auth.sh`.
- `deploy/postgres/10-app-roles.sql`, somente leitura.
- `scripts/tasks.py` (saída conjunta inicialmente truncada), `.golangci.yml`,
  `sqlc.yaml`.
- `internal/server/deviceauth/raw_receiver_integration_test.go`, linhas 1–110,
  e `sales_ingestion_integration_test.go`, linhas 1–80, para delimitar as falhas.
- Buscas restritas de grants, versão de migração e imagem em migrations,
  tenancy, tests/integration, deploy e docs/runbooks; logs e diffs desta execução.

Sem acesso ao ERP, `E:\crmf\db` ou `crmf-local-db-1`; sem deploy ou push.
