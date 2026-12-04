# F5A — telemetria de sincronização no agente

Implementado no worktree `sync/f5a-telemetria`, sem deploy/push/migração externa.

- Heartbeat v4 exige inventory + sync; v1/v2/v3 preservados. O decoder recusa
  campos desconhecidos, duplicados, null e valores fora dos limites em sync.
- Negociação: a central anuncia `heartbeat-sync-v4` no header de **resposta**
  `X-CRMF-Config-Capabilities` de configuração/heartbeat autenticados.
  Ausência, duplicação ou token desconhecido desabilitam v4. Cada observação do
  serviço lê configuração antes do POST; a capacidade não é persistida.
  O header de requisição antigo não muda (centrais antigas o validam estritamente).
- Resumo no JSON singleton existente do spool v5, com janela de até 40 resultados;
  nenhuma tabela/migração nova. Reinício e cancelamento preservam o resumo.
- `data_through` é o instante da última leitura bem-sucedida do ERP em um ciclo
  com delta integralmente lido e aceito (F8), inclusive sem vendas e antes do primeiro
  lote. Não é horário de venda, envio ou fim do ciclo. Reparo/retomada podem manter
  resultado r e avançar frescor após novo delta completo. Falha, delta incompleto,
  orçamento insuficiente para o delta ou intenção pendente não avançam o valor.
  O checkpoint de frescor e o resultado do ciclo são salvos no mesmo UPDATE atômico;
  recibos individuais nunca avançam o frescor. Há proteção contra regressão do relógio.
  O campo interno ReadThrough ignora o antigo DataThrough de venda, inclusive ao
  recuperar spool/intenções anteriores; nenhum timestamp legado é reinterpretado.
- Leituras existentes bem-sucedidas atualizam `erp_last_read_at`; nenhuma consulta
  ERP adicional. Conferência horária registra pending/repairing/ok.
- Modos emitidos: idle (sem lote novo), delta (lote aceito), repair (reconferência
  após bootstrap), blocked (falha/inspeção). Resultado: a sem novidades, p aceito,
  r reparo/retomada/orçamento esgotado, f falha. Falha tem prioridade.
- Campos desconhecidos omitidos. Sem E16: history ausente e initial nunca emitido.
  O contrato já aceita o futuro history (percent independente da razão de meses).
- Volume do spool só é publicado quando reconhecido no inventário. Para respeitar
  4096 bytes mesmo com 26 unidades/strings escapadas, v4 remove primeiro volumes
  opcionais não relacionados ao spool, depois CPU/SO se necessário; preserva sync,
  inventory e a unidade do spool. v1/v2/v3 não sofrem esse ajuste.

## Validação

`python scripts/tasks.py lint-backend`, `test-backend` e `build-backend`: aprovados
no Windows após rebase sobre main (2193e83). O contrato compartilhado
agentcontrol (incluindo sync.go e heartbeat-sync-v4) permanece igual ao da main.
`bash tests/integration/sales-ingestion.sh`: aprovado em PostgreSQL descartável,
sem rede/ERP real; inclui administração, ingestão e overview de 300 lojas
(13,8 ms na última execução isolada, limite de 300 ms).
Uma execução concorrente com compilações falhou em
TestDeviceMaintenanceCancellationRollsBackPartialWork; a execução isolada completa
passou, sem alterar manutenção ou seu teste. Ocorrência registrada, não corrigida aqui.
Testes sintéticos: modos, omissão antes do primeiro ciclo, negociação/retirada,
compatibilidade, limites/JSON exato, ciclo falho/cancelado, retomada, rotação,
reinício, ciclo sem novidades avançando frescor, aceitação parcial e crash entre
recibo/checkpoint congelando frescor, rejeição de timestamps legados e monotonicidade. Sem acesso ao ERP real.

Leituras adicionais: spec principal §6; docs/data/README; resolver storetime;
sessão de observação, coleta de inventário, cliente/transporte operacional,
relógio/ciclo da origem, uso do spool, scripts de validação e testes vizinhos.
F5B integrada anuncia suporte na central; E16 continua responsável pelo backfill.
