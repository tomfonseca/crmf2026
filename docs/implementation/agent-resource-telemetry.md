# Telemetria de recursos — heartbeat v2 (item7)

Implementada no fonte/fixtures; não publicada nem instalada. Complementa o
[canal observacional](agent-observation-channel.md), sem liberar captura, conector,
comandos ou carga. Não é a telemetria completa da especificação.

## Inventário v3 em desenvolvimento

O [fluxo novo de instalação](device-installation.md) acrescenta heartbeat schema3
com inventário operacional autenticado (SO, CPU, RAM instalada e unidades locais).
É opt-in por perfil vinculado a dispositivo esperado e requer migration32.
Não altera bytes nem promove automaticamente instalações v1/v2. Novos campos não
são aceitos dentro de schema2. Não há coleta/publicação real ou instalação
homologada implícita nessa extensão; limites do request permanecem 4KiB.

## Contrato fechado e desconhecido

A mesma rota `POST /v1/devices/heartbeat` aceita os corpos disjuntos:

- schema1: versão do agente/arquitetura, exatamente como antes;
- schema2: mesmos campos e `telemetry` obrigatório, objeto fechado e até4KiB no
  request completo. A resposta continua configuração observacional schema1.

Campos obrigatórios dentro de telemetry, todos nullable:

- `windows_version`: major.minor.build de `RtlGetVersion`, sem hostname/usuário,
  edição, serial ou subprocesso. A camada de compatibilidade do Windows pode
  afetar essa amostra; não é atestado de segurança do SO.
- `disk`: `total_bytes`, `free_bytes`, `available_bytes` via `GetDiskFreeSpaceEx`
  sobre o estado original privado. Disponível é relativo à conta do processo,
  livre é do volume. Sem volume ID/path. Inteiros não negativos até2^53−1,
  disponível≤livre≤total. Falha retorna null, nunca zeros inventados.
- `spool`: bytes físicos lógicos dos arquivos observados, bytes só dos Parquet e
  contagens de lotes reading/ready/abandoned e transferências prepared/uncertain/
  raw_received. Bytes incluem originais preservados/abandonados/recebidos; não
  representam só backlog enviável, espaço alocado NTFS/compressão ou linhas ERP.
  Zero é permitido somente após observação positiva. Não é cobertura/integridade
  financeira nem autoridade de deletar. Limites locais atuais:128lotes/64MiB.
- `updater_version`: null no coletor atual; o codec só aceita build limitado caso
  um produtor explícito o forneça, mas o servidor não o trata como prova de release.
- `connector_version`, `erp_version`, `db_reachable`, `streams`: **somente null
  neste v2**. Ainda não há coleta/verificação/freshness de origem/streams aprovada
  por esse protocolo. Nem um diagnóstico anterior de startup vira automaticamente
  `db_reachable:true`. Não consultar ERP para esconder essa ausência.

Cada observação v2 do agente reconstrói os recursos a partir do estado original;
não aceita métricas de flags/ambiente ou reenvia último valor conhecido como atual.
Campos ausentes, extras, aliases, duplicatas, null em contadores e relações
inconsistentes são recusados. Windows não disponível em outro GOOS retorna null,
não uma versão Linux fingindo ser Windows. Falhas dos recursos independentes
podem retornar partes conhecidas e outras null; cancelamento global não vira POST
parcial confirmado. Métodos nativos/FS têm os limites de cancelamento do SO.

## Leitura local sem migração

`spool.ObserveUsage` abre somente SQLite **existente** com `mode=ro`, sob a lease
original/marker e verificações privadas já usadas pelo spool. Não cria diretórios,
SQLite, IDs, tabelas, journal, recibos ou upgrades de schema1–3. Recovery que precise
escrita não é feito por essa observação: amostra indisponível/null. Arquivo ausente,
writer ativo, inventário estrangeiro, erro/inconsistência ou fechamento não
confirmado não viram zero nem reparo. Originais ficam preservados.

Inspeciona catálogo/artefatos limitados antes de somar tamanhos; pode ler/hashing
até o orçamento local mais de uma vez pelos validadores existentes. Não é uma
varredura rápida garantida nem promessa realtime de60s: disco lento pode consumir
o deadline do ciclo. O total é tamanho lógico de arquivos, não reserva de quota
futura nem `free_bytes` do volume. As contagens são do catálogo validado, não
indicadores de negócio. Nenhum ID, data ERP, row, senha ou erro livre vai no corpo.

## Servidor: somente snapshot atual e consultivo

Migration fonte `control/00031_device_observations.sql`, **não aplicada em banco
existente**. Uma linha atual por dispositivo imutável, com timestamp do heartbeat
PostgreSQL, schema recebido e JSONB limitado. Sem histórico/TTL/deletion inventados.
Só a role core recebe SELECT/INSERT/UPDATE explícitos; não há grants públicos.

`WithSession` mantém vínculo original, revogação e cadência60s. Snapshot e presença
são gravados na mesma transação; falha posterior de plano/sessão/commit não produz
reconhecimento parcial. Produtor schema1 limpa o snapshot mais novo para null
na mesma transação, evitando métricas antigas apresentadas como atuais. Não se
altera target, chave, store/tenant ou último resultado/erro de streams para
acomodar o corpo. O schema e os codecs fecham o conteúdo: versão/dados reportados
continuam não confiáveis para saúde instalada, admissão ou decisão de rollback.
Não há endpoint de leitura/admin UI novo neste incremento.

## Compatibilidade e testes

O agente/SCM e `heartbeat-once` passam a enviar schema2. Antes de instalar/selecionar
este build, a **origem original** deve ter decoder v2 e migration31 prontos.
Ausência/negação não provoca downgrade silencioso, outro endpoint ou POST replay;
startup não anuncia Running. Runtime publicado segue sem wiring device/observação.
Backend novo continua aceitando schema1; config schema1 e estado original do agente
não mudam. Compartilhamento de token e logs fechados do incremento anterior ficam.

Testes nativos exercem amostras Windows/FS/SQLite reais e TLS sintético, ausência
como null, schema1 sem alteração de bytes/schema, writer ocupado, inventário
estranho e nested JSON estrito. OpenAPI embarcado é validado contra exemplos dos
dois schemas. Teste PostgreSQL novo cobre snapshot/clock atômicos, limpeza legacy
e rollback: quando o Docker local estiver indisponível, compilação/lint não contam
como execução dele. Aceite instalado/produção e telemetria completa seguem abertos.
