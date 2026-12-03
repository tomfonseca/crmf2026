# E11 — entrega

- Worktree: `D:\Dev\casa\crmf-e11`; ramo: `sync/e11-checksum-ciclo`; base: `897353f`.
- `internal/shared/rawsales/checksum{,_test}.go`: CRC32 canônico, count/sum/xor e vetores fixos.
- `internal/agent/source/incremental.go`: núcleo transacional compartilhado de probe/delta e validação de linha; comportamento da E10 preservado.
- `internal/agent/source/cycle{,_test,_integration_test}.go`: ciclo único, checksums horários/diários e testes de falha sem resultado parcial.
- `internal/agent/source/hours{,_test}.go`: releitura das horas pedidas, ordenação temporal, limite e lookahead validado.
- `internal/agent/source/incremental_integration_test.go`: extração da fixture E10 para reutilização, mantendo seu teste original.

## Validação

- `python scripts/tasks.py test-backend`: verde, incluindo todos os pacotes Go e 72 testes Python (23 skips pelos gates existentes); repetido após geração.
- `python scripts/tasks.py lint-backend`: somente QF1001 preexistente em `internal/agent/privatefs/parent_lease_windows.go:115`; exceção expressamente aceita pela spec, arquivo não alterado.
- Etapas posteriores do lint executadas separadamente: `python scripts/check_connector_sql.py` e `terraform fmt -check -recursive infra`, verdes; `git diff --check`, verde.
- `CRMF_AGENT_SOURCE_FIXTURE=1 go test ./internal/agent/source -run 'Test(IncrementalMariaDB|CycleMariaDB)$' -count=1 -v`: ambos verdes; fixture descartável removida pelo cleanup.
- Fixture E11: 1.924 linhas sintéticas, duas filiais, três horas de D0 e dias adjacentes; CRC MariaDB = Go para cada linha; totais Go = MariaDB; cancelamento muda somente sua hora; EXPLAIN do checksum com `type=range`, `key=filial_id`.
- `ReadCycle`: **33,3229 ms** em execução local da fixture (960 linhas em D0 da filial selecionada; delta de 72 linhas), medidos apenas ao redor da chamada, sem provisionamento.
- `go test ./internal/agent/source ./internal/shared/rawsales`: verde; testes da E10 e de CaptureLocal permanecem verdes no conjunto completo.
- `pnpm --dir web install --frozen-lockfile` e `python scripts/tasks.py gen`: verdes; nenhum arquivo gerado/contrato/lockfile mudou.
- Tentativa adicional `go test -race ./internal/agent/source ./internal/shared/rawsales`: indisponível neste ambiente, pois `-race requires cgo`; não faz parte do aceite obrigatório.

## Decisões e limites

- O sentinel SQL é `0x5C4E` (texto literal backslash-N), independente de escapes de SQL_MODE. Pela definição normativa, NULL e texto literal `\N` têm o mesmo CRC; vazio permanece distinto. CRC não é prova criptográfica.
- Total diário é a composição dos grupos horários no mesmo snapshot (contagens/somas somadas, XOR combinado); horas vazias não são materializadas.
- Entradas inválidas são recusadas antes de abrir sessão; listas vazias de dias/horas são no-op. Dias mantêm a ordem solicitada; horas repetidas são deduplicadas e ordenadas.
- `ReadHours` retorna no máximo o limite e valida uma linha adicional; `MaxID` é o maior ID retido, não o último em ordem temporal.
- Sem alterações na web, migrações, serviço, fila, envio, central ou MSI; sem push/deploy/acesso ao ERP real. Nenhuma decisão de escopo pendente.

## Leituras extras (além das faixas obrigatórias)

- `internal/agent/source/diagnose.go:142–271` (ciclo de sessão, segurança e metadata); `capture.go:61–157` (validação/paginação); `diagnose_test.go` (driver falso e fixture); trecho inicial de `incremental_test.go` até a linha 180 (reuso e invariantes dos testes).
- `internal/storetime/window.go` (limites civis/DST); definição do alias `Row` em `internal/agent/spool/spool.go` via busca restrita.
- `scripts/tasks.py:1–115,146–181` (ferramentas/gates/geração); buscas pontuais em `scripts/check_connector_sql.py`; `.golangci.yml`; `web/package.json` (dependências do gerador); `docs/data/README.md` (separação de evidência real).
- Skills locais `graphify/SKILL.md` e `caveman-commit/SKILL.md`; sem construção de grafo ou leitura de evidência privada, pois a implementação usa apenas o contrato normativo e fixtures sintéticas autorizadas.
