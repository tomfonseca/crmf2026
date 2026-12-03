# Ledger de gerações — experimento PostgreSQL descartável

Continuação da [proposta de gerações](read-generations.md), não uma migração ou
registry de produção. Implementação/testes em
`internal/readgeneration/ledgerexperiment`, **somente com build tag integration**.
Não é importado por server/agent/worker e recusa bancos/perfis normais.

## Pergunta e evidência

Pergunta: o candidato de fence por loja, identidade imutável e replay pode ser
co-confirmado com trabalho SQL na mesma transação, sem regressão por entrega
atrasada? O experimento executa PostgreSQL real com **todos os dados sintéticos**.
Não é ocorrência observada no ERP, homologação do produtor ou prova de que o
futuro Dash está correto. Não contém registros ERP ou fatos analíticos.

A seam é `New`/`Execute`/`Inspect` e o efeito SQL de um consumidor sintético:

- `New`: somente socket scratch/cluster/banco/role literais da fixture; verifica
  session_user=current_user, ausência de atributos privilegiados e memberships.
- `Execute`: primeiro exige `InspectDescriptors` válido e binding esperado pelo
  chamador, depois trava a autoridade **de laboratório** da loja. Não cria/adota
  autoridade ou device. A role runtime não pode inserir/rotacionar essa tabela.
- ID já registrado só é replay se device, sequência e digest concordarem.
  Reutilizar sequência para outra geração ou mudar conteúdo sob o mesmo ID é
  conflito. Replay confirmado não invoca trabalho novamente, mesmo depois de uma
  geração mais nova; é recibo histórico, não declaração de visão mais recente.
- Geração inédita cuja sequência é anterior ao head do mesmo device é obsoleta,
  inclusive em janela de datas distinta. Diferentes devices não compartilham
  ordem numérica. A fixture troca explicitamente a época por sua conexão de setup;
  isso **não implementa** pareamento/revogação reais ou coordenação com controle.
- Trabalho, registro e head compartilham uma transação. Falha do trabalho desfaz
  os três. Consulta por novo pool enxerga o registro previamente confirmado.
- `Inspect` consulta positivamente registro e autoridade no mesmo snapshot de
  statement. Negativo/erro não dá licença para reexecutar ou descartar o spool.
  Positivo não prova sessão, entitlement, snapshot ERP, dados completos ou policy
  futura. Troca de membership também impede uso do objeto já construído.

A serialização é por linha de loja, não lock global. O caso de contenção mantém
uma transação aberta por canais determinísticos: concorrente da mesma loja falha
no lock budget, enquanto outra loja da mesma rede consegue avançar. O caso de
8 chamadas idênticas concorrentes resulta em1 trabalho e7 replays no cenário
executado; não é promessa de throughput ou garantia de capacidade.

## Commit incerto: duas evidências diferentes

Um teste cancela o contexto imediatamente antes do COMMIT para verificar resultado
zero+erro e ausência de retry. **Sozinho, esse teste não prova commit efetivado.**

Outro injeta perda na fronteira **real do protocolo PostgreSQL** pelo socket da
fixture: a conexão observa `CommandComplete(COMMIT)` enviado pelo servidor e fecha
sem entregar o ACK ao pgx. A chamada recebe `ErrUncertain` e resultado zero,
embora o commit já tenha sido realizado. Um novo pool faz `Inspect` explicitamente
e encontra o mesmo ID/seq; o efeito SQL sintético também permanece confirmado.
O trabalho é executado uma única vez. Não há retry automático de Execute.

Esse wrapper de socket existe somente no teste; não é transporte/proxy novo de
produção nem mock de Commit. Não registra consultas/valores/credenciais. Não
prova coordenação distribuída ou recuperação após perda de host/storage.

## Limites do candidato

`Work` é callback SQL **confiável no processo**: usa só a transação recebida, sem
COMMIT/ROLLBACK/SET ROLE ou efeitos externos. Sua interface não é sandbox para
código hostil. Deadline2s é cooperativo para o callback, não preempção de código Go.
SQL tem statement_timeout1500ms/lock_timeout100ms; rollback tem1s separado.
Falha/cancelamento/commit incerto retornam erro e zero; sem loops de retry/drain.

As observações de partes são metadados sintéticos, não Parquet medido.
O [preflight físico de envelope](parquet-envelope.md), acrescentado separadamente,
lê arquivos conservados reais, mas não mede linhas ou produz essas observações. Não há
prova da origem nem avanço de cobertura. Autoridades do laboratório não são
principals reais ou policy viva; ainda não existe transação coordenada
controle↔tenant↔platform. SQLite/DPAPI/sequência antes do snapshot, fencing de
revogação real, fonte coerente, schema/mapper/duplicatas/datas, lookback e limites
comerciais continuam pendentes. Não expor `Work` a requisições ou usar este pacote
como bypass dessas verificações. Nenhum loader/DELETE/tombstone foi adicionado.

SQL da fixture não é migration e recusa banco/cluster/usuário de instalação que
não sejam os literais scratch. As tables estão em generation_lab, **não nos
schemas core/platform/tenant publicados**. O que foi demonstrado é durabilidade
transacional entre conexões da fixture; tmpfs não protege de perda do host.

## Reprodução isolada

Requer imagem local de testes `crmf-pilot-pg-fixture:16` já construída conforme os
runbooks de integração existentes; não usar imagem/pasta/volume de instalação.
Build em Linux; no Windows pode-se usar o toolchain local e `pwd -W` no bind:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go test -tags=integration -c \
  -o /tmp/generation-ledger.test ./internal/readgeneration/ledgerexperiment
image=$(docker image inspect crmf-pilot-pg-fixture:16 --format '{{.Id}}')
docker run --rm --pull=never --network none --read-only \
  --user 999:999 --cap-drop ALL --security-opt no-new-privileges \
  --memory=384m --cpus=1 --pids-limit=128 \
  --tmpfs /tmp:rw,nosuid,nodev,noexec,size=128m,mode=1777 \
  --env CRMF_GENERATION_TEST_COUNT=20 \
  --mount type=bind,src=/tmp/generation-ledger.test,dst=/suite,readonly \
  --mount "type=bind,src=$PWD/tests/integration/read-generation-ledger.sh,dst=/harness,readonly" \
  --mount "type=bind,src=$PWD/tests/integration/fixtures/read-generation-ledger.sql,dst=/fixture.sql,readonly" \
  --entrypoint /bin/bash "$image" /harness /suite /fixture.sql
```

Harness recusa argumentos extras/caminhos arbitrários, UID/capabilities/rootfs/rede
ou /tmp não descartável incorretos, e repetição fora de1..20. Só cria diretório
novo em /tmp tmpfs, PostgreSQL sem TCP e cluster/banco exclusivos. Startup e teste
limitados; encerramento imediato/remoção são **só desse scratch criado pelo script**.
Três binds read-only, sem Compose, portas, secrets ou volumes da instalação.
Trust de socket é exclusivo dessa fixture, não prova de reader-role ERP.
Warning de swap não suportado, se emitido pelo Docker, não é removido nem tratado
como garantia de ausência de swap/capacidade.

O experimento apoia manter esse candidato para o próximo adapter, mas não aprova
produção ou conclui o passo6. Próximo incremento deve ligar observações verificadas
à admissão/persistência reais, sem converter o laboratório em migração implícita.
