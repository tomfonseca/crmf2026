# Especificações executáveis — onda 1 (em paralelo)

Cada spec é **autocontida**: quem implementa lê só o que a spec lista e não precisa
do restante do repositório. Contexto de cada agente: **270 mil tokens**, então cada
spec traz um orçamento de leitura e um ponto de parada.

Visão geral e decisões: [../sincronizacao-continua.md](../sincronizacao-continua.md).
Lista completa de etapas: [../sincronizacao-continua-etapas.md](../sincronizacao-continua-etapas.md).

## Onda 1: as quatro etapas sem pré-requisito

| Spec | Etapa | Área | Toca em |
|---|---|---|---|
| [E01](E01-validacao-do-plano.md) | Validação do plano | central + QG | `internal/server/app/plans.go`, `limits.go`, `Plans.tsx`, `api/app.openapi.yaml`, migração 00035 |
| [E03](E03-eventos-de-recepcao.md) | Registro de tentativas e falhas | central | `internal/server/rawreceive`, `internal/server/db/control`, migração 00036 |
| [E05](E05-contrato-v2-do-anuncio.md) | Contrato v2 do anúncio | contrato | `internal/batchmeta`, `api/ingest.openapi.yaml`, `rawreceive/service.go` (3 linhas) |
| [E10](E10-leitura-incremental-erp.md) | Leitura incremental no ERP | agente | `internal/agent/source` (arquivo novo) |

### Por que são independentes

- Nenhuma depende do resultado de outra; nenhuma altera interface usada por outra.
- Migrações têm números reservados e distintos: **E01 = 00035**, **E03 = 00036**.
  Próximas (fora desta onda): E06 = 00037, E07/E15 em diante a partir de 00038.
- Única sobreposição de arquivo: `internal/server/rawreceive/service.go` (E03 envolve
  `Reserve`/`Upload`/`Complete`; E05 acrescenta uma checagem de versão em `policy`).
  Trechos diferentes; se rodarem juntas, fazer E05 antes de E03 ou resolver o merge.
- Geração de código: E01 regenera o contrato do app (`api/app.openapi.yaml`); E03
  regenera sqlc do control; E05 regenera o contrato de ingestão. Cada uma só commita
  os gerados do **seu** contrato (o CI falha com `git diff --exit-code`).

## Onda 2 (liberada pelas entregas aprovadas)

| Spec | Etapa | Base | Toca em |
|---|---|---|---|
| [E06](E06-linhas-de-origem-idempotentes.md) | Linhas de origem idempotentes | `ceb49d6` (E05) | `internal/server/salesingest` (novo `apply.go`), `rawsales/version.go`, migração **tenant 00004** |
| [E11](E11-checksum-e-ciclo-de-leitura.md) | Checksum e ciclo de leitura | `897353f` (E10) | `internal/agent/source`, `rawsales/checksum.go` |

E06 e E11 não compartilham arquivos entre si nem com E01/E03.

## Onda 3

| Spec | Etapa | Toca em |
|---|---|---|
| [E08](E08-central-aceita-delta.md) | Central aceita delta (inclui E07) | `rawreceive`, `salesingest`, `httpapi/raw_receiver.go`, OpenAPI de ingestão, migração control **00037**, Caddyfile candidato |
| [E09](E09-cliente-delta-no-agente.md) | Cliente delta, token em cache, repetição segura | `deviceclient`, `agent/transfer`, `agent/spool`, `agent/managed/auth.go` |
| [E13](E13-intervalo-do-plano-no-agente.md) | Intervalo do plano no agente | `cmd/agent/service*`, `agent/managed/state.go`, `operational.go` |

A E07 (histórico pelo plano) foi absorvida pela E08. E09 e E13 não tocam no servidor; E08 não toca
no agente. O contrato do caminho curto está na spec da E08 e copiado na E09.

### O que fica para depois (depende da onda 1)

E02 (depende de E01), E04 (E03), E06 (E05), E11 (E10), e as seguintes conforme a
lista de etapas.

## Regras comuns (valem para todas as specs)

1. **Orçamento de contexto.** Ler apenas os arquivos e faixas listados em "Leitura
   obrigatória". Para arquivos grandes use `sed -n 'A,Bp'`. Nunca `grep -r` na raiz
   (há `node_modules`); restrinja a `internal api migrations cmd`. Saída de testes
   com `| tail -40`. Leituras além da lista são **permitidas** quando necessárias para concluir com segurança (mesmo pacote, arquivos vizinhos, testes e definições de erro), sem varrer o repositório; registre cada leitura extra no relatório. Pare só se for ultrapassar o orçamento ou se faltar decisão de escopo ou de comportamento.
2. **Ponto de parada.** Ao passar de ~150 mil tokens usados sem concluir, pare, escreva
   o estado em `docs/design/especificacoes/<etapa>-estado.md` (feito, falta, bloqueios)
   e informe. Não tente comprimir o trabalho.
3. Nada de deploy, push ou aplicação de migração. Migração é **escrita e testada**
   contra um PostgreSQL descartável, nunca aplicada em ambiente real.
4. Não tocar no ERP real, em `E:\crmf\db` nem no contêiner `crmf-local-db-1`. Nenhuma
   senha em log, teste ou documento. Evidência real do ERP fora do repositório.
5. MSI fora do escopo.
6. Compatibilidade: agentes e centrais já instalados continuam funcionando (anúncio v1).
7. Antes de entregar: `make lint-backend test-backend`; se tocar na web,
   `make lint-web test-web`; se mudar OpenAPI/SQL, `python scripts/tasks.py gen` e
   commitar os gerados; se não houver Go/pnpm no ambiente, **parar e avisar** em vez
   de entregar sem rodar.
   **No Windows `make` não existe**: use `python scripts\tasks.py <alvo>` com os mesmos nomes (`lint-backend`, `test-backend`, `lint-web`, `test-web`, `gen`, `integration`, `build-backend`, `build-web`). O `Makefile` só repassa o alvo a esse script.
8. **Bloqueio parcial.** Ferramenta, imagem ou serviço faltando bloqueia **só o passo que
   depende dele**: implemente e valide o resto, e pare apenas nesse passo.
9. **Imagens Docker.** Os scripts `tests/integration/sales-ingestion.sh` e `agent-portable.sh`
   fixam um ID local que não existe mais. Até a tarefa F2 corrigir, rode uma **cópia temporária
   fora do repositório** trocando só `image=` por
   `postgres@sha256:cd0e9518bda5f2ea667ff84d22795d089720c883f288e215d97ce57437e8ef37`
   (postgres:16-bookworm, PostgreSQL 16.16). A suíte `reception` tem 11 falhas preexistentes
   até a tarefa F1 corrigir o fixture.
10. **Relatório final** (máximo 30 linhas): o que mudou (arquivos), o que foi testado
   (comandos e resultado), o que ficou de fora, riscos, decisões que precisam do líder.

## Revisão do líder (checklist)

Escopo cumprido sem extras · testes cobrem caso feliz, limite e falha, nenhum removido ·
sem credencial, dado real ou migração aplicada · compatibilidade v1 preservada · lint,
testes e build verdes · documentação da etapa atualizada.

## Validação de telas (regra comum)
Toda mudança em `web/` roda também `pnpm --dir web test:e2e` (Playwright, Chromium) antes do commit. O CI barra a publicação se esse job falhar.
