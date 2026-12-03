# E12 — implementação e validação local

## Entrega

Worktree `D:\Dev\casa\crmf-e12`, ramo `sync/e12-ciclo-continuo`, base `8e35498`.
Retomada de `4e8145e` com as decisões explícitas do líder sobre sobreposição e
paginação horária. Os bloqueios registrados naquela revisão estão resolvidos.
Commits locais: servidor `72f458f`; planejador/estado `277e881`;
serviço/retenção `01a355f`; testes E2E e esta atualização no commit seguinte.
Sem push, deploy ou migração de servidor. Somente fixtures sintéticas.

## Contrato aprovado e implementação

- K padrão **0**, constante `deltasync.DefaultOverlap`; `Runner.Overlap` permite
  configurar sobreposição não negativa sem alterar perfis instalados.
- Cursor delta de leitura independente: primeira página parte de `W-K`, próximas
  partem do maior ID lido. W persistido só muda depois de recibo processed.
- `source.ReadHoursPage`: paginação `(data_hora,movment_id)` por hora/dia,
  validação estrita do cursor/colunas/ordem/limites e preflight/recheck RO/RR.
  `ReadHours` existente preservado. Cada página tem snapshot SELECT-only próprio.
- O checksum da hora só é anexado ao último lote da última página. Soma efetiva
  das páginas precisa coincidir com o checksum observado; se snapshots misturados
  divergirem, a hora fica não confirmada e será relida no próximo ciclo.
- Hora interrompida reinicia do cursor vazio, inclusive depois de reabrir SQLite.
  Reenvios têm novas identidades quando são novas observações; tentativa do mesmo
  lote mantém UUID, anúncio e bytes pelo caminho E09. Central faz upsert por ID.
- `deltasync.Plan`: união por ID, separação por dia, W_from=min(ID)-1,
  W_to=max(ID), até 1000 linhas e 256 KiB físicos por lote. O cálculo de tamanho
  espelha exatamente o escritor Parquet da fila, inclusive flush a cada 200 linhas.
- Bootstrap envia D0 por horas; histórico anterior ao dia inicial fica para E16.
  Virada confere D-1 antes de passar a D0; o marcador só muda após terminar D-1.
  Hora vazia registra observação zero, sem lote nem alegação de exclusão central.
- Fila v5 aditiva e opt-in: estado por loja, intenções por lote, confirmação
  idempotente/atômica de watermark + hora, e journal de coleta. Fila antiga fica
  no schema original enquanto não usar sincronização contínua autorizada.
- `managed`/`ObservationSession`: negociação por requisição, config fresca antes
  do tick do serviço, portão antes de qualquer ERP/relógio, mutex por instalação,
  pending antes de nova captura e inspection bloqueante. `cycle-arm` preservado.
- Limites: metade do intervalo efetivo e no máximo 20 lotes, incluindo pending
  retomado. Cancelamento preserva intenção pendente; o SCM ainda pode impor seu
  limite externo de 90 s. I/O nativo/fsync pode terminar depois do cancelamento.
- Serviço mantém presença enquanto a loja está bloqueada; status local deriva
  inspection persistido e expõe erros/limite de fila. Com autorização desligada,
  a fila antiga ignora inline e não tenta reenviá-lo pelo caminho legado.
- Retenção: somente inline processed com checkpoint aplicado, 24h após observar
  sua confirmação local. Nunca pending/inspection/legado. Journal permite acabar
  unlink/limpeza de catálogo após crash; recuperação revalida elegibilidade.
- `processed=false` não é confirmação válida, mesmo com bruto conservado.

Ciclo:
`config autorizada -> inspection?/retomar pending -> relógio ERP -> ReadCycle ->`
`D-1 na virada -> horas D0 -> delta paginado/união por ID -> lote/dia ->`
`PrepareInline -> SendInline -> processed -> checkpoint -> retenção`.

## Validação final

Ferramentas: Go 1.27.4 e pnpm 10.29.3; PATH com
`D:\Dev\casa\crmf\.tools\go\bin`. Logs ignorados em `.tools/e12-final-*.log`.

- `python scripts/tasks.py gen`: OK, regeneração sem diff adicional.
- `python scripts/tasks.py lint-backend`: OK, 0 issues (inclui SQL privacy/terraform).
- `python scripts/tasks.py test-backend`: OK, Go + Python (72 testes, 23 skips previstos).
- `python scripts/tasks.py lint-web`: OK, incluindo typecheck.
- `python scripts/tasks.py test-web`: OK, 37 arquivos / 228 testes.
- `go test ./cmd/agent -count=3`: OK no Windows.
- `bash tests/integration/sales-ingestion.sh`: OK, archive/processing/reception,
  incluindo negociação, bytes legados e `TestDeviceInlineDeltaEndToEnd` real.
- `CRMF_AGENT_SOURCE_FIXTURE=1 go test ./internal/agent/source -run
  '^Test(HoursPageMariaDB|IncrementalMariaDB|CycleMariaDB)$' -count=1 -v`: OK.
- `CRMF_AGENT_SOURCE_FIXTURE=1 go test ./internal/agent/managed -run
  '^TestContinuousMariaDBToInlineTLS$' -count=1 -v`: OK.
- Planejador/runner: bootstrap, nenhuma mudança, sobreposição/IDs densos,
  limites físico/linhas/20 lotes/tempo, cancelamento, D-1, exclusão física sem laço,
  pending, inspection, single-flight, hora 2401 linhas, reinício e snapshots mistos.
- Retenção: antes/depois de 24h, pendentes/inspection/legado preservados e
  recuperação de interrupção entre unlink e limpeza do catálogo.
- E2E: MariaDB sintético -> serviço/DPAPI/fila reais -> TLS/inline; ACK perdido
  depois do commit, reabertura da fila no meio da hora, inserção/cancelamento/
  alteração e ID atrasado abaixo do watermark convergem sem duplicar fatos.
  Desligar autorização após sincronizar funciona mesmo revogando SELECT da fixture.

O harness Linux/PostgreSQL usa `--network none`, sem acesso ao loopback MariaDB
publicado no Windows. Por isso o E2E combinado usa o fallback permitido: peer TLS
fiel com ledger atômico UUID+anúncio+bytes, upsert por movimento e decoder,
mapper e `salesbatch.Summarize` reais. Não simula persistência PostgreSQL; esta é
validada separadamente pelo harness real. Não afirmar que o teste combinado usa
SQL analítico real ou comprova homologação financeira/ERP de produção.

Tempos por ciclo da última execução E2E (suítes locais rodando em paralelo):

| Ciclo | Tempo |
|---|---:|
| Portão desligado | 0,079 s |
| Hora parcial, teto 1 lote (inclui ACK perdido/repetição segura) | 2,927 s |
| Retomada da hora inteira, 2401 linhas | 3,659 s |
| Sem mudanças | 0,904 s |
| Inserir + cancelar + alterar | 3,617 s |
| Novo ID alto | 1,878 s |
| ID atrasado abaixo do watermark | 1,690 s |
| Operador desliga após sincronização | 0,719 s |

## Limites e riscos conhecidos

- A decisão de reiniciar a hora inteira é implementada literalmente. Uma hora
  que sozinha precise de mais de 20 lotes (ou mais de metade do intervalo) não
  consegue terminar sob esse teto e voltará a reiniciar. Avaliar volumes antes
  de ativar; ampliar orçamento ou permitir progresso durável requer nova decisão.
- O teto preexistente de 128 lotes/64 MiB também pode pausar captura antes das 24h;
  a fila expõe bloqueio em vez de apagar material ainda retido.
- Checksums CRC são detectores, não prova criptográfica de cobertura. Mudanças
  concorrentes inconsistentes entre páginas causam releitura conservadora.
- Backfill, reparos antigos, exclusão central física, cadastros e MSI continuam
  fora de escopo. Nada acessou ERP real/laboratório, `E:\crmf\db` ou
  `crmf-local-db-1`; nenhuma credencial ou evidência ERP real foi incorporada.

## Leituras extras

Além dos arquivos listados em P-E12, foram necessários:

- `docs/data/README.md`, `connectors/linxbig/sold-subset/v1/{README.md,profile.yaml}`:
  reutilização da projeção existente; nenhuma nova regra dependente de evidência real.
- `internal/agent/source/{clock.go,diagnose_test.go,incremental_integration_test.go}`.
- `internal/agent/spool/{inspect.go,usage.go,inline_test.go,transfer_test.go,main_windows_test.go}`.
- `internal/agent/managed/{operational.go,observation_session.go,compatibility.go,
  compatibility_windows_test.go,operational_windows_test.go,main_windows_test.go}`.
- `internal/agent/transfer/main_windows_test.go`, `internal/shared/deviceclient/{operational.go,inline.go}`.
- `internal/shared/rawprotocol/processing.go`, `internal/salesbatch/sales.go`.
- `internal/server/salesingest/{decode.go,row.go}`, assinaturas de soldmap/salesingest.
- Servidor: `rawreceive/{delta_policy.go,delta_policy_test.go}`, `app/{stores.go:90-149,
  limits.go:1-100}`, `deviceauth/{service.go:175-239,service_integration_test.go:1-120,
  policy_negotiation_integration_test.go,policy_integration_test.go,
  delta_ingestion_integration_test.go:1-90,install_preflight_integration_test.go:1-55}`.
- `internal/shared/agentcontrol/{capabilities_test.go,policy_test.go,protocol_test.go}`,
  `internal/server/db/control/plans.sql.go:1-15`, `api/ingest.openapi.yaml`,
  `scripts/tasks.py`, `tests/integration/sales-ingestion.sh` e logs de validação.
