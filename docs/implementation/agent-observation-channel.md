# Canal observacional autenticado — item 7

Implementado no fonte/fixtures, **não publicado**. Configuração v1, amostra de
relógio do plano de controle e heartbeat **mínimo**, com cliente HTTPS separado
e comandos assistidos usando a identidade original. Não é o scheduler completo,
telemetria completa, conector assinado ou configuração operacional completa.
O handler SCM já compõe presença mínima e fila preparada, sem instalação real.

## Superfície e identidade

- `GET /v1/devices/config`, sem body/selectors.
- `POST /v1/devices/heartbeat`, JSON de até4KiB. Schema1 legado tem exatamente
  `schema_version:1`, `agent_version` (`dev` ou versão numérica major.minor.patch,
  cada parte até65535) e `arch` (`amd64`/`386`). Schema2 acrescenta o objeto fechado
  [telemetry de recursos](agent-resource-telemetry.md); estado do agente não muda.
- `NewDeviceOperationalHandler` é uma capacidade separada, explicitamente criada,
  limitada por `DeviceIngress`/`DeviceServer`. Não é montada em `New`, no handler
  de pareamento, no `cmd/server` ou no runtime publicado.
- Bearer de dispositivo: assinatura/propósito, sessão original, identidade e
  revogação revalidados em **cada** chamada. Tenant/store/device são derivados
  exclusivamente da sessão; nenhum seletor no request.
- Browser/cookies/Origin/Referer, credenciais de proxy, compressão/range, queries,
  path codificado, trailers e framing não suportado são recusados. Respostas
  no-store, sem cookies/segredos/erros internos. O ingresso mantém budgets e
  deadlines nativos; não habilita listener/porta por construção.

Pausa comercial/loja inativa não revogam identidade. Uma identidade ainda viva
pode obter configuração observacional e reportar presença nesses estados. A
admissão de captura/lotes tem política separada e não é relaxada por essa leitura.
Revogação ou sessão expirada recusam ambas as operações. `401` não é interpretado
como prova específica de revogação, nem licença de parear novamente.

## Configuração v1 e relógio

Campos exatos: `schema_version`, `device_id`, `tenant_id`, `store_id`,
`config_version`, `server_time`, `session_expires_at`, `hot_interval_seconds`,
`heartbeat_interval_seconds`, `capture_authorized`, `connector_available`,
`commands`.

- Intervalo vem do plano **e overrides**, usando o parser completo existente.
  Plano ausente retorna `null` (desconhecido), nunca zero/default. Override
  inválido falha; não é substituído silenciosamente pelo plano base. Mesmo
  presente, é um valor configurado/reportado, não elegibilidade de extração.
- `server_time`: amostra UTC canônica do **PostgreSQL de controle**. Expiração é
  da sessão/hash original, com diferença positiva de até15minutos. O cliente não
  usa `time.Now()` do Windows para validar expiração JWT ou decidir dia ERP.
  TLS continua sujeito à política normal de validade de certificados do SO.
- **Esse relógio não é `SELECT NOW()` do MariaDB e não substitui o relógio de
  referência da extração exigido pela especificação.** Nenhuma janela/data/cursor
  de negócio é calculada a partir dele.
- `config_version`: SHA256 com domínio próprio sobre identidade e política
  estável v1. Mudança de intervalo muda o digest; nova amostra temporal/sessão
  não muda. Não é assinatura de conector, fence ou autoridade de substituição.
- `heartbeat_interval_seconds:60`, `capture_authorized:false`,
  `connector_available:false`, `commands:[]` são obrigatórios neste v1. O decoder
  recusa uma resposta que tente habilitar captura, conector ou comandos. Essas
  capacidades exigem contrato versionado/verificação próprios, não mudar o bool.

O corpo é estrito/bounded: sem extras, aliases de caixa, duplicatas, trailing
JSON ou null fora do intervalo desconhecido. IDs canônicos e vínculo devem
coincidir exatamente com o estado protegido do cliente. Relógios/versões não
são recebidos de flags nem persistidos sobre a configuração original do agente.

## Heartbeat mínimo, sem falso aceite

Sob os locks originais de `WithSession`, atualiza somente `agent_version`, `arch`,
`last_heartbeat_at` e `updated_at` do dispositivo autenticado. Cadência mínima de
60segundos usa o relógio do banco; concorrência tem um único vencedor. Outra
chamada precoce retorna429/Retry-After60. Falha posterior no callback/commit não
retorna sucesso nem deixa update parcial reconhecido.

Não sobrescreve chave, binding, revogação, target de release, último lote ou erro
existente. Schema1 não coleta recursos. O agente atual envia schema2, com Windows,
disco e spool conhecidos ou null; migration31 mantém só o snapshot atual consultivo.
ERP/conector/updater e sucessos/erros por stream ainda não são coletados; não se
inventam zeros ou `db_reachable:true`. Ver [limites/compatibilidade v2](agent-resource-telemetry.md).

Um POST é uma nova observação de presença, **não prova de saúde instalada** nem
recibo exato identificável de uma escrita antiga. Não usar esses campos no lugar
de trial/versão/PID/stamp/diagnóstico RO do updater. Resposta perdida significa
não confirmado; o cliente não repete POST e não declara que não houve commit.
Próxima observação de cadência não autoriza replay de lote, captura ou comando.

## Cliente e CLI assistidos

`deviceclient.OperationalClient` tem só `Configuration`/`Heartbeat`, origem e
identidade fixas, trust clonado, TLS1.3/HTTP1, sem proxy, cookies, redirect,
compressão, keepalive, retry, request editor ou destino arbitrário. Token só em
memória, não em argv/log/arquivo. Limites de I/O/corpo/concorrência existentes;
Close cancela inclusive corpo ativo. Não amplia as capacidades de pareamento,
upload ou download.

No agente:

```text
agent control-status --state <estado-original>
agent heartbeat-once --state <estado-original>
```

Abrem o estado original, usam sua chave DPAPI/origem/binding para obter sessão e
recusam vínculo errado/perda de resposta sem reparear. Heartbeat usa versão do
build e arquitetura do executável, sem flags para inventá-las. Saída só após
fechamento confirmado. Não altera `config.json`, `secrets.bin`, spool ou schema.
Ambiente original autorizado e endpoint operacional composto precisam existir;
sem endpoint não há fallback para outro servidor/conta/identidade.

**Não colocar esses comandos em loop de60segundos:** cada comando assistido
obtém sessão nova; o servidor limita a cinco sessões vivas de15minutos. `Store.NewObservations` já fornece sessão/worker em biblioteca com token só em
memória, validação da custódia original por observação e cadência de60segundos.
Reutiliza a sessão; renova proativamente quando o GET autenticado informa até2min
restantes, ou faz no máximo uma nova prova original após um GET negado. Nunca
usa o relógio Windows para expiração, repete auth POST incerto, renova+repete um
heartbeat negado/perdido ou cria identidade nova. Close cancela I/O e espera a
observação ativa antes de limpar a referência ao token; não promete secure erase.
Não pode interromper callback arbitrário do chamador: o dono deve limitar esse
callback e esperar `Run` terminar antes de fechar o estado original.
`Run` para na primeira observação/callback não confirmados, sem replay automático.
O handler SCM agora compõe `Observe` e `ObservationSession.QueueOnce` num único
loop dono, sem iniciar um segundo `Run`. Primeiro heartbeat é confirmado antes
de Running/fila; sessão só é fechada após o ciclo parar e antes do estado. As
operações da fila recebem o bearer exclusivamente pelo provider privado, sem
expor getter/flag e sem autenticação nova para cada lote/ciclo. Um GET fresco
verifica vínculo/revogação/tempo restante antes de cada passo da fila; negar uma
escrita nunca causa refresh+replay dessa escrita.

Presença tem prioridade quando os dois timers estão prontos. Próxima presença é
contada60segundos **após confirmação**, não ticker absoluto: latência variável
não provoca POST precoce/429. I/O serializado da fila (ciclo até90s) pode atrasar
o heartbeat; não há SLA realtime. Qualquer ciclo/log não confirmado mantém a
semântica fail-closed anterior e para o serviço, conservando dados. Este incremento
não introduz modo comercial/degradado persistente ou telemetria rica de erro.

**Compatibilidade operacional:** este build exige configuração v1/heartbeat v2 e migration31 na
origem original antes de instalar/selecionar a versão. Falha de trust, vínculo,
negação ou resposta inicial perdida impede Running; não há fallback silencioso.
A API publicada ainda não compõe essas rotas. Testes lógicos não instalam serviço.
Token é compartilhado apenas dentro do processo CRMFAgent; coordenação com updater
e outros produtores continua pendente. Scheduler/jitter, relógio MariaDB,
conector assinado, telemetria completa e comandos seguros seguem pendentes. Ausência de assinatura de distribuição não bloqueia essa programação.

## Validação e limites do aceite

Testes do protocolo/cliente cobrem corpo estrito, desconhecido≠zero, digest,
trava de capacidades v1, binding estrangeiro, TLS/trust, browser/selector,
resposta perdida sem replay e Close de corpo ativo. Suítes Windows do estado
protegido usam DPAPI real e posse da chave original sobre TLS sintético; recusas
não mudam config/ciphertext nem persistem token/senha em claro.

Fixture PostgreSQL+TLS exercita plano/override/clock/sessão reais, pausa comercial,
revogação/expiração, cadência concorrente, rollback de callback e role restrita.
Somente cluster nonce-owned, sem rede e sem volumes persistentes; não é banco da
loja/VPS. Nenhum acesso ao ERP, migração aplicada em banco existente, captura,
publicação ou serviço instalado constitui parte deste incremento.
