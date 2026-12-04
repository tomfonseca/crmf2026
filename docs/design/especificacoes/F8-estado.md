# F8 — parada no contrato de reparo agrupado

Base inspecionada: `8f01f27f05a4ac0d4c0bb4d46069f0fa019fbcff` (`main`).
Ramo: `sync/f8-reparo-instalador`, worktree separado `../crmf-f8`.

## Motivo da parada

O item 2 do prompt P-F8 exige propor a menor mudança de contrato e parar se o
anúncio/patch atual não permitir fechar várias horas com um recibo. O impedimento
está no **contrato persistido local**, não no formato de transporte:

- `internal/agent/spool/sync.go`: `SyncPatch` contém somente `Hour` ou `Pass`,
  ambos singulares; `SyncState.Pass` guarda apenas um passe ativo.
- `internal/agent/spool/hour_pass.go`, `BeginSyncHour`: com passe ativo,
  rejeita começar outra hora. A referência é persistida antes da leitura.
- `internal/agent/spool/sync.go`, `ConfirmSync`: aplica um único cursor/checksum
  após `processed`, na mesma transação que marca o intent como aplicado.
- `internal/agent/deltasync/run.go`, `reconcile`/`resumePass`: abre, pagina,
  envia e confirma cada hora separadamente.
- `internal/batchmeta/announcement.go`: o anúncio v2 não restringe o lote a
  uma hora. `internal/shared/rawprotocol/{status,processing}.go` vincula o
  recibo ao lote/anúncio, sem uma lista de horas.

## Proposta mínima — ainda não implementada

1. Preservar anúncio v2, endpoint inline e recibo `processed` existentes.
   Não há necessidade aparente de alterar a central ou criar anúncio v4.
2. Estender aditivamente o contrato local `SyncPatch` com uma lista limitada
   a 24 checkpoints de horas do mesmo dia (referência, cursor e conclusão).
   Preservar a leitura dos campos singulares para intents pendentes antigos;
   rejeitar formas mistas e horas duplicadas.
3. Persistir as referências dos passes agrupados **antes** de ler/enviar suas
   páginas. Manter os passes singulares legados recuperáveis. Só avançar os
   checkpoints incluídos no lote cujo recibo foi validado, numa única transação
   com a marca de intent aplicado; repetir a confirmação deve ser inócuo.
4. Planejar lotes por dia, até 5.000 linhas e 256 KiB reais. Cada fragmento deve
   carregar somente os checkpoints das linhas nele incluídas; apenas o último
   fragmento de uma hora a conclui. Não marcar todas as horas apenas no último
   lote do dia: uma interrupção reenviaria horas já aceitas.
5. Manter checksum por hora e a verificação por leitura posterior já existente;
   um recibo de lote não deve virar prova de cobertura completa de uma hora.

Decisão para retomada: confirmar a extensão **somente local** acima. Se a
implementação revelar necessidade de alterar a central, apresentar o contrato
externo mínimo e parar novamente antes de implementá-lo.

## Estado e validação

Somente este registro foi adicionado. Nenhum código, central, MSI, versão ou
serviço foi alterado; nada foi instalado, publicado ou aplicado ao ERP.
Frescor/F5, instalador, limpeza do servicetest e MSI 0.4.1 permanecem pendentes.
Lint/test/build, GOARCH=386, harnesses Docker, job integration e autoteste real
não foram executados nesta parada de contrato. `go version` também retornou
`go: command not found` no PATH da sessão; resolver o toolchain antes da execução.
Validação documental: `git diff --cached --check` antes do commit.

Leituras extras para sustentar a decisão: `GLOSSARY.md`, ADR 0036, fonte
`source/cycle.go`, E11/E12, `spool/{sync,sync_telemetry,hour_pass}.go`,
`spool/hour_pass_test.go`, `deltasync/run.go`, `managed/continuous.go`,
`batchmeta/announcement.go` e `rawprotocol/{status,processing}.go`.
