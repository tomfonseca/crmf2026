# F9 — cold resiliente (entrega parcial)

## Implementado
- `history_parts.attempts` deixa de controlar elegibilidade. Satura em 2147483647
  (x86), sem esgotar tentativas; v6 existente não requer recriar tabelas/partes.
- Regressão sintética reproduz o estado autorizado de `history-copia/state.db`,
  aberto somente com `mode=ro`: dia 2026-12-02, parte 1, zero linhas, attempts=20,
  received=0. Fixture usa identidade e payload novos, sem copiar dados reais.
  Antes da correção: calls=1 após 25 novas tentativas; depois: calls=26, uma só
  captura e a mesma chave/geração. Também testa saturação x86.
- Relógio cold independente: recuo exponencial de 1–60 min, jitter de até 25%
  abaixo do teto de cada intervalo; reinício pode antecipar a próxima tentativa,
  mas não troca a chave nem relê geração pending. Sucesso/ociosidade zera recuo.
- Eventos Windows 101/104 incluem etapa e motivo de vocabulário fechado, com
  limite de um evento por par a cada 15 min por processo. Nunca texto de erro,
  corpo, título HTTP não confiável, caminho, token ou valor ERP.
- Cliente preserva status HTTP até em respostas inválidas/HTML, mantendo
  `errors.Is` dos sentinels. Recusas cold conhecidas conservam seu código.
- Gate de release extrai operações de `api/ingest.openapi.yaml` e valida o JSON
  adaptado da MESMA imagem/configuração instalada inventariada pela F7.
  Fallback humano `/v1/*` não conta como rota machine. O arquivo pipeline é um
  overlay: verifica todas as operações batches e capture-authorization que ele
  possui; autenticação/instalação continuam herdadas e verificadas no inventário
  completo. Não altera roteamento remoto nem inventa um Caddyfile instalado.
- Alvo installer produz MSI 0.4.2 x64/x86, não instala.

## Bloqueios — não declarar F9 integralmente concluída
- Atualização: cópias autorizadas em `D:/crmf/medicoes/logs-1415` lidas sem
  alterar evidência/ACLs/serviço. JSONL confirma ciclo 17:14:55.810Z–17:16:33.259Z,
  `duration_ms=97448` (97,448 s), acima dos 90 s de preparedCycle. O evento de
  abandono de lote SEM ARQUIVO é 14:15:11 local (17:15:11Z): antecede o término
  desse ciclo. Logs sem PID/correlação e eventos SCM fornecidos não demonstram
  que esse ciclo gerou aquele arquivo ausente; essa atribuição continua aberta.
- Defeito de cancelamento reproduzido no caminho Begin/Append/Seal/Prepare:
  prazo entre etapas deixa reading; depois de Seal pode deixar ready sem intent.
  Regressão ficou vermelha antes da correção (etapas begin/append/seal/prepare).
  Isso confirma o estado intermediário por prazo, NÃO a ausência física do
  arquivo do incidente. A correção hot agora usa `StageSyncBatch`: uma página
  já lida gera arquivo fsync+close e ready/request/inline/intent num único commit
  SQLite, sob a trava do spool. Deadline/stop só fecham admissão; gravação local
  admitida usa WithoutCancel e termina. ERP/rede mantêm o contexto original.
  Falha confirmada desfaz catálogo e remove só o arquivo novo. Commit incerto
  ou falha real de disco preserva evidência e bloqueia: não há promessa de
  transação distribuída filesystem/SQLite, nem reparo cego após queda de energia.
  As APIs diagnósticas de captura parcial mantêm seu contrato conservador;
  o sincronizador automático não usa mais a sequência fracionada.
- Testes cobrem deadline em seis fronteiras (incluindo antes/depois do commit),
  401 linhas/várias páginas, nenhum efeito antes da admissão, visibilidade por
  outra conexão SQLite, rollback por falha no intent, reabertura e recuperação
  da mesma chave pending sem avançar checkpoint sem recibo.
- Autoteste real `CRMF_SERVICE_INTEGRATION=1 go test
  ./internal/agent/privatefs/servicetest -run TestVirtualServicePrivateFiles
  -count=1 -v` falhou explicitamente em ambos os arches: requer administrador
  elevado. Nenhum substituto de token ou instalação real foi usado.

## Validação
- lint-backend, test-backend, build-backend; Go Windows 386; harnesses
  agent-portable e sales-ingestion; integração PostgreSQL/MariaDB/Azurite;
  captura Mailpit e Trivy 0.76.2 HIGH/CRITICAL da imagem: executados localmente.
  O primeiro test-backend concorrente com build/lint atingiu timeout SCM; a
  repetição sequencial passou. Execução remota do GitHub não foi disparada.
- Revalidação da correção de prazo: lint/test/build backend, todos os testes
  Windows 386 (1485 passaram), harnesses portable/sales e integration passaram.
  Uma execução atingiu o timeout externo de 240 s e outra o limite diagnóstico
  de 150 s da suíte deltasync; a execução completa com orçamento maior passou.
  MSI 0.4.2 x64/x86 regenerados sem instalação. Autoteste SCM elevado continua
  pendente; seu bloqueio acima não foi contornado.
- Leituras auxiliares: pacotes deltasync/source/history/spool/managed/deviceclient/privatefs,
  serviço e testes vizinhos, scripts tasks/build/release, CI, Caddy/Compose,
  harnesses, README/runbook, glossário e ADR0044; necessárias para compatibilidade.
