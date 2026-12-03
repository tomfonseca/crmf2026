# Cliente de dispositivo — transporte HTTPS restrito

[ADR0035](../adr/0035-origin-bound-no-replay-device-client.md),
[confirmação incerta](device-pair-state.md), [autenticação](device-authentication.md),
[ingresso](device-ingress.md).

Progresso: [issue #50](https://github.com/tomfonseca/crmf2026/issues/50).

Somente fonte/fixtures sintéticas; sem VPS/MariaDB, chave real, migração nova ou
persistente, deploy, agente instalado ou ativação. Recuperação coordenada continua
item 10, último. A fachada de identidade não é cliente de upload/telemetria nem transporte de
sessão humana. Incremento posterior: [NewRaw e transferência durável](agent-durable-transfer.md)
introduzem uma capacidade separada de recepção opaca, sem expandir os cinco
métodos, headers ou permissões desta fachada.

## Interface fechada

`internal/shared/deviceclient.New(Config)` constrói sem conectar. Config contém
Origin HTTPS explícita, RootCAs pública opcional e Limits. Não aceita Client,
Transport, proxy, callback TLS/dial, Jar, headers, request editors, destino por
requisição, segredo, chave de dispositivo/MFA ou fallback de custódia.

Origem é canônica e sem path (inclusive barra final), usuário, query, fragmento,
backslash, escape, zona IPv6 ou hostname Unicode/maiúsculo/trailing dot. Portas
são decimais canônicas 1–65535. Literais IP canônicos e nomes ASCII são aceitos;
quem configura deve escolher uma autoridade confiada, nunca derivá-la de ERP,
resposta, arquivo de lote ou entrada pública. DNS/rota/OS trust continuam parte
da confiança operacional; isso não é sandbox SSRF para um operador malicioso.

Raízes explícitas são clonadas; pool explicitamente vazio é recusado. Sem pool,
usa OS trust e falha se indisponível, sem InsecureSkipVerify/autoridade alternativa.
System roots continuam sujeitos à configuração confiada do OS/Go. Não há pin
Leaf de curto prazo/renovação automática ou rotação de chave implementados aqui.

A fachada fornece somente os cinco métodos tipados WithResponse de Pair,
Challenge, Exchange e challenge/confirm PairState, compatíveis com paircheck.API.
Request editors (inclusive nil explícito) são recusados antes de executar callbacks
ou rede. Não expõe cliente gerado mutável, Do, upload, GET arbitrário ou bearer.
O wire privado ainda confere HTTPS/host/path/método/header antes de enviar.

## Política de rede e limites

- TLS **1.3**, verificação de cadeia/hostname normal e somente HTTP/1.1, inclusive
  contra servidor que oferece HTTP2. Sem client certificate/callback/key logging.
- Proxy nil explícito (não ProxyFromEnvironment), Jar nil, sem seguir redirects.
- Sem Origin/Referer/Cookie/Authorization/Accept-Encoding/Idempotency-Key. Requisição
  reconstruída com JSON, Accept fixo e User-Agent estático.
- Keep-alives desabilitados, conexão nova por operação, GetBody nil e sem cache
  de sessão TLS. Sem loop de retry. No Go usado, shouldRetryRequest não repete
  falha de conexão nova; HTTP2 desativado exclui seu caminho especial de retry.
  Fallback/consulta DNS e tentativas de conexão não equivalem a reenviar POST.
- Máximo de quatro operações concorrentes por instância, admissão não bloqueante;
  MaxConnsPerHost acompanha o limite. Não é limite distribuído/per-device, nem
  garantia exata sobre sockets temporários de DNS/Happy Eyeballs.

Defaults: contexto total **5s** por operação; dial **2s**, handshake **2s**, header
**2s**; request até **4096 bytes**, response body até **8192 bytes**, nominal
MaxResponseHeaderBytes **8192**. Limits inteiramente zero seleciona defaults;
configuração parcial/zero/incoerente/maior é recusada. Valores explícitos só podem
diminuir, e dial/TLS/header não podem exceder o total. Request máximo é fixo.

O deadline total cobre envio/leitura de body (não há WriteTimeout independente).
Usa cancelamento/I/O reais do net/http, não preempção arbitrária de Go/OS resolver
ou garantia contra travamento de callbacks/OS. Sem goroutine destacada de request.
Contexto do chamador menor prevalece; Close é idempotente, sinaliza cancelamento
das operações ativas e recusa novas. AfterFunc de lifecycle só cancela contexto
e existe no máximo um registro por operação admitida.

Headers, Content-Length e content type são conferidos; compressed/uncompressed,
qualquer Set-Cookie (mesmo malformado), trailers, redirects ou ausência de no-store falham.
Body é lido com limite +1 **antes** de retornar ao io.ReadAll do cliente gerado;
excesso/erro/timeout nunca retorna prefixo como sucesso nem drena body ilimitado.
Resposta válida é bufferizada, sem request original e com allowlist de headers.

Respostas v1 são objetos planos exatos: sem duplicatas, campos extras/nulls,
nesting ou documento adicional, com UUID/nonce/data e status coerentes. Datas
não são comparadas ao relógio do agente para decidir TTL. Problemas JSON limitados
(401/429/etc.) preservam status/Retry-After; HTML/JSON fora do contrato vira erro
sanitizado. Nenhuma validação local de JWT substitui verificação server-side.

O limite de request é no wire: marshal dos argumentos tipados ocorre antes; não
é defesa contra um chamador Go malicioso que já aloca strings gigantes em memória.
Bodies/DTOs podem conter código/prova/nonce/JWT; não são logados nem persistidos.
GC/strings não oferecem zeroização garantida; transporte não recebe chave privada.

## Falhas e integração

Configuração inválida retorna ErrConfig. Transporte/parser/limite/cancelamento
retorna ErrUnavailable sem URL, body, erro TLS/SQL ou resultado parcial. Erro após
envio pode significar commit realizado: **preservar chave/estado, nunca repetir
Pair automaticamente**. paircheck.Confirm continua sem retry; nova consulta exige
nova operação explícita e nonce. Nenhum erro significa autorização de rematrícula.

Nada foi ligado ao cmd/agent, cmd/server ou perfis publicados. Fonte agora tem
factory e integração real TLS/PG; falta custódia Windows DPAPI/ACLs, vínculo/estado
incerto atômico, spool/retomada, UI/instalação e wiring deliberado com custódia/
edge/limpeza/alertas. Não há criação/rotação de chave, migração persistente ou
mudança de usuário/sessão humana. Não certifica capacidade/HA/DDoS/ERP ou restore.

## Evidência reproduzível

`tests/integration/device-client.sh TEST_BINARY` executa só sockets/TLS sintéticos
sob Linux UID65532, rootfs read-only, cap-drop ALL/no-new-privileges/network none,
sem PG/credenciais/volumes persistentes; contador validado 1–20. Mesma suíte roda
Windows nativamente. Casos: certificados/hostname/TLS12 recusados, HTTP1 mesmo com
HTTP2 ofertado, autoridade/limites/editors, redirects/Set-Cookie/compressão/JSON,
body/header/request enormes, header/body lento, handshake incompleto, cancelamento,
concorrência/Close, conexões novas/sem resumption e POST perdido sem replay.
Proxy de fixture não recebe conexão com env de proxy configurado; como os alvos
são loopback, isso isoladamente não distingue bypass de loopback do stdlib. A
política de produção é definida pelo Proxy nil explícito, não por esse contador.

A suíte marker-checked de device auth adiciona dois testes com cliente restrito,
servidor real com deadlines, PG e Ed25519: os cinco métodos → JWT registrado e
validado; e perda do primeiro SUCCESS WriteHeader **depois do commit** de Pair e
da confirmação. Wrapper Unwrap preserva ResponseController; ingress original não
é bypassado. Segunda consulta explícita recupera vínculo original: um Pair, duas
confirmações auditadas, zero sessões nesse fluxo de retomada. Não são respostas
fake nem evidência de agente/produção.

Onze testes top-level de transporte repetidos 20 vezes: **220 passes Windows +
220 Linux**, zero falhas. Suíte auth/manutenção/estado/transporte: 34 casos
repetidos 20 vezes, **680 passes/zero falhas**. Go completo, lint comum/Linux
integration, regressões QG/custódia, Python (47 testes/22 skips esperados),
govulncheck source e dos dois binários Linux, pnpm audit/shell/diff passaram nos
escopos executados. Scans não provam ausência universal de risco.
