# E12 — implementação e validação local

## Entrega

Worktree `D:\Dev\casa\crmf-e12`, ramo `sync/e12-ciclo-continuo`, base `8e35498`.
Retomada de `4e8145e` com as decisões explícitas do líder sobre sobreposição e
paginação horária. Os bloqueios registrados naquela revisão estão resolvidos.
Commits locais: servidor `72f458f`; planejador/estado `277e881`;
serviço/retenção `01a355f`; testes E2E `b9b34a3`.
Correção posterior em commit `fix`: progresso durável dentro da hora e orçamento
mínimo, conforme a nova decisão do líder; substitui o reinício da hora inteira.
Sem push, deploy ou migração de servidor. Somente fixtures sintéticas.

## Contrato aprovado e implementação

- K padrão **0**, constante `deltasync.DefaultOverlap`; `Runner.Overlap` permite
  configurar sobreposição não negativa sem alterar perfis instalados.
- Cursor delta de leitura independente: primeira página parte de `W-K`, próximas
  partem do maior ID lido. W persistido só muda depois de recibo processed.
- `source.ReadHoursPage`: paginação `(data_hora,movment_id)` por hora/dia,
  validação estrita do cursor/colunas/ordem/limites e preflight/recheck RO/RR.
  `ReadHours` existente preservado. Cada página tem snapshot SELECT-only próprio.
- Antes da primeira página, grava uma passada ativa: dia, hora, checksum de
  referência lido no início e cursor vazio. O cursor `(data_hora,movment_id)`
  avança a cada lote processed, atomicamente com watermark e intenção aplicada.
  A passada continua desse cursor nos próximos ciclos e após reiniciar o serviço;
  o checksum inicial nunca é substituído por leituras de ciclos intermediários.
- Somente o último lote da passada confirma a hora com o checksum INICIAL.
  Alterações no trecho já enviado causam divergência na próxima verificação e
  iniciam uma NOVA passada desde zero. Não se compara a soma de snapshots mistos
  para impedir a conclusão: a referência antiga serve para detectar a correção.
  A conclusão deixa um marcador durável de verificação: o próximo ciclo compara
  uma observação fresca, inclusive se a passada atravessou a virada ou reinício e
  já não pertence a D0/D-1. O marcador some quando a referência coincide; não é
  varredura histórica geral nem introduz backfill/reparos arbitrários.
  EOF sem novas linhas pode concluir usando o cursor já confirmado; se nenhuma
  linha foi confirmada e a referência inicial não era vazia, abandona só a passada,
  sem confirmar checksum não enviado. Hora vazia mantém a observação zero existente.
- Reenvios de uma nova passada têm novas identidades; tentativas do mesmo lote
  mantêm UUID, anúncio e bytes pelo caminho E09. Central faz upsert por ID.
- `deltasync.Plan`: união por ID, separação por dia, W_from=min(ID)-1,
  W_to=max(ID), até 1000 linhas e 256 KiB físicos por lote. O cálculo de tamanho
  espelha exatamente o escritor Parquet da fila, inclusive flush a cada 200 linhas.
  Lotes de hora preservam a ordem temporal mesmo se IDs vierem fora dessa ordem;
  cada divisão por bytes confirma só um prefixo contíguo, nunca pula seu sufixo.
- Bootstrap envia D0 por horas; histórico anterior ao dia inicial fica para E16.
  Virada confere D-1 antes de passar a D0; o marcador só muda após terminar D-1.
  Hora vazia registra observação zero, sem lote nem alegação de exclusão central.
- Fila v5 aditiva e opt-in: estado por loja, intenções por lote, confirmação
  idempotente/atômica de watermark + hora, e journal de coleta. Fila antiga fica
  no schema original enquanto não usar sincronização contínua autorizada. O fix
  acrescenta campos JSON opcionais `Pass`/`Verify` no estado v5, sem DDL/migração de servidor;
  intenções pendentes do formato anterior continuam decodificáveis.
- `managed`/`ObservationSession`: negociação por requisição, config fresca antes
  do tick do serviço, portão antes de qualquer ERP/relógio, mutex por instalação,
  pending antes de nova captura e inspection bloqueante. `cycle-arm` preservado.
- Limites: no máximo 20 lotes, incluindo pending retomado. Metade do intervalo é
  orçamento SOFT para admitir o segundo lote em diante: o primeiro é permitido
  mesmo após esgotar esse orçamento, quando há dados e a operação está saudável.
  Esse orçamento não cancela I/O em andamento. Cancelamento externo/Stop continua
  sendo respeitado e preserva pending; o SCM mantém seu limite externo de 90 s.
- Serviço mantém presença enquanto a loja está bloqueada; status local deriva
  inspection persistido e expõe erros/limite de fila. Com autorização desligada,
  a fila antiga ignora inline e não tenta reenviá-lo pelo caminho legado.
- Retenção: somente inline processed com checkpoint aplicado, 24h após observar
  sua confirmação local. Nunca pending/inspection/legado. Journal permite acabar
  unlink/limpeza de catálogo após crash; recuperação revalida elegibilidade.
- `processed=false` não é confirmação válida, mesmo com bruto conservado.

Ciclo:
`config autorizada -> inspection?/retomar pending -> relógio ERP -> ReadCycle ->`
`retomar passada ativa -> verificar passadas concluídas -> D-1 -> horas D0 -> delta ->`
`PrepareInline -> SendInline -> processed -> cursor/checkpoint -> retenção`.

## Validação final

Ferramentas: Go 1.27.4 e pnpm 10.29.3; PATH com
`D:\Dev\casa\crmf\.tools\go\bin`. Logs desta correção em `.tools/e12-fix-*.log`;
logs da entrega anterior em `.tools/e12-final-*.log` (todos ignorados).

- `python scripts/tasks.py gen`: OK na entrega `b9b34a3`, sem diff adicional;
  nenhum contrato, query gerada ou DDL foi alterado neste fix.
- `python scripts/tasks.py lint-backend`: OK, 0 issues (inclui SQL privacy/terraform).
- `python scripts/tasks.py test-backend`: OK, Go + Python (72 testes, 23 skips previstos).
- Web inalterada no fix: `lint-web` e `test-web` verdes em `b9b34a3`
  (typecheck e 37 arquivos / 228 testes).
- `go test ./cmd/agent -count=3`: OK no Windows.
- `bash tests/integration/sales-ingestion.sh`: OK, archive/processing/reception,
  incluindo negociação, bytes legados e `TestDeviceInlineDeltaEndToEnd` real.
- `CRMF_AGENT_SOURCE_FIXTURE=1 go test ./internal/agent/source -run
  '^Test(HoursPageMariaDB|IncrementalMariaDB|CycleMariaDB)$' -count=1 -v`: OK.
- `CRMF_AGENT_SOURCE_FIXTURE=1 go test ./internal/agent/managed -run
  '^TestContinuousMariaDBToInlineTLS$' -count=1 -v`: OK.
- Planejador/runner: bootstrap, nenhuma mudança, sobreposição/IDs densos,
  limites físico/linhas/20 lotes/tempo, cancelamento, D-1, exclusão física sem laço,
  pending, inspection, single-flight, hora 2401 linhas, reinício e referência inicial.
- Novos testes: hora de 6001 linhas concluída em 7 ciclos (um lote por ciclo),
  fechamento/reabertura de SQLite no terceiro ciclo, e referência/cursor intactos.
  Hora de 5001 linhas com prefixo alterado termina a passada original em 6 ciclos
  e corrige o prefixo na passada seguinte (mais 6), sem substituir a referência.
  Outro teste atravessa dois dias e reabre SQLite após concluir a passada: o
  marcador persistido impede perder a correção do prefixo fora de D0/D-1.
- Bootstrap com 24 horas de dados, intervalo de 10 s e relógio de orçamento
  determinístico avançado 6 s ANTES de qualquer envio: conclui em 24 ciclos,
  exatamente um lote em cada ciclo, inclusive com orçamento já esgotado.
  Hora dividida por 256 KiB com IDs em ordem inversa aos horários também converge.
- Fila: cursor não muda por StageSync/pending, só por processed; referência não
  pode ser substituída durante a passada e EOF preserva sua referência inicial.
- Retenção: antes/depois de 24h, pendentes/inspection/legado preservados e
  recuperação de interrupção entre unlink e limpeza do catálogo.
- E2E: MariaDB sintético -> serviço/DPAPI/fila reais -> TLS/inline; ACK perdido
  depois do commit, fechamento/reabertura do serviço/Store no meio da hora,
  retomada do cursor 1000 sem reenviar o prefixo confirmado, inserção/cancelamento/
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
| Portão desligado | 0,061 s |
| Hora parcial, teto 1 lote (inclui ACK perdido/repetição segura) | 1,780 s |
| Retomada pelo cursor 1000; 1401 linhas restantes | 1,673 s |
| Sem mudanças | 0,436 s |
| Inserir + cancelar + alterar | 2,413 s |
| Novo ID alto | 1,531 s |
| ID atrasado abaixo do watermark | 1,629 s |
| Operador desliga após sincronização | 0,601 s |

## Limites e riscos conhecidos

- O risco de reinício indefinido por orçamento foi corrigido: passada ativa tem
  prioridade e continua seu cursor durável; o primeiro lote independe do orçamento.
  Falhas reais de ERP/rede/disco, inspection e cancelamento externo ainda podem
  bloquear progresso; a garantia não ignora esses controles de segurança.
- O teto preexistente de 128 lotes/64 MiB também pode pausar captura antes das 24h;
  a fila expõe bloqueio em vez de apagar material ainda retido.
- Checksums CRC são detectores, não prova criptográfica de cobertura. Mudanças
  concorrentes ao trecho já enviado são detectadas pela divergência da referência
  inicial no ciclo seguinte; a convergência pressupõe que a origem se estabilize.
- Backfill, reparos antigos, exclusão central física, cadastros e MSI continuam
  fora de escopo. Nada acessou ERP real/laboratório, `E:\crmf\db` ou
  `crmf-local-db-1`; nenhuma credencial ou evidência ERP real foi incorporada.

## Leituras extras

Nesta correção, além de P-E12, a leitura ficou concentrada em `deltasync/{run.go,plan.go,run_test.go,bounds_test.go}`,
`spool/sync.go`, testes E2E existentes e este arquivo; sem artefatos ERP reais.
O histórico de leituras adicionais da implementação completa segue:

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
