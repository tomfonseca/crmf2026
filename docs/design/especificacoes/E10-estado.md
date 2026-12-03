# E10 — estado da implementação

## Feito

- Worktree `D:\Dev\casa\crmf-e10`, ramo `sync/e10-leitura-incremental`, base `cee1340`.
- `internal/agent/source/incremental.go`: `Delta`, `Probe`, `ReadDelta` e variantes internas com injeção de `open`.
- Reuso de `readSource`: conexão limitada, transação RO/RR, privilégios somente-SELECT, metadados, índices e InnoDB. Revalidação do catálogo após a leitura e resultado somente após rollback confirmado.
- Delta por PK com páginas de até 200 linhas, sobreposição em IDs, validação estrita, cópia de RawBytes, um lookahead e descarte integral do resultado em erro.
- `MaxID` considera apenas linhas devolvidas, não o lookahead. Entradas negativas de `after`/`overlap` e limites fora de `1..spool.MaxRows` retornam `ErrConfig` antes de abrir conexão.
- `internal/agent/source/incremental_test.go`: mesmo driver falso usado pela captura; vazio, sobreposição, limites/paginação, buracos, IDs acima de 32 bits, probe, erros de validação, catálogo e rollback.
- `internal/agent/source/incremental_integration_test.go`: gate `CRMF_AGENT_SOURCE_FIXTURE=1`, sem build tag adicional; fixture MariaDB sintética descartável com imagem fixada, tmpfs, porta loopback aleatória, conta SELECT e identidade verificada antes de escrita/limpeza. Verifica EXPLAIN e ordem da loja sintética 4; não acessa ERP real.
- `CaptureLocal`, seus testes, dependências, OpenAPI e arquivos SQL/migrações intocados. Nenhum gerado alterado.

## SQL exato

```sql
SELECT MAX(movment_id) FROM gerente.movment FORCE INDEX (PRIMARY) WHERE filial_id=?
SELECT filial_id,movment_id,numlanc,data_hora,quanti_uni,preco_cad,valor_tot,oper,E_S,apagado,cancelado,produto_id FROM gerente.movment FORCE INDEX (PRIMARY) WHERE filial_id=? AND movment_id>? ORDER BY movment_id LIMIT ?
```

Delta: parâmetros loja, cursor `max(after-overlap, 0)`, tamanho da página (até 200; 1 para lookahead quando o limite foi alcançado). Páginas seguintes usam o último ID lido. Nenhum OFFSET.

EXPLAIN esperado do delta: `type=range`, `key=PRIMARY`. Para o probe, a medição da spec indica `Select tables optimized away`; não é tratado como garantia de completude.

## Validação executada

- Go `go1.27.4 windows/amd64`; pnpm `10.29.3`; Docker disponível. Nenhum acesso ao banco local protegido ou ERP.
- `go test ./internal/agent/source -run Incremental -count=1 -v`: passou nos testes unitários; integração sem opt-in fica pulada.
- `python scripts/tasks.py test-backend`: passou (Go completo e 72 testes Python, 23 skips de gates existentes). Uma primeira execução concorrente com a compilação do linter falhou; `go test ./...` e a repetição completa do alvo passaram.
- `python scripts/tasks.py lint-backend`: falha fora dos arquivos alterados, detalhada abaixo.
- `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run --timeout 5m ./internal/agent/source/...`: passou, zero achados.
- `go test ./internal/agent/source -count=1`: passou (93 testes/subtestes reportados pelo executor).
- `go test -tags=integration ./internal/agent/source -run '^$'`: compilação com tag de integração passou, sem executar testes.
- `git diff --check`: passou; diff contra `cee1340` confirma captura, driver falso, diagnóstico, arquivo do achado global e `go.mod`/`go.sum` intocados.
- `python scripts/check_connector_sql.py`: passou.
- `terraform fmt -check -recursive infra`: passou.
- Os alvos Python acima são exatamente os chamados pelo Makefile; `make` não está instalado no PATH.

## Falta / bloqueios / decisão do líder

- **Aceite global de lint pendente**: `internal/agent/privatefs/parent_lease_windows.go:115:33`, `staticcheck QF1001` (De Morgan). Arquivo não modificado nesta etapa; corrigir na linha de base ou orientar a rodada. Não ampliar a E10 para corrigi-lo.
- **Integração MariaDB reservada ao operador**, conforme a instrução. Não executada pelo implementador. Com a mesma imagem da fixture existente disponível, rodar no worktree:

  ```sh
  CRMF_AGENT_SOURCE_FIXTURE=1 go test ./internal/agent/source -run Incremental
  ```

  A fixture cria somente seu próprio banco sintético; não aceita DSN, credencial ou caminho do ERP real.
- Fora de escopo: checksum, spool, cursor persistido, ciclo/rede central, MSI, deploy e push. O máximo observado não prova completude; E11/E12 continuam responsáveis pela correção e integração.

## Nota sobre leitura

A leitura foi ampliada da lista inicial apenas para as definições do driver falso em `diagnose_test.go`, a preparação restante da fixture em `diagnose_integration_test.go` e `Makefile`/`scripts/tasks.py`, pois eram necessárias para reutilizar o driver, reproduzir a fixture segura e identificar os comandos equivalentes sem `make`. Motivo registrado na sessão antes da consulta.
