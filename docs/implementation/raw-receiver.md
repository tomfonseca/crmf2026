# Receptor isolado — conservação de bruto

Incremento do item 8 que permite desenvolver o envio do item 7 sem publicar uma
carga analítica. Implementado em `internal/server/rawreceive`, com HTTP explícito
`httpapi.NewRawReceiverHandler`. Contrato em `api/ingest.openapi.yaml` e cliente
Go regenerado. **Não montado em `cmd/server`, no router humano ou no piloto.**

## Lista de tarefas

- [x] Reserva durável com identidade autenticada e UUID de requisição persistível.
- [x] Conservação por streaming com tamanho/SHA-256, sem substituir originais.
- [x] Consulta por lote ou UUID de requisição após resposta perdida.
- [x] Reconciliação explícita após arquivo selado e confirmação SQL falha.
- [x] Limites persistentes, política ao vivo e isolamento entre dispositivos/redes.
- [x] Ensaios sintéticos PostgreSQL, TLS, concorrência, revogação e falhas.
- [x] Exercitar o spool real do agente com 201 linhas sintéticas via TLS, conservando
  o lote local. Integração dos módulos em Linux, **não serviço Windows/uploader pronto**.
- [ ] Homologar wire/privacidade; formato local permanece experimental.
- [x] Implementar o [módulo de transferência durável](agent-durable-transfer.md),
  com UUID/intenção persistidos antes de enviar e recuperação explícita.
- [ ] Integrar esse módulo à custódia/configuração, CLI e serviço do agente.
- [ ] Definir operação contínua: retenção autorizada, recuperação de tentativas
  incompletas, backup do bruto, janela histórica/lookback e política de carência.
- [ ] Ativar perfil de runtime com custódia de assinatura independente, TLS,
  storage/registry originais e guards de implantação.
- [ ] Validar/processar/carregar idempotentemente e conferir os indicadores.

## Perfil limitado, não homologação

Este perfil é **conservação opaca**, com `raw_only:true` e
`deletion_authorized:false` em todas as respostas positivas. `row_count` é apenas
a declaração original; não foi contado nem reconciliado com Parquet. Receber bytes
inválidos como Parquet também pode conservar um bruto íntegro: não há decoder,
aceite financeiro, cobertura, fila, substituição de dia ou efeito no Dash.

O rótulo de conector é escolhido explicitamente no construtor, um único valor sem
wildcards. Não constitui aprovação do wire. Não alterar `parquet_wire_approved`
nem enviar ERP real só porque existe este receptor.

Admissão conservadora inicial:

- identidade device/JWT/sessão e vínculo atuais, sem sessão humana;
- tenant pronto, ativo/trial; assinatura `active` ou `trialing`; módulo `core`;
- loja ativa em `America/Sao_Paulo`;
- um dia civil: `hot` hoje ou `cold` ontem, calculados pelo relógio do PostgreSQL;
- 1 byte–4 MiB por lote, inclusive um Parquet que declare zero linhas;
- 128 reservas e 64 MiB anunciados no **registry inteiro**; reservas incompletas
  também consomem orçamento, sem expiração, limpeza ou devolução automática;
- 120 operações autenticadas por dispositivo/minuto, debitadas em transação
  anterior à operação, inclusive quando política/lookup/corpo falham;
- ingresso nativo também limita IP/processo/conexões e tempos reais de I/O.

Esses limites são defensivos de um perfil isolado, **não capacidade operacional
nem regras comerciais finais**. `past_due` é recusado aqui até a definição da
carência, sem revogar a identidade; consulta de estado continua disponível.
Não implementa histórico de meses, janeiro–abril ou o lookback do piloto.

## Protocolo

Os recibos também devolvem device_id/tenant_id/store_id resolvidos no servidor,
para conferência contra a identidade original protegida do agente. Não são
seletores aceitos nas requisições nem evidência de processamento analítico.

Todos os endpoints exigem exatamente um `Authorization: Bearer <device JWT>`.
Sem cookies, Origin, Referer, query, Content-Encoding, Range/Content-Range ou
credenciais de navegador. Respostas sem cache/cookies ou detalhes SQL/payload.

1. Agente conserva o lote **selado** e um UUID `request_id` antes da rede.
2. `POST /v1/batches`, `Content-Type: application/json`, header
   `Idempotency-Key: <request_id>` e os nove campos de `BatchAnnouncement`.
   Sucesso 201 devolve `batch_id` gerado no servidor e estado `reserved`.
3. Sem resposta confirmada, `GET /v1/batches/by-request/{request_id}` com a
   identidade original. POST duplicado retorna 409: não serve como retry cego.
4. `PUT /v1/batches/{batch_id}/content`, tipo `application/octet-stream` e
   Content-Length explícito. O registry confirma `uploading` **antes de ler o
   corpo**. Uma única tentativa; nada de range, reset, reenvio ou cursor ERP.
5. Tamanho/hash exatos → `rawbatch.Put` sela arquivo/recibo → nova conferência
   integral → transação confirma `raw_received` → resposta 200.
6. Resposta incerta: conservar o lote local e consultar `GET /v1/batches/{id}`.
   Se o recibo selado existe mas a finalização SQL falhou, a consulta pode mostrar
   `state: uploading, raw_verified: true`. `POST /v1/batches/{id}/complete`, sem
   corpo, reconcilia explicitamente após nova política/conferência.

`raw_verified:false` durante `uploading` **não prova ausência**, venda zero ou
permissão para repetir PUT. Essa tentativa permanece bloqueada; a recuperação
operacional ainda precisa ser definida. Arquivo órfão/corrompido ou recebido no
registry mas ausente no storage retorna resultado incerto, nunca sucesso parcial.
Até um resultado positivo conserva o lote local; não há autorização de exclusão.

## Transações, disco e custódia

Migração control `00030_raw_reception.sql`, irreversível por rollback automático.
Reserva guarda identidade, chave de requisição e anúncio imutáveis. Trigger
permite apenas `reserved → uploading → raw_received`. Runtime não ganha DELETE.
Um advisory lock global serializa a reserva do orçamento entre tenants.

`deviceauth.WithSession` mantém o vínculo/sessão ao vivo e os locks existentes
através de cada operação e commit; callbacks impõem política própria. A sessão é
conferida novamente após o callback. O upload tem duas transações separadas:
marcar a tentativa e conservar/finalizar. Efeitos no disco podem sobreviver à
falha da segunda transação; o estado anterior nunca é presumido nem apagado.

Storage Linux privado pré-existente, com UID proprietário, raiz sem symlink e
identidade revalidada por `rawbatch.Store`. Usar raiz e registry dedicados ao
mesmo perfil. Arquivos/recibos imutáveis são novamente lidos e hasheados em toda
confirmação positiva. Não há adoção de arquivos junto a uma reserva `reserved`.
Não há atomicidade PostgreSQL+filesystem, proteção coordenada contra rollback,
prova de queda elétrica, restauração/offsite ou sincronização com backup.

O serviço usa contexto de 5 segundos. Um `io.Reader` arbitrário ou fsync de um
filesystem travado não é interrompível só por contexto: a superfície HTTP exige
`NewDeviceServer`/TLS e seus deadlines/limites, não um `http.ListenAndServe` sem
proteções. O ingresso de identidade mantém 4 KiB; apenas o receptor opta por 4 MiB.

## Evidência reproduzível

Testes em `internal/server/deviceauth/raw_receiver_integration_test.go`, no mesmo
harness descartável `tests/integration/device-auth.sh` da autenticação:
PostgreSQL socket-only, network-none, tmpfs exclusivo, usuário não privilegiado,
mounts de teste read-only, sem volumes/credenciais persistentes ou ERP real.
Compilar `go test -tags=integration -c ./internal/server/deviceauth` para Linux e
usar esse harness na imagem de fixture PostgreSQL do projeto. Não apontar a suíte
para DEV persistente/produção: ela exige marker/namespace próprios antes de migrar.

Cobertura: bytes opacos, consulta por UUID original, reabertura, hash/corrupção,
corpos curtos/longos/hash errado, proibição de retry, falha SQL depois de selar,
reconciliação explícita, autoridade compartilhada com isolamento entre redes,
revogação, política ao vivo, orçamento, imutabilidade, disputa de reserva/upload,
TLS real, cliente gerado e spool do agente sem excluir a origem. Testes não são
homologação do Windows service, do ERP ou da operação de produção.

Validação deste incremento: 42 testes de integração de topo por rodada (8 do
receptor), em três rodadas consecutivas; testes Go nativos Windows amd64
(incluindo o pacote HTTP completo) e recorte 386; vet; lint Windows e Linux com
tag integration sem issues; govulncheck do recorte sem vulnerabilidades reportadas.
Não é uma aprovação da suíte Go global nem prova de recuperação coordenada.
