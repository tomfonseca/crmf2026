# E06 — execução bloqueada na preparação

## Feito

- Worktree criado em `D:\dev\casa\crmf-e06`, ramo
  `sync/e06-linhas-idempotentes`, base `ceb49d6`.
- Ferramentas verificadas: Go `go1.27.4 windows/amd64` (PATH indicado
  pelo prompt), pnpm `10.29.3`, Docker Engine `29.9.2`.
- Lidos os arquivos obrigatórios do pacote, migrações e harness, além
  das faixas `Item`/`Summarize` de `internal/salesbatch/sales.go`.
- Nenhuma implementação, migração ou alteração dos testes existentes feita.

## Bloqueio

O harness exige a imagem local
`sha256:e1e9c270edcb6932a13b8daab656a14e939b1420dbe230a5bf9f6ee1149e82ea`.

Comandos executados:

```sh
docker image inspect sha256:e1e9c270edcb6932a13b8daab656a14e939b1420dbe230a5bf9f6ee1149e82ea --format '{{.Id}}'
# No such image

docker pull postgres@sha256:e1e9c270edcb6932a13b8daab656a14e939b1420dbe230a5bf9f6ee1149e82ea
# not found
```

O identificador passado diretamente ao `docker run` pode ser um ID de
configuração local, não um digest de manifesto publicável. A tentativa de
resolvê-lo como manifesto no repositório oficial `postgres` falhou. Não foi
baixada outra imagem, alterado o harness ou usado banco/container existente.

É necessário disponibilizar a imagem exata por arquivo autorizado ou informar
sua referência de registro com RepoDigest que produza o ID exigido. Se a intenção
for trocar a imagem do harness, essa mudança precisa de orientação do líder.

## Falta

Toda a implementação E06: migração 00004, hash e vetores, extração do mapeamento,
`ApplyRows`, testes unitários e de integração. Depois executar
`python scripts/tasks.py gen lint-backend test-backend` e
`bash tests/integration/sales-ingestion.sh`. Nenhum desses testes foi executado;
não há aceite técnico da etapa.

Atenção para a retomada: `Provisioner.grants` concede UPDATE/DELETE em todas as
tabelas do tenant após as migrações e também por default privileges. A proteção
somente-anexação do histórico precisa continuar eficaz nesse fluxo; a migração
00003 não contém grants explícitos. Validar com papel de aplicação não proprietário.

## Leituras extras

- `CRMF — Spec de implementação (fase 1).md`, faixas 1–220 (contexto e convenções;
  houve truncamento na saída conjunta, com releitura 1–62).
- `docs/data/README.md` (não foram criadas regras novas de ERP).
- `internal/server/salesingest/decode_test.go`.
- `internal/linxbig/soldmap/map.go`.
- `internal/server/tenancy/provision.go`, linhas 310–384.
- `tests/integration/device-auth.sh`.
- `deploy/postgres/10-app-roles.sql` (somente leitura).
- `scripts/tasks.py` (saída conjunta truncada; não usado para executar tarefas).
- Buscas restritas de grants em migrações/tenancy e do identificador da imagem
  em `tests/integration`, `deploy`, `docs/runbooks`.

Nenhum acesso ao ERP, a `E:\crmf\db`, ao container `crmf-local-db-1`, deploy,
push ou aplicação de migração. O único arquivo criado é este estado.
