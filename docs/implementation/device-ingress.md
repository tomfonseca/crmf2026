# Ingresso de dispositivos — limites e deadlines isolados

Complementa [autenticação](device-authentication.md) e
[custódia dedicada](device-signing-custody.md). Somente fonte e testes locais/
PostgreSQL descartável: sem VPS, MariaDB, publicação, chave real ou migration nova.
Progresso: [issue #46](https://github.com/tomfonseca/crmf2026/issues/46).
Não conclui os itens 6–9 do piloto. Recuperação coordenada permanece item 10, último.

## Capacidade explícita, não ativação

`NewDeviceHandler` agora retorna `*DeviceIngress`, compartilhado pelas três rotas,
e aplica limites **antes** de transporte/JSON/consulta/criptografia do serviço.
`NewDeviceIngress(next, trusted, limits)` é a fronteira reutilizável para testes;
o handler real de máquina continua recusando browser credentials, seletores,
JSON ambíguo, bodies maiores que 4096 bytes e representações não canônicas.

`NewDeviceServer(ingress)` oferece `Serve(listener)`, `ServeTLS(listener, config)`,
`Shutdown(ctx)` e `Close()`. Não abre porta sozinho: o chamador fornece listener
explícito. `Serve` é somente para rede privada atrás de HTTPS no edge; `ServeTLS`
exige certificados estáticos explícitos, TLS1.3/HTTP1.1 e recusa key logging,
GetCertificate/GetConfigForClient e teto de versão incompatível. Não lê/gera
certificados nem faz fallback para plaintext se TLS falhar.

O limiter de conexões fica **abaixo** de TLS, preservando `Request.TLS` real e
handshake/deadlines do net/http. O server padrão/superfície humana e cmd/server
não chamam esse factory. Variáveis reservadas de device auth continuam recusadas
por foundation/pilot-control/pilot-dash. Não adicionar o handler a um servidor
arbitrário e presumir que ele herdou proteção de sockets/headers desse factory.

## Perfil conservador

| Limite | Padrão máximo |
| --- | --- |
| Requests HTTP por instância, todas as rotas/métodos, antes do parse | 600/min |
| Requests por IP normalizado, compartilhados entre rotas | 120/min |
| Requests simultâneos global / por slot IP | 4 / 2 |
| Conexões simultâneas aceitas | 32 |
| Conexões novas admitidas antes de TLS/HTTP | 240/min |
| Headers nominais / body | 8192 bytes / 4096 bytes |
| ReadHeaderTimeout, incluindo handshake TLS | 2s |
| ReadTimeout / contexto de trabalho / WriteTimeout | 5s / 6s / 8s |
| IdleTimeout | 15s |

Limites tipados podem apenas ser reduzidos dentro do perfil, sem zero/negativos,
relações incoerentes ou allowlist de proxy inválida, /0 ou IPv4 mapeado. Até 32 prefixes
copiados, sem alias ao slice do chamador. Source IP usa parser existente: header
forwarded de peer não confiável é ignorado; cadeia confiável ausente/ambígua falha.
Erros/paths desconhecidos/JSON inválido também consomem ingresso. A concorrência
é não bloqueante: 429/Retry-After 1; orçamento de requests: 429/Retry-After 60.
Não há fila de requests em goroutines esperando permit. Rejeições fecham a conexão
e não drenam um body arbitrário; não há leitura de body no gate.

Estado de IP é um array fixo de 4096 slots HMAC, com salt CSPRNG **efêmero de
privacidade**, independente da assinatura. Não armazena IPs/provas/identidades em
claro ou cria linhas no PostgreSQL. Colisão compartilha limite conservadoramente.
Janelas de minuto usam tempo monotônico; resets de contagem não zeram ativos.
Não há ticker/background goroutine por IP. Salt/counters reiniciam com a instância.
Uma instância deve ser compartilhada por toda a superfície; réplicas/novos handlers
não compartilham esse orçamento de memória. Não construir por request ou por rota.

Conexões aguardam permit antes de Accept, sem novas goroutines de aplicação;
no teto de inícios, a conexão excedente é fechada antes de TLS/HTTP e o accept loop
aguarda a próxima janela. Close/Shutdown interrompem também essa espera. Backlog
TCP permanece responsabilidade do kernel/edge. Erros HTTP sintaticamente inválidos
ou TLS podem terminar por EOF/400/431 do net/http antes do handler, sem problem JSON
ou headers no-store; requests que chegam ao handler têm respostas no-store, sem
cookie emitido pelo protocolo. ErrorLog do servidor é descartado para não registrar
peers/erros TLS arbitrários: métricas/alertas agregados seguros ainda são pendentes.

## Deadlines e incerteza

O factory aplica deadlines reais do net/http, não apenas contexto. O ingresso
aplica também ResponseController para leitura/escrita e contexto até 6s; writer
sem suporte de deadlines é recusado antes do despacho, sem ignorar a falha.
Não limpa antecipadamente o write deadline antes do flush final do servidor.
Não usa TimeoutHandler/goroutine destacada que siga consumindo SQL depois da resposta.
O contexto cancela trabalho cooperativo; não preempta código Go arbitrário que
ignore contexto e não faça I/O. O serviço real usa contexto em operações PG.

Shutdown pode exceder o contexto enquanto drena requests ativos; Close é a
interrupção explícita. Disconnect/timeout, inclusive depois de commit, não prova
rollback nem permite repetir matrícula/gerar outra chave. Preserve a original e
confira estado por canal autenticado. A [limpeza agendada](device-maintenance.md)
agora existe em fonte/fixtures, assim como a [confirmação positiva de matrícula
incerta](device-pair-state.md). Operação real/alertas e integração no agente/UI
continuam necessários antes de ativar o consumidor.

## Separação dos orçamentos

Mantidos os limites **duráveis do serviço**, pós-parse: 1000 globais/20 por IP/5
por prova e propósito/minuto, cobrados antes de lookup/crypto. São adicionais,
não substituídos pelos contadores efêmeros do ingresso. JSON malformado não chega
a esse serviço nem cria tentativa no banco; continua limitado pelo ingresso.

**120/IP não é o limite contratado de 120/dispositivo autenticado.** Heartbeat,
config, upload e Authenticate em consumidores futuros precisam de orçamento por
Principal real, além de plano/loja/grace/lookback/módulo/disco. UUID declarado no
body não vira identidade autenticada ou seletor de escopo.

## Evidência e limites

Testes públicos de handler/factory, sem monkeypatch de relógio ou de net/http:
concorrência e permits, proxy copy/spoof, deadlines indisponíveis, contexto,
headers/body lentos, header excessivo, socket de escrita bloqueado, handshake TLS
incompleto, idle expiry, limite de conexões/inícios e shutdown. Testes de gate usam
writer sintético só para observar deadlines; testes de I/O usam sockets reais.

O cliente OpenAPI completa pareamento→desafio→JWT por TLS1.3 no novo factory e
PostgreSQL real descartável. 121 JSONs malformados com XFFs diferentes produzem
120 recusas de formato e um 429 por IP real, sem tentativa durável em PG. O roteador
normal continua retornando 404 para pareamento anônimo. Nenhum teste é agente real,
ERP, evidência de HA/capacidade ou publicação. Os 13 cenários de ingresso foram
repetidos 20 vezes no Windows e 20 no Linux UID65532 sem rede externa (260 passes
em cada ambiente); os 13 testes top-level de device auth/TLS/PG também passaram
20 vezes (260 passes). Go completo, lint comum/Linux, regressão QG, Python e scans
source/binários passaram nos escopos registrados.

Harness `tests/integration/device-ingress.sh TEST_BINARY` requer UID65532 e count
1–20. O runner local compila `internal/server/httpapi` sem tag integration e monta
somente binário/harness read-only em container sem rede, cap-drop ALL,
no-new-privileges, rootfs read-only e tmpfs/CPU/memória/PIDs limitados. Não inicia
PG nem usa volumes persistentes; a evidência TLS/PG vem do harness separado de
device auth com marker conferido antes de migrar.

Limites podem reduzir disponibilidade
por NAT/colisões/abuso do orçamento global; edge, observabilidade e medição continuam
necessários. Não é proteção universal contra DDoS nem orçamento distribuído.
