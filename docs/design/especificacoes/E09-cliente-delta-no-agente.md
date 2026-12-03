# E09 — Cliente do caminho curto, token em cache e repetição segura (agente)

## Objetivo
No lado do agente (rede e fila local), sem ainda ligar o ciclo contínuo (E12):
1. `deviceclient.RawClient.Inline(...)` falando o contrato `POST /v1/batches/inline` definido na
   spec da E08 (copiado abaixo).
2. **Token em cache** em `managed.Store.access`: reaproveitar o token até perto de expirar, em vez
   de desafio + troca a cada operação.
3. **Envio inline durável com repetição segura** na fila local: intenção gravada antes, mesma
   `Idempotency-Key` e mesmos bytes em cada tentativa, backoff com teto, e nada de reenviar quando
   a identidade do lote não puder ser provada.

## Contrato (da E08; não altere o OpenAPI nem o servidor)
`POST /v1/batches/inline`, cabeçalhos `Authorization: Bearer`, `Idempotency-Key: <uuid>`,
`Content-Type: application/octet-stream`, `X-CRMF-Announcement: <base64url sem padding do JSON
canônico do anúncio v2>`; corpo Parquet 1 B–256 KiB; 200 com `rawprotocol.Processing`;
mesma chave + mesmo anúncio = mesmo resultado; mesma chave + anúncio diferente = 409.

## Fora de escopo
Servidor e OpenAPI (E08), ciclo/marca-d'água (E12), intervalo vindo do plano (E13).

## Base e leitura (≈ 1.500 linhas)
Base `1ac83a7`. `internal/shared/deviceclient/raw.go`, `transport.go`, `raw_test.go`
(padrão de servidor falso), `internal/agent/transfer/transfer.go`, `internal/agent/spool/transfer.go`,
`spool.go` (esquema e versões), `internal/agent/managed/auth.go`, `work.go`,
`internal/shared/rawprotocol/processing.go`, `internal/batchmeta/announcement.go`.

## Mudanças
1. `deviceclient`: rota `/v1/batches/inline` no `rawRoute`; cabeçalho `X-CRMF-Announcement`
   permitido só nessa rota no `doRaw`; limite de corpo 256 KiB; resposta decodificada com
   `rawprotocol.DecodeProcessing` e conferida contra o anúncio enviado.
2. `managed`: cache do token em memória (nunca em disco), invalidado em 401, em mudança de
   identidade e alguns segundos antes de expirar (usar a expiração devolvida pela troca; se não
   houver, não cachear). Sem log do token.
3. `spool`/`transfer`: caminho `SendInline` novo, sem alterar `Send`/`Reconcile`/`Complete`:
   - registro durável da intenção (estado novo ou reaproveitado, à sua escolha, **com migração
     aditiva da fila local** se precisar; lotes antigos continuam válidos);
   - até N tentativas (padrão 5) com backoff exponencial e jitter, **só** para erro de rede/5xx/429;
     4xx de validação e 409 param e marcam o lote para inspeção;
   - cada tentativa usa a mesma chave e os mesmos bytes selados (hash conferido antes de enviar);
   - sucesso grava o recibo de processamento.
4. Documente no código por que a repetição é segura (idempotência da E08) e quando não é.

## Testes
Servidor falso (padrão `raw_test.go`): sucesso; queda após o servidor gravar (resposta perdida) →
repetição devolve o mesmo recibo, sem duplicar; 5xx/429 com backoff; 409 e 4xx param; corpo
adulterado no disco → recusa local antes de enviar; cabeçalho só nessa rota; token reutilizado
entre chamadas, renovado em 401 e perto da expiração. Testes existentes da fila e do transfer
inalterados. `lint-backend`, `test-backend` (inclui Windows: rode no Windows).

## Aceite
Tudo verde; nenhuma mudança no servidor/OpenAPI; agentes antigos e lotes existentes compatíveis.
