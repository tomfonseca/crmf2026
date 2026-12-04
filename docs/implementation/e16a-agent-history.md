# E16A — histórico independente no agente

Implementação do contrato compartilhado E16A × E16B, incluindo a revisão local
(a–d) da fronteira. Não implementa a Central nem declara aceite com ERP real.

## Funcionamento

- O serviço inicia um worker cold independente, somente após negociação de
  `history-cold-v1` e com autorização/configuração e token em memória válidos.
- O worker usa spool privado independente, no sidecar `<estado>.history`, com
  migração aditiva SQLite v5 → v6, identidade de destino fixada e limite de
  256 MiB de payload pendente. A árvore estrita da instalação permanece intacta.
- Ordem: D-2 descendo até o dia 1; depois meses anteriores até `history_from`.
  O bootstrap hot também cobre D-1. Meses anteriores aguardam a primeira
  cobertura hot do mês corrente. Dias confirmados nunca são apagados pela
  redução do plano; gerações fora da nova meta ficam pausadas, preservadas.
- Pausa padrão: 30 segundos; `CRMF_HISTORY_PAUSE_SECONDS` no ambiente do processo
  aceita 1–3600 segundos. Valor inválido usa o padrão. Falhas recuam para pelo
  menos 60 segundos e emitem evento cold de motivo fixo, sem falhar o ciclo hot.
- Uma transação SELECT-only/read-only/repeatable-read lê o dia, emitindo páginas
  de até 1.000 linhas para staging. Nenhuma parte é enviada antes de terminar a
  leitura e selar contagem, checksum e número total de partes.
- Partes Parquet zstd respeitam 256 KiB e 5.000 linhas; o sender retém apenas uma
  parte em memória. Dia vazio produz Parquet válido e exige o mesmo recibo.
- Anúncio v3 exato, UUID v7 por geração e chave idempotente por parte, ambas
  persistidas antes do envio. Tentativas são contabilizadas antes da rede.
  Respostas perdidas retomam os mesmos bytes/chaves. Limite: 20 tentativas/parte;
  esgotamento requer inspeção do cold, sem parar o hot.
- `202/received` não confirma cobertura. Somente `applied` ou
  `rejected/superseded` confirma o dia. `day_still_hot`/`checksum_mismatch`
  preservam o dia como não confirmado e exigem nova geração/leitura.
- A admissão cold ocorre sob o gate ERP: data ≤ D-2, nenhum lote sem recibo,
  nenhum passe ativo e nenhuma verificação pendente. O hot cancela uma leitura
  cold ativa e aguarda sua saída/rollback; rede cold nunca ocupa o gate.
- A entrega ao cold fica durável em `SyncState.ColdDays`. Abrir passe ou
  verificação nesse dia é recusado; o runner entra em erro de plano/inspeção
  para estado contraditório. Deltas de dias já entregues não são enviados pelo
  hot. Correções antigas continuam no escopo de E14/E15.
- Heartbeat v4 inclui `history` e `mode=initial` durante a carga do mês;
  falha cold não escreve falha de ciclo hot. Percentual usa horas cobertas do
  período cold `history_from` até D-2, incluindo o mês inicial; meses completos
  contam apenas meses anteriores. D0/D-1 não são declarados como cobertura cold.

## Validação executada

- `python scripts/tasks.py lint-backend`: passou (0 issues).
- `python scripts/tasks.py test-backend`: passou; Go + 99 testes Python,
  23 skips previstos pelos respectivos perfis opt-in.
- `python scripts/tasks.py build-backend`: passou.
- `GOARCH=386 go test`: passaram os pacotes do agente/serviço, spool, source,
  transfer, runlog, histórico, protocolo, cliente e batchmeta afetados.
- Sonda anterior convertida em regressão versionada:
  `internal/agent/deltasync/e16a_boundary_test.go`. Demonstra que cold espera
  passe e verificação, sobrevive a reinício e impede reabertura hot.
- Testes adicionais: ordem, expansão/redução do plano, resposta perdida,
  reinício, parte limitada por bytes/linhas, dia vazio, rejeições, telemetria,
  falha de envio independente, prioridade/preempção hot e fonte sintética em
  memória com uma linha por dia durante 12 meses.
- Revalidação posterior com Docker, colocando Git Bash primeiro no `PATH`
  (`C:\Program Files\Git\usr\bin`, depois `C:\Program Files\Git\bin`):
  - `bash tests/integration/agent-portable.sh`: passou, incluindo history.
  - `bash tests/integration/sales-ingestion.sh`: passou integralmente duas vezes
    seguidas, incluindo archive, processing, reception e administração.
  - `CRMF_AGENT_SOURCE_FIXTURE=1 MSYS_NO_PATHCONV=1 .tools/go/bin/go.exe test
    ./internal/agent/source -count=1 -v -timeout=15m`: passou sem skips,
    incluindo `TestDaySnapshotTwelveMonthsMariaDB`, ciclo, delta e paginação.
  - `python scripts/tasks.py lint-backend` e `test-backend`: passaram novamente;
    Go + 99 testes Python, 23 skips previstos nos perfis opt-in.
- A primeira execução da ingestão encontrou duas falhas de fixture em
  `TestPrevalidateHTTPProblemsAndThirtySecondPlan` (`expired` e `expired-plan`):
  a montagem tentava alterar timestamps imutáveis de pareamento (SQLSTATE 23514).
  O teste passou a inserir uma prova já expirada antes de vincular a matrícula,
  preservando a verificação HTTP 401 e sua precedência sobre plano inválido.
  O repro isolado falhou antes e passou depois; nenhuma política, trigger,
  migração ou código de produção foi alterado.
- `CRMF_SERVICE_INTEGRATION=1 ... TestVirtualServicePrivateFiles`: tentativa
  bloqueada por ausência de token Windows elevado. Nenhum serviço instalado.
- Logs locais de execução: `.tools/e16a-*.log` (não versionados).

## MSI gerados — sem instalação

Com `python scripts/build_simple_installer.py --version 0.4.0`, repetido com
`--architecture 386`:

| Arquivo em `dist/` | SHA-256 |
| --- | --- |
| `CRMF-Agente-0.4.0-x64.msi` | `222bea253cb70b552d969cdcd508552789dd95bcfe48d19cac41c59eb0d2c645` |
| `CRMF-Agente-0.4.0-x86.msi` | `7ff99251729de7bddce0797a3e4411816c55ba2210e19a47e33f94b73e5cd767` |

## Pendências de aceite e escopo

Permanece pendente o autoteste de serviço em terminal elevado; os harnesses
Docker e a suíte MariaDB descartável foram reexecutados com sucesso.
Integração efetiva com E16B, conferência SQL independente do laboratório, medição
real do atraso hot e do custo das consultas ERP continuam pendentes. O contrato
OpenAPI/recepção/processamento da Central pertence à E16B. Sem alteração web,
migração de ambiente real, acesso ao ERP real, instalação, VPS ou push.

Leituras auxiliares além dos diretórios principais da tarefa: protocolo e
capabilities de `shared/agentcontrol`, `shared/deviceclient`, `shared/rawsales`,
`shared/rawprotocol`; `agent/runlog`, `agent/privatefs`, `agent/testenv`; fixtures
adjacentes de source/spool/serviço; scripts de tarefas/MSI e harnesses; README,
runbook local, contexto arquitetural e de dados; prompt E16B para alinhar o
contrato. Na revalidação Docker: GLOSSARY, ADRs 0010/0044, fixtures adjacentes
prevalidate/setup/enrollment e migração 00014 (somente leitura) para identificar
a imutabilidade dos timestamps. Nenhuma evidência ERP privada foi copiada para
o repositório.
