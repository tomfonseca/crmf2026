# F8 — frescor, reparo agrupado e instalador 0.4.1

Ramo `sync/f8-reparo-instalador`, worktree `../crmf-f8`, base `8f01f27`.
A extensão exclusivamente local foi aprovada após a parada inicial (`5804aae`).
Sem alteração em código/contrato da central, push, deploy ou ERP real.

## Implementação

- `deltasync/run.go`: delta antes dos reparos. Um delta integralmente lido e
  aceito fornece seu instante de leitura como candidato de frescor, inclusive
  vazio. Reparos podem continuar com ciclo `r`/modo `repair`; orçamento esgotado
  no próprio delta, falha ou intenção pendente não avançam `data_through`.
- `spool/sync_telemetry.go`: aceita candidato de delta completo em ciclo `r`,
  mesmo com passe de reparo pendente; candidato não pode ser posterior à última
  leitura ERP. Mantém proteção contra regressão do relógio e migração legada.
- `SyncPatch.Hours`: lista limitada de checkpoints completos, com checksum
  individual. `ConfirmSync` aplica todos na mesma transação que marca o intent
  como aplicado, somente após `processed`; confirmação repetida é inócua.
- `PrepareSyncInline`: persiste o patch na mesma transação da preparação do
  pedido repetível. Não existe janela em que uma retomada envie lote novo sem
  seus checkpoints locais. Anúncio v2 e recibo externo continuam inalterados.
- Horas completas que cabem juntas são agrupadas por dia e tamanho Parquet real;
  horas grandes/partidas por bytes conservam o passe singular paginado.
- **Compatibilidade 0.4.0:** não há necessidade de reescrever o estado nem elevar
  a versão do spool. O campo `SyncState.Pass` conserva referência e cursor;
  intenções singulares antigas continuam legíveis. Teste fecha/reabre o spool
  com cursor 1000/2401 e prova que a retomada começa em 1000, sem repetir prefixo.
- MSI: `InstallServices` → recovery → logs → setup (pareamento/validação,
  fechamento do estado e então início) → `StartServices`. Sem início automático
  pelo MSI; o setup é o único proprietário do início. `Stop="both" Wait="yes"`
  é preservado para parada antes da substituição de arquivos na atualização.
- Espera do serviço aceita a recuperação SCM após 60 s e só confirma `Running`
  (que o agente publica após o primeiro heartbeat aceito), com prazo de 90 s e
  cancelamento. Teste com relógio simulado cobre recuperação, timeout e cancelamento.
- `servicetest`: barreira permite ao pai reter handle do processo; espera sua
  saída efetiva antes de reiniciar o teste e remover `selftest.exe`.
- F5 §1, F5A e E12 atualizadas; regra `sync_state` da central não foi alterada.

## Limite contratual encontrado — não alterado

A central hot vigente admite **1.000 linhas**, não 5.000:
`internal/shared/rawsales/row.go`, `internal/server/salesingest/{decode,apply}.go`.
O teto de 5.000 só existe para cold (teste `TestColdDecode5000RowsDoesNotChangeHotLimit`).
O agrupamento respeita, portanto, **1.000 linhas / 256 KiB**. Não elevar o limite
compartilhado silenciosamente: isso mudaria a central, contrariando a aprovação.
Para chegar a 5.000 hot, seria necessária autorização separada para rever a
admissão/decodificação/aplicação hot e seus testes de capacidade. Nada disso foi
implementado. O restante da F8 não depende dessa ampliação.

## Validação

Logs locais ignorados: `.tools/f8-validation/` (não contêm evidência ERP real).

- `python scripts/tasks.py lint-backend`: verde, 0 issues (inclui SQL e Terraform).
- `python scripts/tasks.py build-backend`: verde.
- `bash tests/integration/agent-portable.sh`: verde, todas as suítes Linux/Docker.
- `bash tests/integration/sales-ingestion.sh`: verde, PostgreSQL descartável.
- `python scripts/tasks.py integration`: verde, comando equivalente ao job CI;
  projeto isolado `crmf-f8-validation`, não `crmf-local` nem a central publicada.
- `mail-dev` e os dois comandos Mailpit do job integration: verdes.
- `CRMF_AGENT_SOURCE_FIXTURE=1 go test ./internal/agent/source -run
  'Test(IncrementalMariaDB|CycleMariaDB)$' -count=1 -v`: verde, MariaDB descartável;
  `ReadCycle` medido em 156,5 ms nesta execução.
- Regressões focadas de agrupamento, falha/retomada, upgrade de passe legado,
  frescor e espera SCM: verdes. Testes existentes preservados e expectativas
  atualizadas para frescor independente de reparo e bootstrap agrupado.
- `python scripts/tasks.py test-backend`: verde (Go completo; Python 100 testes,
  23 skips opt-in). Log final `tests-clean.log`. `GOARCH=386 CGO_ENABLED=0 go test
  ./internal/agent/... ./cmd/agent -count=1`: verde (`386-final.log`).
  A primeira execução Python herdou `COMPOSE_PROJECT_NAME` do laboratório e
  falhou em três checks de nome do projeto piloto; repetida sem essa variável.
  Um ensaio diagnóstico com timeout global de 120 s expirou sob concorrência;
  não é o resultado usado para a suíte completa.
- Compose criado para esta validação foi parado com `down` explícito no projeto
  `crmf-f8-validation`, sem remover volumes nem tocar em outros projetos.
- Autoteste real `CRMF_SERVICE_INTEGRATION=1 go test
  ./internal/agent/privatefs/servicetest -run TestVirtualServicePrivateFiles
  -count=1 -v`: **bloqueado por falta de elevação administrativa**. O guard falhou
  antes de criar serviço. Upgrade MSI real 0.4.0 → 0.4.1 não executado pelo mesmo
  impedimento; não há alegação de validação SCM real nesta sessão.

## Artefatos gerados, sem instalar e sem assinatura

`python scripts/build_simple_installer.py --version 0.4.1`, também com
`--architecture 386`, ambos verdes. Inspeção read-only das tabelas dos dois MSI:
versão 0.4.1; `StopServices=1900`, `CrmfSetup=5803`, `StartServices=5900`, com
recovery/logs entre `InstallServices` e setup, e parada antes de `RemoveFiles`.

- `dist/CRMF-Agente-0.4.1-x64.msi`
  SHA256 `eea34d7385efeebea40fd601652125c92e0e9f4fec04f896f01f52506d0dc9e1`
- `dist/CRMF-Agente-0.4.1-x86.msi`
  SHA256 `e8f5d27c1baa6e1fbc5ab9f0e4a7550eafed32f83d75de4e25433fd850a3d496`

## Leituras adicionais

Além de E11/E12/F5/F5A: `GLOSSARY.md`, spec fase 1 (contexto), ADR 0036,
`spool/{sync,sync_telemetry,hour_pass,inline,transfer}.go` e testes vizinhos,
`deltasync/{run,plan,telemetry}.go` e testes vizinhos, `source/{cycle,hours_page}.go`
e fixture MariaDB, `rawprotocol/{status,processing}.go`, anúncio batchmeta,
`managed/continuous.go`, setup/serviço do agente, WiX/testes/build script,
`servicetest`, `tasks.py`, workflow CI, Compose e runbook local. Consulta dos
limites de salesingest foi somente leitura; nenhum arquivo da central foi editado.
