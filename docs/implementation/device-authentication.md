# Dispositivos — serviço e HTTP isolados

[ADR0031](../adr/0031-isolated-device-authentication.md),
[emissão QG](store-pairing-codes.md), [preparação offline](offline-sales-ingestion.md).
Este incremento usa somente PostgreSQL descartável e chaves/dados sintéticos.
Não consulta MariaDB ou VPS, não usa identidade humana e não ativa o protocolo
no piloto. Código emitido continua diferente de dispositivo instalado/coletando.
Progresso: [issue #42](https://github.com/tomfonseca/crmf2026/issues/42).

## Serviço e fronteiras

`internal/server/deviceauth.New(pool, signer)` recebe apenas o pool core de runtime
e `NewSigner(ed25519.PrivateKey, keyVersionUUID)` explicitamente construído. O
construtor valida/clona material Ed25519 consistente; não abre arquivos, gera,
rotaciona ou adota chaves. A futura produção exige projeção própria privada e pin
coerente, sem MFA, release, segredo DEV ou chave privada do agente como substituto.
O incremento de [custódia dedicada](device-signing-custody.md)/ADR0033 acrescenta
loader/operador/projeção e pin imutável 00027, testados só em fixture. O factory
explícito `NewPinnedSigner` valida configuração/arquivo/pin; não ativa o servidor.
`NewSigner` continua sem I/O/geração/fallback, para material explicitamente entregue.

- `Pair`: código canônico + chave pública + assinatura de posse. Resolve rede/loja
  pela linha do código, aplica o parser completo de plano/overrides e lock order
  existente, exige loja ativa/revisão atual/código vivo/não revogado/não consumido.
  Registra UUID de dispositivo gerado no servidor, consome código e revoga todos
  os dispositivos anteriores ativos da loja atomicamente. Chave já registrada,
  mesmo revogada/em outra rede, não é adotada. Advisory lock e índice por chave
  evitam corrida/varredura global no caminho de matrícula.
- `Challenge`: UUID de dispositivo ativo, nonce aleatório de 32 bytes, hash-only,
  até 60 segundos e cinco desafios vivos por dispositivo. Não retorna token.
- `Exchange`: nonce exato e mensagem assinada, ambos vinculados aos UUIDs de device
  e desafio. Consumo condicional verifica expiração no relógio do banco depois
  da criptografia. Prova de nonce conhecida com assinatura bem formatada mas
  criptograficamente inválida é consumida;
  prova verificada negada por orçamento de sessões também é consumida. Concorrência
  produz no máximo um token. Até cinco sessões não expiradas por dispositivo.
- Token JWT EdDSA: `typ=crmf-device+jwt`, `iss=crmf-ingest`, `aud=crmf-device`,
  `kid` canônico/configurado, `sub=device`, `tid`, `sid`, `jti`, `iat`, `exp`.
  Até 15 minutos, sem depender do relógio do agente. Banco guarda só SHA256 do token.
- `Authenticate`: confere algoritmo/propósito/kid/claims/tempo e, em toda chamada,
  sessão hash/validade e vínculo/revogação atuais no banco. Sem cache de principal
  humano e sem transformar UUIDs do cliente em contexto de tenant.
- `Principal` é somente identidade de máquina, não `auth.Scope`, vendedor ou
  autorização para abrir pool tenant/enviar lote. Rede suspensa ainda pode provar
  identidade para futuro heartbeat; **heartbeat e política/grace de lotes não
  estão implementados**. Autenticar não é receber/processar dados.

Migração **00025** adiciona tentativas, desafios e sessões com permissões core
restritas, índice de chave pública e guards de identidade/revogação/nonce terminal.
Legado não é corrigido/adotado. Rollback DDL é recusado. Consultas são SQLC.
A migração existe no fonte e foi aplicada somente ao banco efêmero destes testes.

## Mensagens v1 compartilhadas

`internal/shared/deviceproof` não importa configuração, banco ou pacote servidor.
Agente futuro usa as mesmas funções, sem copiar regras de encoding:

```text
PairMessage = UTF8("CRMF/device-pair/v1") || 0x00 || ASCII(code[8]) || 0x00 || public_key[32]
ChallengeMessage = UTF8("CRMF/device-session/v1") || 0x00 || device_uuid[16] || challenge_uuid[16] || nonce[32]
```

UUIDs são 16 bytes canônicos, não strings JSON. Nonce/chave/assinatura HTTP usam
base64url **sem padding e canônico**. Pares/challenges têm domínios distintos.
Nenhum timestamp do computador da loja participa da prova.

## HTTP opt-in e contrato

`httpapi.NewDeviceHandler(service, trustedProxies)` exige dependência explícita.
**Não é chamado por `httpapi.New/newRouter` ou `cmd/server`.** Os cinco paths em
`api/ingest.openapi.yaml` têm implementação isolada, não publicação automática:

| POST | Entrada exata | Sucesso |
| --- | --- | --- |
| `/v1/devices/pair` | code, public_key, signature | 201 device_id, tenant_id, store_id |
| `/v1/devices/challenge` | device_id | 200 challenge_id, nonce, expires_at |
| `/v1/devices/token` | device_id, challenge_id, nonce, signature | 200 access_token, token_type=Bearer, expires_at |
| `/v1/devices/pair-state/challenge` | public_key original | 200 challenge_id, nonce, expires_at |
| `/v1/devices/pair-state/confirm` | public_key, challenge_id, nonce, signature | 200 binding atual, sem token |

Corpo JSON até 4096 bytes; sem nulls, duplicatas, aliases, campos extras, compressão,
query ou documentos extras. Recusa Origin/Referer/Cookie/Authorization: não usa
credencial de navegador nem sessão MFA humana. Nunca emite Set-Cookie. Todas as
respostas são no-store; 400/415 para estrutura/transporte, 401 prova indisponível,
403 transporte de navegador, 429 limite com Retry-After:60 (ou 1 por concorrência
de ingresso), 503 estado não confirmado. Erros antes do handler seguem os limites
de transporte descritos no runbook de ingresso.
Allowlist de proxy é copiada explicitamente, inválida ou /0 recusada. Usa o parser
existente que ignora X-Forwarded-For de peer não confiável. Não logar bodies/DTOs,
Response.Body, código, nonce, assinatura, JWT ou material privado.

Depois do parse estrito, tentativas do serviço são cobradas **antes** da consulta
de identidade/criptografia, em transação separada: por propósito pair/challenge/token,
1000 globais, 20/IP, 5/prova em janela fixa de um minuto. IP/prova viram slots HMAC
secretos (4096 cada), não valores em claro. Colisão divide orçamento conservadoramente;
a tabela cabe em até 24579 posições, sem crescimento com IPs/códigos arbitrários.
Isso não certifica capacidade, não é o orçamento final de 120 requests/device/min,
nem limita por si só tráfego malformado anterior ao parse ou chamadas futuras de
Authenticate. O [ingresso isolado](device-ingress.md) agora acrescenta budgets
pré-parse e servidor com conexões/deadlines reais, somente em fonte/fixtures.

## Falhas e pendências de ativação

Pareamento/Exchange só entregam resultado depois de commit. Erro/timeout pode
significar resultado incerto: preserve **a chave original** e confira estado por
canal autenticado antes de decidir outra matrícula. Não repetir pareamento
automaticamente, gerar substituta, adotar identidade existente ou resetar banco.
A [confirmação positiva](device-pair-state.md)/ADR0034 já oferece prova nova da
chave original e helper de consulta sem rematrícula/retry; migration 00029 só em
fixture. Negação não prova matrícula ausente. Agente/DPAPI/UI/persistência local e
wiring de produção continuam futuros. O [factory HTTPS restrito](device-client-transport.md)
agora existe em fonte/fixtures: origem/TLS/limites fixos, sem proxy/redirects/cookies
ou replay de escrita.

Custódia/projeção/pin e configuração fail-closed já existem em fonte/fixtures;
antes de exposição: preparar/verificar custódia real somente em operação deliberada,
publicar/verificar a gestão QG e o ingresso já implementados, com configuração
real de edge/limites e a [limpeza agendada](device-maintenance.md), já implementada
com lotes limitados/rollback e migration 00028 somente em fixture; completar
integração operacional da confirmação de matrícula incerta e observabilidade/alertas sem segredos. Só então ativação deliberada com cópias básicas.
A [gestão de dispositivos no QG](device-administration.md)/ADR0032 foi implementada
no incremento seguinte, em fonte/fixtures, com revogação autorizada por MFA, alvo
exato e auditoria atômica; não publicada. Não há agente Windows/DPAPI/spool,
heartbeat/config, upload, fila, Parquet, loader ou migração publicada. Autenticação jamais substitui política viva de admissão de
lote, lock de device, lookback, plano/loja/grace, módulo e orçamento de disco.

## Evidência reproduzível

Testes de interfaces usam Ed25519/JWT reais, SQLC/PostgreSQL real, corridas de oito
clientes, rollback após falha de inserção, expiração/replay, assinatura/algoritmo/
propósito/kid/claims, não adoção e revogação. Cliente OpenAPI gerado completa
pareamento → desafio → troca por HTTPS real com certificado de fixture confiado
somente pelo cliente de teste. Nenhuma interceptação de rede substitui o servidor.
Suíte completa repetida 20 vezes: 240 execuções top-level aprovadas, incluindo
corridas e isolamento entre tenants; Go completo/lint/Python/security aprovados
nos escopos registrados, sem executar fixtures no piloto.

`tests/integration/device-auth.sh TEST_BINARY INIT_SQL ROLES_SQL` cria cluster
próprio em `/tmp/crmf-device-*`, apenas socket Unix, marker de cluster conferido
**antes** da migração. Requer `initdb`, `pg_ctl`, `psql` no PATH e UID não root.
Compilar o pacote com `-tags=integration`; sem opt-in/fixture, testes são ignorados.
No Windows, o binário Linux é montado com harness e dois SQLs públicos sintéticos
em container UID999, sem rede externa/volumes persistentes, rootfs read-only,
cap-drop ALL/no-new-privileges, memória/CPU/PIDs/tmpfs limitados. Chaves nascem na
memória do teste e não são publicadas. Isso não é aceite ERP, dispositivo real,
capacidade, recuperação coordenada ou ativação do piloto.
