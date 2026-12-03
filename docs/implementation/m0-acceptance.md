# M0 — Registro de avaliação e aceite

## Resultado

**M0 encerrado formalmente por aceite explícito do usuário, com ressalvas.**

Após conhecer as evidências e as duas pendências abaixo, o usuário determinou
**“feche formalmente”**. O encerramento foi registrado em **26/11/2026, 17:20 UTC**,
restrito ao M0 e por exceção aos requisitos não demonstrados neste aceite.
Isso não declara atendimento integral ao rito da seção 13.3 da spec.

Os itens 10–12 da lista continuam ignorados por solicitação do usuário: não foram
alteradas proteções de branch, revisados PRs ou realizados merges. O aceite do
marco não é registrado como aprovação de PR e não reescreve os critérios da spec.

- Verificação: **26/11/2026, 17:17 UTC**.
- Revisão técnica de referência: `b3151addf5f61695266af53fc3bb7df75a6f50a0`.
- Branch: `feat/auth-recovery-request-queue`.
- PR de referência: [#27](https://github.com/tomfonseca/crmf2026/pull/27), aberto e sem revisões aprovadas na consulta.
- Este registro não é uma revisão de código nem uma aprovação do PR.

## Critério normativo

A seção 13.3 da [spec de fase 1](<../../CRMF — Spec de implementação (fase 1).md>)
exige, para cada marco, **PR aprovado, CI verde e demonstração do critério**.
Para M0, o critério é: **`make dev` sobe tudo localmente e o CI passa**.

Proteção de `main` e merge não são acrescentados como requisitos de aceite M0.
A aprovação de PR é exigida expressamente pela spec e não foi realizada.
Ela é uma exceção expressamente registrada neste encerramento por decisão do
usuário, não um critério tecnicamente atendido nem uma dispensa para outros marcos.

## Evidências técnicas

| Entrega M0 | Evidência |
| --- | --- |
| Repositório e comandos | Monorepo Go/React, `Makefile` e executor multiplataforma `scripts/tasks.py` |
| Ambiente local | `compose.yaml`; serviços de fundação em execução; verificações HTTP abaixo |
| CI | Jobs `foundation`, `dashboard-demo` e `windows` concluídos com `success` na revisão de referência |
| Contratos OpenAPI | `api/app.openapi.yaml`, `api/ingest.openapi.yaml`; geração e ausência de diff verificadas pela CI |
| Goose | Migrações e executor em `migrations/` e `internal/server/migrate/`; integração aprovada pela CI |
| Terraform base de hml | `infra/bootstrap/`, `infra/envs/hml/` e `infra/modules/foundation/`; formatação incluída na CI; nenhum recurso Azure provisionado neste aceite |

Execuções consultadas:

- [CI — foundation e dashboard-demo](https://github.com/tomfonseca/crmf2026/actions/runs/45863197829).
- [CI — Windows](https://github.com/tomfonseca/crmf2026/actions/runs/45863197956).

No job `foundation`, passaram geração, verificação dos arquivos gerados,
`make lint test build agent`, `make integration`, captura de e-mail sintética,
`make security`, builds das imagens e verificações Trivy configuradas.

## Demonstração local não destrutiva

As seguintes requisições sem credenciais retornaram o status esperado:

| Verificação | Status |
| --- | --- |
| `http://localhost:8080/healthz` | 200 |
| `http://localhost:8080/readyz` | 200 |
| `http://localhost:5173/` — QG | 200 |
| `http://localhost:5174/` — Dash | 200 |
| `http://localhost:18080/realms/crmf/.well-known/openid-configuration` — legado | 200 |
| `http://localhost:18025/readyz` — captura local opt-in | 200 |
| `http://localhost:8080/v1/me` — sem sessão | 401 |
| `http://localhost:8080/v1/hq/me` — sem sessão | 401 |

Postgres, MariaDB sintético, Azurite e Keycloak constavam como `healthy`.
API, worker, QG e Dash constavam em execução. Os processos opt-in de
provisionamento e captura de recuperação também estavam em execução.
Keycloak é uma dependência legada, não a autenticação atual do aplicativo.

Esta consulta comprova o estado do ambiente já iniciado. **Não foi reexecutado
`make dev` nem demonstrado um arranque a frio nesta avaliação**, pois o comando
base pode recriar a API sem os overlays de autenticação e recuperação ativos.
Não se apresenta o smoke HTTP como prova de uma nova execução desse comando.

## Deliberação de encerramento

- [x] Entregas estruturais M0 identificadas.
- [x] CI verde confirmada na revisão de referência.
- [x] Serviços locais e endpoints verificados sem alterar o ambiente.
- [x] Ressalvas apresentadas ao usuário antes da decisão.
- [x] Encerramento formal determinado explicitamente pelo usuário.
- [x] Item **13 — Registrar aceite formal do M0** concluído neste registro.

Exceções aceitas exclusivamente para este encerramento:

1. **Sem nova demonstração de `make dev`/arranque a frio.** A evidência local é
   do ambiente já iniciado; não se declara realizada a demonstração faltante.
2. **Sem aprovação de PR.** A instrução de ignorar revisão e merge permanece;
   este registro não cria aprovação de código nem altera o estado dos PRs.

O M0 fica **encerrado com ressalvas por decisão do usuário**, não como cumprimento
integral sem exceções dos critérios normativos. Esta decisão não encerra M1,
não comprova prontidão de produção e não dispensa critérios de marcos seguintes.

## Limites preservados

Nenhum serviço foi reiniciado ou reconfigurado; nenhum bootstrap, reset de
conta, cadastro de autenticador, alteração de custódia ou migração foi executado.
A base ERP restaurada, seus volumes e suas credenciais não foram acessados.
Não houve deploy, recurso pago, revisão de PR, merge ou alteração de proteção de
branch. A API pública permanece em manutenção; M1 e os demais marcos não são
aceitos por este registro.
