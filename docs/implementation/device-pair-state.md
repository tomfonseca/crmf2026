# Pareamento com resultado incerto — confirmação positiva

[ADR0034](../adr/0034-positive-only-pairing-state-confirmation.md),
[autenticação](device-authentication.md), [ingresso](device-ingress.md),
[limpeza](device-maintenance.md).

Progresso: [issue #48](https://github.com/tomfonseca/crmf2026/issues/48).

**Somente fonte e fixtures sintéticas.** Sem acesso a VPS/MariaDB, migração
persistente, chave real, agente instalado ou ativação. Item 10/recuperação
coordenada permanece último. Estado confirmado não significa instalação/coleta.

## Fluxo deliberado

Depois de erro/timeout/resposta perdida em Pair:

1. Conservar a chave original e o estado local incerto. Não repetir código,
   obter novo código para substituição automática, gerar chave, adotar outro
   dispositivo ou resetar o banco/custódia.
2. Solicitar POST `/v1/devices/pair-state/challenge` com somente public_key.
3. Assinar a mensagem abaixo com a chave original e enviar POST
   `/v1/devices/pair-state/confirm` com public_key, challenge_id, nonce, signature.
4. Somente 200 após commit confirma device_id/tenant_id/store_id atuais. Não há
   JWT, sessão humana, renovação de matrícula/código ou admissão de lote.
5. Falha/401/429/503/timeout NÃO distingue desconhecido, matrícula em voo,
   revogação, prova expirada ou indisponibilidade. Conservar a chave; conferir
   estado via nova consulta explícita e, se necessário, gestão QG autenticada.
   Nenhuma resposta negativa autoriza rematrícula automática.

Perda da própria resposta de confirmação permite **outra operação explícita de
consulta**, com novo nonce; não replay do nonce consumido e não Pair. Confirmação
vale no instante da transação: revogação posterior ainda exige autenticação normal
Challenge/Exchange e sessão registrada revalidada. A aplicação futura decide
persistência atômica do binding, nunca tomando resposta parcial como confirmação.

## Prova e armazenamento

```text
PairStateMessage = UTF8("CRMF/device-pair-state/v1") || 0x00 || public_key[32] || challenge_uuid[16] || nonce[32]
```

`internal/shared/deviceproof.PairStateMessage` é compartilhado, com vetor de bytes
exato. Sem timestamp do agente ou código de pareamento. UUID usa bytes canônicos;
HTTP usa UUID string canônica e base64url estrito sem padding para chave/nonce/assinatura.

Migration **00029**, forward-only, adiciona purpose NOT NULL (`session` por default
para desafios anteriores; `pair_state` para consulta). Guard existente passa a
preservar purpose também. Exchange só aceita session; confirmação só pair_state.
Não é possível trocar propósito via UPDATE. Tokens continuam no contrato original.

Nonce aleatório 32 bytes, só SHA256 no banco, TTL <=60s, uso único verificado no
relógio DB depois da criptografia. Hash comparado em tempo constante. Assinatura
bem formatada mas inválida sobre nonce conhecido é consumida e auditada antes de
negar, assim como o protocolo existente. Falha de auditoria/commit não entrega binding.
Nada reabre código ou altera devices/chave pública/revogação/pin.

Lookup por chave usa índice e no máximo dois candidatos: ambiguidade histórica
é negada, sem escolher/adotar/mesclar identidade. Locks seguem tenant → store →
device → challenge, os mesmos da autenticação/revogação. Rede suspensa/loja inativa
não impedem provar identidade; a política comercial viva de lote segue separada.

Os cinco desafios vivos/dispositivo são **compartilhados** entre os dois propósitos.
Compartilha também gates duráveis challenge/token (1000 global,20/IP,5/prova/min,
slots HMAC fixos), ingresso pré-parse/concorrência e servidor/deadlines existentes.
Não há tabela anônima de chaves, novo orçamento, crescimento por IP em claro ou
um segundo limite de cinco independente. Limpeza 00028 já cobre ambos os propósitos;
guarda de inicialização 00027 já considera todos os desafios e eventos device.*.

Solicitação de challenge não revela IDs/binding, mas sucesso/negação pode revelar
que uma chave pública conhecida possui vínculo ativo, assim como o challenge por
UUID existente. Chaves públicas não são segredo; não há listagem/enumeração por
prefixo. Conhecimento de chave permite disputar budget de desafios: gates reduzem
abuso, não provam disponibilidade contra ataque direcionado/distribuído.

## HTTP, cliente e limites da entrega

Duas rotas somente no subrouter explícito NewDeviceHandler, **não montado no router
normal/cmd/server**. Mesmos 4KiB/JSON estrito/no-store/sem cookies/Origin/Referer/
Authorization/query/compressão/selectors; sem corpo ou erro SQL em logs. Cliente
OpenAPI gerado inclui as rotas; o contrato não habilita batches/upload.

`internal/shared/paircheck.Confirm(ctx, api, originalKey)` faz uma consulta explícita:
no máximo um challenge e uma confirmação; API recebida nem oferece Pair/token.
Valida chave consistente sem gerar/adotar/abrir arquivos, limpa clone temporário,
preserva buffer original, aplica contexto <=6s e verifica status, nonce/UUIDs,
no-store/ausência de Set-Cookie. Falha retorna ErrUnconfirmed sanitizado e binding
zero, sem retries, cache, storage ou fallback de chave. Não faz validação temporal
com relógio da loja; servidor decide TTL. Strings/objetos do GC não têm promessa
de zeroização; não logar DTOs, Response.Body, nonce ou assinatura.

O [factory HTTPS restrito](device-client-transport.md)/ADR0035 agora fornece
origem fixa, TLS validado, limites de resposta/I/O e recusa de redirects/cookies/
proxy implícito/retries, provado com este helper em TLS/PG descartáveis. O cliente
gerado sozinho não substitui esse factory. Custódia Windows DPAPI, integração
do agente/UI, persistência local/estado incerto e wiring de produção permanecem
pendentes; nada foi ligado ao cmd/agent/servidor publicado. Operação real de
custódia/edge/limpeza e alertas ainda exige wiring/revisão deliberados. Não é
aceite de recepção/carga/ERP, capacidade, HA, offsite ou restauração coordenada.

## Evidência

A fixture marker-checked/socket-only de device auth usa PostgreSQL/TLS e Ed25519
reais, somente synthetic. RoundTripper de teste deixa o servidor executar/commitar
e perde a entrega de uma resposta Pair e outra de confirmação. O helper falha sem
retry; uma segunda consulta explícita recupera os mesmos IDs, com apenas um Pair,
dois eventos de confirmação e zero sessões. Não há resposta de servidor fake.

A suíte completa de device auth/manutenção/confirmação tem 32 casos top-level
(dez novos de confirmação), repetidos 20 vezes: 640 passes/zero falhas. Go
completo, lint comum/Linux integration, regressões QG/custódia dedicada, Python
(47 testes/22 skips esperados), source/binary govulncheck e pnpm audit passaram
nos escopos executados. Não é certificação de ausência de risco ou capacidade.

Demais testes cobrem replay/uso único, concorrência/um vencedor, domínios cruzados
sem emissão de JWT, purpose imutável, chave desconhecida/ambígua/revogada e
substituição sem adoção, TTL, rollback de auditoria, orçamento compartilhado,
política comercial separada, revogação concorrente e parsing/transporte das duas
rotas. Testes unitários do helper usam a fronteira pública da API para falha
sanitizada/sem retries/preservação de chave/cancelamento; não substituem o TLS/PG.
