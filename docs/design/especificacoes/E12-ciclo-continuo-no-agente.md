# E12 — Ciclo contínuo de sincronização no agente

## Objetivo
Ligar a sincronização de ponta a ponta. A cada intervalo efetivo do plano (E13), o serviço do
agente lê o ERP (E10/E11), monta mini-lotes delta v2 (E05), envia pelo caminho curto com
repetição segura (E09) e avança o estado local **só com o recibo** da central (E08). Uma loja,
um lote por vez. A central controla se o agente pode sincronizar.

## Peças que já existem (não reescrever)
- `source.ReadCycle(ctx, cfg, pw, day, after, overlap, limit)` → `Cycle{MaxID, Delta, Today DaySum}`
  numa sessão; `ReadDaySums(days)`; `ReadHours(day, hours, limit)` (E10/E11).
- `rawsales.RowCRC`, `rawsales.Sum`, `Checksum{Count,Sum,Xor}` (E11).
- Fila local: `spool.Begin(day)` (um lote por dia civil), `PrepareInline`, `transfer.SendInline`
  com orçamento durável e estado `inspection` (E09). Fila migra para v4 só ao usar inline.
- `managed`: `access` com token em cache (E09), intervalo efetivo (E13), `QueueOnce`, ciclo armado
  à mão (`cycle-arm`) que **continua existindo como diagnóstico**.
- Central: `/v1/batches/inline` (E08) aceita delta v2 com janela pelo histórico; aplica uma vez.
- Config/heartbeat negociados pelo cabeçalho `X-CRMF-Config-Capabilities` (E02);
  `agentcontrol.Config.Valid()` hoje exige `capture_authorized=false`.

## Algoritmo do ciclo (normativo)
Estado local por loja (novo, persistido na fila local, migração aditiva): `watermark` (maior
`movment_id` confirmado), `day` corrente, e por dia (D0 e D-1) o checksum **por hora** do último
estado do ERP **efetivamente enviado e confirmado**.

1. **Portão**: só sincroniza se a última config válida tiver `capture_authorized=true`
   (ver "Servidor"). Senão, não lê o ERP.
2. Se existir lote inline em `inspection`, **parar** a sincronização desta loja e expor no status
   local; não criar lote novo. Se existir lote `pending`, retomar `SendInline` dele primeiro.
3. `ReadCycle(day=D0 local da loja pelo relógio do ERP, after=watermark, overlap=K, limit=1000)`.
   K padrão **0** (configurável): o checksum por hora é a garantia; o delta por ID é atalho.
   O delta pagina **dentro do ciclo** com cursor de leitura próprio (página seguinte a partir do
   maior ID lido, não do watermark confirmado).
4. **Linhas a enviar** = delta (IDs novos + sobreposição) ∪ linhas das horas de D0 cujo checksum
   difere do último confirmado (`ReadHours`, até o limite). Sem duplicata por `movment_id`.
   Nada a enviar → nenhum lote; fim do ciclo (o heartbeat segue mostrando que está vivo).
5. **Primeira execução** (sem estado): envia o dia D0 inteiro por horas, em lotes de até 1000
   linhas. Histórico anterior a D0 fica para o backfill (E16).
6. **Virada do dia**: na primeira execução após D0 mudar, conferir uma vez D-1 por hora
   (`ReadDaySums`) e reenviar as horas divergentes de D-1; depois passar a D0 novo.
7. **Montar o lote**: separar por dia civil (cada lote tem `window_from = window_to = dia`),
   até `rawsales.MaxRows` linhas e 256 KiB; anúncio v2 `mode=delta`,
   `watermark_from = (menor movment_id do lote) − 1`, `watermark_to = (maior movment_id do lote)`.
   (Isso sempre satisfaz o contrato da E05, inclusive em reenvio de horas sem IDs novos.)
8. **Enviar**: `PrepareInline` + `SendInline` (mesma chave/bytes; E09 cuida da repetição).
9. **Só após `processed`**: `watermark = max(watermark, watermark_to)` e gravar como "confirmado"
   o checksum por hora **do ERP lido neste ciclo** para as horas incluídas. Assim uma exclusão
   física no ERP não vira laço infinito de reenvio (a central só refletirá exclusões na E15).
10. **Horas grandes**: leitura por hora paginada com cursor `(data_hora, movment_id)`; uma hora
    pode sair em vários lotes e só vira "confirmada" após o **último** lote dela; ciclo interrompido
    recomeça a hora (reenvio é idempotente).
11. Mais linhas que o limite → próximos lotes no **mesmo ciclo**, em série, até um teto de
    tempo (metade do intervalo) ou de lotes (ex.: 20); o resto fica para o próximo ciclo.
    F8: processar o delta antes do reparo; registrar seu instante de leitura como
    `data_through` somente após leitura integral e aceitação. Reparo pendente pode
    conservar `r`/modo Reparo sem congelar frescor. Horas completas do mesmo dia
    que caibam juntas compartilham lote e patch local com
    o teto hot vigente de 1.000 linhas/256 KiB (5.000 exige revisão na central). Cada lote tem
    checksums individuais, aplicado atomicamente com `processed`; passes singulares
    legados mantêm cursor/referência e continuam sem reenviar prefixos aceitos.
12. **Single-flight**: nunca dois ciclos ou dois lotes da mesma loja ao mesmo tempo
    (condição exigida pela E08 para a ordem das correções).

_Decisões de 2026-12-03 (bloqueios da 1ª tentativa): K=0 por padrão e paginação por hora com cursor._

## Retenção da fila local
Lotes inline `processed` e seus arquivos são removidos após 24 h (a central conserva o bruto).
Nunca remover `pending`/`inspection`, nem lotes do caminho antigo. Teto de disco da fila
respeitado; se estourar, parar de criar lotes e expor no status.

## Servidor (mudança pequena, compatível)
- Nova capacidade `delta-sync-v1` no cabeçalho `X-CRMF-Config-Capabilities`. O cabeçalho passa a
  aceitar **lista separada por vírgula** de tokens conhecidos (`effective-policy-v1`,
  `delta-sync-v1`); o comportamento para quem manda só `effective-policy-v1` ou nada **não muda**
  (testes da E02 continuam verdes, inclusive os bytes do agente instalado).
- `capture_authorized=true` **somente** quando o agente declarou `delta-sync-v1` **e**:
  dispositivo pareado com `source_store>0`, assinatura apta, rede no esquema tenant ≥ 4, e a
  variável de ambiente do servidor `CRMF_DELTA_SYNC_ENABLED=1` (chave geral do operador; padrão
  desligado). `Config.Valid()` passa a aceitar `capture_authorized=true` só na forma estendida.
- Nada muda em `/v1/batches/inline` (E08).

## Fora de escopo
Backfill (E16), reparo de dias antigos e exclusão física (E14/E15), cadastros (E17), MSI.

## Base e leitura (≈ 2.000 linhas; priorize assinaturas)
Base `8e35498`. Agente: `internal/agent/managed/{work.go,cycle.go,interval.go,auth.go,state.go}`,
`cmd/agent/{service_windows.go,service_cycles.go}`, `internal/agent/source/{cycle.go,hours.go,incremental.go}`
(só assinaturas e comentários), `internal/agent/spool/{spool.go,inline.go,transfer.go}`,
`internal/agent/transfer/inline.go`, `internal/shared/rawsales/{row.go,checksum.go}`,
`internal/batchmeta/announcement.go`, `internal/shared/agentcontrol/{protocol.go,capabilities.go}`.
Servidor: `internal/server/deviceauth/operational.go`, `internal/server/httpapi/device_operational.go`,
`internal/server/app/device_policy.go`. Testes-modelo: `cmd/agent/service_fixture_windows_test.go`,
`internal/agent/transfer/inline_test.go`, `internal/agent/source/cycle_integration_test.go`.

## Testes
- Unitários do planejador (sem rede/ERP): primeira execução, nada novo, IDs novos com
  sobreposição, hora alterada (cancelamento), virada do dia com D-1 divergente, exclusão física
  não gera laço, separação por dia, cálculo de watermarks, limite de linhas e de lotes por ciclo,
  lote em `inspection` bloqueia, `pending` é retomado primeiro, single-flight.
- Integração de ponta a ponta **local**: MariaDB sintético da fixture (E10/E11) + servidor real do
  harness (padrão `delta_ingestion_integration_test.go`/`TestDeviceInlineDeltaEndToEnd`), ou servidor
  falso fiel ao contrato se o harness não permitir: inserir, cancelar e alterar linhas no MariaDB
  sintético entre ciclos e conferir que os fatos/agregados da central convergem em um ciclo.
- Servidor: capacidade em lista; `capture_authorized` só com todas as condições; bytes legados
  inalterados.
- `lint-backend`, `test-backend`, `go test ./cmd/agent -count=3` no Windows, harness verde.

## Aceite
Tudo acima verde; com `CRMF_DELTA_SYNC_ENABLED` desligado nada muda para ninguém; agentes antigos
continuam recebendo a config byte a byte igual; relatório com um diagrama curto do ciclo e os
números de tempo por ciclo medidos na integração.
