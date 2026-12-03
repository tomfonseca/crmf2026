# Linx Big — ensaios sintéticos de cursor e consistência

Complemento do [passo6](linxbig-mapping-homologation.md). A suíte na fronteira SQL
usa MariaDB10.4.34 descartável e dados **exclusivamente sintéticos**, sem consultar
o ERP original. A homologação real privada posterior é descrita em seção separada,
sem transformar registros reais em fixtures. Nenhuma carga analítica, migration
persistente ou ativação de agente. Não é conector aprovado nem implementação do
protocolo de completude.

## Evidência e limites

`tests/integration/linxbig_cursor_test.go` usa o driver MySQL já existente e duas
conexões reais, com interleaving determinístico de leitor e writer sintético.
Não há mocks, sleeps para ordenar mutações ou exigência de concorrência aleatória.
As expectativas são conjuntos literais conhecidos, não o mesmo cálculo do cursor.

- Empates de DATETIME atravessam páginas sem perda no conjunto estático. A primeira
  página não usa cursor artificial: IDszero/negativos e estado cancelado aparecem.
  Filial sintética externa não entra na janela da filial escolhida.
- READ COMMITTED entre páginas pode perder item movido para antes do cursor,
  repetir item movido para depois dele ou devolver item que já foi removido.
- Uma mutação atômica move um item não lido para trás, remove um já lido e insere
  outro à frente. Antes, depois e enumeração têm a **mesma contagem**, mas os itens
  entregues nunca coexistiram em um único estado confirmado. EOF+COUNT não é
  certificado de snapshot/completude. Os checks anteriores em cópia estática não
  são invalidados: apenas não provam comportamento sob mutação.
- Uma única transação READ ONLY/REPEATABLE READ mantém o conjunto inicial nos
  cenários de mudança de data, remoção e inserção. Ela enxerga o passado coerente,
  **não necessariamente o estado atual** ao terminar. Encerrar essa transação e
  abrir outra com o cursor antigo perde a visão anterior e pode perder itens.
- Alterar uma flag de item antigo sem movimento/vínculo novo não produz sinal na
  janela quente. Lookup reverso de cancelamento ajuda quando há referência nova,
  não substitui reconciliação de mutações sem esse sinal.
- Janela vazia é compatível tanto com mudança de data quanto com remoção física.
  A identidade por PK permanece quando só muda a data; o destino precisará
  considerar data antiga e nova. Isso não implementa autorização de tombstone.
- A referência reversa alcança um original antigo. Uma relação de outra filial é
  preservada como não resolvida, sem buscar/expor estado da outra loja ou declarar
  completude. O ensaio não prova políticas de tenant/admissão/histórico do servidor.
- O engine rejeita DML em transação READ ONLY (erro1792). **Não é teste de role
  somente leitura**: o writer e a inicialização são deliberadamente privilegiados
  dentro desta fixture volátil.

A primeira hipótese READ COMMITTED falhou no teste que exigia visão estável; o
log vermelho foi preservado privadamente. O mesmo cenário passou usando uma única
transação REPEATABLE READ. Isso é resultado experimental, não uma correção já
aplicada ao agente ou decisão de manter transação longa na instalação real.

## Homologação real privada separada dos testes sintéticos

Um operador privado posterior ensaiou um dia civil nas três lojas da origem
restaurada, sem mutações/restart/carga. Conferiu sessão/engine/planos, obteve MDL
na primeira página, verificou catálogo e manteve todas as páginas/referências em
uma transação READ ONLY/REPEATABLE READ por loja. Valores nomeados/anuláveis do
driver passaram pelo soldmap e pelo Summarize reais; contagens/cupons/valores
exatos bateram com SQL independente na mesma visão. Todos os estados brutos do
recorte, inclusive os não homologados, foram conservados privadamente antes do
mapeamento; erro não vira sucesso parcial/geração selada. Só metadata/declaração e
[SQL candidato versionado](../../connectors/linxbig/sold-subset/v1/README.md) são
públicos, nunca registros/gabaritos financeiros.

Esse ensaio em cópia restaurada NÃO injeta escrita no ERP original e não substitui
a prova sintética de concorrência. Não homologa MVCC/undo sob escrita real,
transações/janelas longas, leitor com grants mínimos, retomada de snapshot,
tombstones/completude ou capacidade de produção. Contagem/digest/EOF continuam
sem autoridade de substituição. Evidência/medições e estado de acesso são runtime
privado, não disponibilidade permanente presumida pelo documento.

## Sondagem operacional privada de janelas — não é extração integral

Um ensaio posterior mediu nove combinações: três lojas × janelas civis de1/7/30
dias, somente na cópia restaurada autorizada. Cada combinação teve uma transação
READ ONLY/REPEATABLE READ própria, contexto15s/statement20s e rollback confirmado.
Depois do gate vivo original, foram conferidos sessão, engine, catálogo do perfil
selecionado/PK e índice composto filial/data; catálogo foi rechecado com MDL da
primeira leitura de dados mantido. Nenhuma role/grant/credencial foi criada/trocada.

O plano de cada consulta de dados foi inspecionado antes de executá-la, exigindo
o índice esperado/acesso por faixa, sem filesort/temporary. Houve contagem e
extremos temporais da janela, mais até200chaves em cada ponta, em ordens opostas.
Presença, filial, identidade inteira assinada, ordem estrita e limites civis/UTC
foram conferidos; dados foram conservados somente no namespace privado do ensaio.
Amostras podem se sobrepor: sua soma NÃO é a contagem da janela. Sem registros,
contagens comerciais ou hashes privados neste documento/fixtures/CI.

Os planos e tempos observados passaram nesse escopo, mas **não houve paginação
integral de7/30dias, mapeamento/reconciliação financeira desses períodos, ensaio
de cache frio, escrita concorrente ou medição de retenção de undo**. LIMIT200
limita resultado, não linhas examinadas; estimativa do plano não é teto rígido
de trabalho. Tempo de uma consulta/tx curta não estima duração da coleta integral
ou define orçamento MVCC. O leitor continuou sendo a conta privilegiada original,
com sessão/tx somente leitura, não prova de grants mínimos. Isso NÃO aprova
reader de produção, protocolo de retomada, zero de vendas, carga histórica,
completude ou deleção por ausência. Falha interrompe sem retry/reparo automático.

## Requisitos que continuam abertos

O futuro desenho precisa decidir, medir e homologar:

1. Identidade/escopo da geração de leitura e vínculo de suas páginas, fim explícito,
   contagem/digest, falhas, limites e estado incompleto. EOF/HTTP200 isolados não
   autorizam a substituição de uma janela analítica.
2. Coerência da visão na origem, custo de retenção MVCC/undo e tempo máximo de
   transação na instalação. O teste não mede carga, bloqueios ou capacidade reais.
3. Retomada após perda de processo/conexão: cursor persistido não restaura snapshot
   MariaDB. Não combinar páginas de visões diferentes como geração completa.
4. Ordenação de gerações e lotes atrasados, reprocessamento e atualização atômica
   no destino. Serializar apenas por chegada não prova ordem da observação ERP.
5. Correções de chaves antigas, mudanças de data e remoções físicas; invalidação
   das datas/grãos antigos e novos; escopo de loja/tenant e limites comerciais.
6. Substituição/tombstone só depois de geração autoritativa completa validada,
   nunca sobre página, chunk ou silêncio. Falha não vira vazio conhecido.

A [proposta de gerações](read-generations.md)/ADR0036 agora separa inspeção de
descritores de autorização de aplicação. Só a função pura de inspeção foi
implementada; durabilidade, ordenação, snapshot e aplicação continuam pendentes.
Nada disso foi adicionado ao anúncio v1/API, registry, spool ou worker. Não escolher
CDC, transação longa ou deleção por ausência como implementados por estes testes.
O horário civil de `movment.data_hora` já foi confirmado como local da loja; os
ensaios preservam strings DATETIME e não testam/parserizam fuso ou DST.

## Fixture e reprodução explícita

Arquivos públicos: `tests/integration/linxbig_cursor_test.go` e
`tests/integration/linxbig-cursor.sh`. A fixture recusa argumentos, UID, filesystem,
rede ou markers incompatíveis; exige datadir tmpfs **vazio**, rootfs read-only,
capabilities zeradas e no-new-privileges. Banco/socket/marker são fixos e exclusivos
para teste; não há DSN/host/porta/credencial configurável. Os testes são opt-in e
não rodam em `go test` comum ou nos outros suites de integração.

A imagem10.4.34 é usada somente para reproduzir o engine da origem, não como
recomendação de versão de produção. Deve já estar presente localmente; não há pull
automático. Não usa Compose, portas ou volumes persistentes. Só dois binds
read-only: binário sintético e harness. Dados ficam em tmpfs, destruídos com o
container. A falta de limite de swap no kernel observado foi avisada pelo Docker;
limite de memória configurado não é prova de ausência de swap/garantia de capacidade.

No Bash, a partir da raiz; no Windows, usar Go local e `MSYS_NO_PATHCONV=1`:

```sh
mkdir -p .tools
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 GOTOOLCHAIN=local GOPROXY=off \
  go test -p 1 -tags=integration -c -o .tools/linxbig-cursor.test ./tests/integration
root=$(pwd -W 2>/dev/null || pwd -P)
MSYS_NO_PATHCONV=1 docker run --rm --pull=never --network none --read-only \
  --cap-drop ALL --security-opt no-new-privileges --user 999:999 \
  --memory=512m --cpus=1 --pids-limit=128 \
  --env CRMF_LINX_CURSOR_TEST_COUNT=20 \
  --tmpfs /tmp:rw,nosuid,nodev,noexec,size=32m,mode=1777 \
  --tmpfs /var/lib/mysql:rw,nosuid,nodev,noexec,size=192m,uid=999,gid=999,mode=0700 \
  --tmpfs /run/mysqld:rw,nosuid,nodev,noexec,size=4m,uid=999,gid=999,mode=0700 \
  --mount "type=bind,source=$root/.tools/linxbig-cursor.test,target=/suite,readonly" \
  --mount "type=bind,source=$root/tests/integration/linxbig-cursor.sh,target=/harness,readonly" \
  --entrypoint /bin/bash \
  mariadb@sha256:22edfe1c78349f8cae88bbb5c2873b7e6c515be767c91c691308ce57445806f3 \
  /harness /suite
```

O grant bypass é **só desta fixture socket-only/sem rede**, nunca da origem ou do
perfil publicado. Não há credenciais reais, PII ou registros restaurados. Startup
é observado com limite; cada teste tem contexto e o binário timeout de2min. Cleanup
sinaliza somente seu próprio mysqld descartável e limita a espera; falha mantém
exit não zero e imprime log sintético limitado. Preservar logs vermelhos/timeout,
não tratá-los como sucesso nem executar este harness na origem.

A suite Python contém rejeição de invocações inválidas antes de inicializar banco;
esses checks não substituem a execução real em container ou certificação de segurança.
