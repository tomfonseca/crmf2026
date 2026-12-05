# Protótipo — processamento dos lotes recebidos

O código de processamento foi seguido de execução real assistida: coleta,
entrega do mesmo arquivo à VPS e gravação no PostgreSQL da loja correspondente.
**A leitura e o painel da tarefa 4 foram implementados/publicados. Falta conferir
a exibição usando a sessão autenticada original do usuário.**
O envio desta execução usou o SSH original já autenticado, não a API HTTPS do
agente; não é prova de conclusão desse protocolo ou do runtime de dispositivos.

## O que está implementado

`rawreceive.ReadReceived` autentica a sessão do dispositivo e recupera a reserva
original em `raw_received`. Tenant, loja, dispositivo, lote e anúncio vêm do
registro central; não de seletores enviados nas linhas. `rawbatch.ReadVerified`
lê uma cópia dos bytes conservados e confere novamente seu recibo/hash.

`salesingest.Receiver.Process` liga essa leitura ao processador e à gravação.
O resolver fornecido pelo runtime deve conferir o vínculo exato e fornecer o
pool restrito do tenant e o `filial_id` configurado. Esse resolver não é inferido
do arquivo e ainda não está configurado no runtime publicado.

O decodificador reutiliza a projeção Parquet textual existente, agora compartilhada
em `internal/shared/rawsales`, sem mudar suas colunas, tags ou tratamento de NULL.
Confere arquivo, hash, schema, contagem, filial e dia; usa a declaração pública
já existente e `soldmap` para os cálculos confirmados, sem novos critérios ERP.

A transação de importação grava:

- referências reais de produto em `dim_product`, sem inventar descrição/grupo;
- itens vendidos em `fact_sale_item` e totais/cupons em `agg_store_day`;
- estado de processamento em `store_dataset_status`, ainda `unvalidated`;
- anúncio, linhas originais, linhas não mapeadas e relatório em
  `ingested_sales_batches`, criada pela migração tenant `00003`.

Linhas fora do predicado vendido ficam no bruto e na contagem `unmapped_rows`.
Não viram devoluções/cancelamentos presumidos, nem são descartadas silenciosamente.
Vendedor, grupo e custo continuam desconhecidos. Não são criadas metas ou
cobertura completa; o relatório declara `coverage: not_established`.

O recorte atual importa uma primeira captura por loja/dia. Uma sobreposição
é recusada sem substituir fatos, agregados ou cobertura anteriores. Consultar/
processar explicitamente o mesmo lote imutável não duplica suas vendas.
Falha na gravação desfaz fatos, dimensões, agregado e recibo conjuntamente.
Um erro incerto de commit não autoriza reenvio/reextração.

## Validação executada

- Suíte Go nativa do repositório.
- Testes de Parquet Zstandard produzido com a projeção compartilhada, valores
  exatos, NULL, dia/filial divergentes, duplicações, arquivo/schema/metadados
  inválidos e ausência de resultado parcial em erro.
- PostgreSQL descartável: gravação nas tabelas existentes, cupons distintos,
  separação por loja, mesmo lote, conflito e rollback provocado.
- Recepção autenticada descartável: reserva → upload conservado → leitura
  autenticada → processamento → consulta do agregado PostgreSQL. Tokens inválidos
  e lotes ainda não recebidos não chegam ao resolver do destino.
- Leitura do arquivo conservado: integridade, vínculo, cancelamento e cópia sem
  modificar os bytes originais.

Reprodução das suítes Linux/PostgreSQL no ambiente local de ferramentas:

```sh
bash tests/integration/sales-ingestion.sh
```

O harness usa somente fixtures sintéticas e PostgreSQL descartável sem rede.
Tanto esse script quanto `tests/integration/agent-portable.sh` fixam a referência
recuperável `postgres@sha256:cd0e9518bda5f2ea667ff84d22795d089720c883f288e215d97ce57437e8ef37`
(postgres:16-bookworm, PostgreSQL 16.16), não um ID de imagem local. O Docker
pode baixar esse manifesto se não estiver em cache; depois o contêiner executa
com rede desativada. É necessário um daemon Docker disponível.
Esses testes **não** são demonstração com dados reais nem aceite financeiro.

## Execução real assistida na central

Depois do desbloqueio humano da chave SSH original, o lote local foi lido por
`spool.ReadReady`, sem acesso ao ERP ou reextração. O envio conservou os mesmos
bytes Parquet/Zstandard. Um anúncio JSON e o arquivo binário passaram pelo
canal SSH com host pinado, sem Base64, serviço novo ou endpoint público novo.
A identidade tenant/loja foi conferida no cadastro central antes da recepção;
o recibo imutável conserva UUIDs, hash, tamanho e vínculo. O bruto fica privado.

Esse caminho assistido **não** usou `transfer.Prepare/Send`, pareamento ou
`POST /v1/batches`/`PUT .../content`. O spool original continua preservado;
o diário assistido fica separado. Não criar uma transferência HTTP nova para
o mesmo lote nem reextrair para simular continuidade: já há recibo e carga.

Na VPS, um processo operador temporário executou o mesmo `salesingest.Decode`
e `salesingest.Import` testados anteriormente. A migração tenant 00003 foi
aplicada com o migrador existente, sob lock do Goose. A carga usou a projeção
de credencial original e a role restrita do tenant, não o superusuário.
Uma consulta SQL separada confirmou fatos, agregado, vínculo do lote e bruto
preservado; outras lojas ficaram sem fatos dessa execução. Os arquivos de
credenciais montados permaneceram com os mesmos hashes. API/edge/PG continuaram
saudáveis, sem substituição de imagens, chaves ou identidades.

Nenhuma migração control foi aplicada. A versão tenant desse destino passou
a 3. O recibo bruto não é reescrito como processado: o resultado fica separado
no ledger analítico e nos registros privados da operação. Não é homologação
financeira completa; CMV/vendedor/grupo/metas permanecem desconhecidos e não
foi criada cobertura completa.

Contagens, valores reais, hashes completos e detalhes do destino permanecem
nos artefatos privados apontados por `.tools/prototype-source-current.txt` e
`.tools/prototype-pipeline-checkpoint.json`, não no repositório público.

## Leitura e apresentação publicadas

> Registro histórico. Os seletores de lote foram removidos na R1:
> consulte a [leitura atual por período](../data/linxbig-vendas-dash.md).

O operador pode definir `CRMF_PROTOTYPE_BATCH_ID` com o UUID canônico do lote
autorizado. Por padrão fica vazio/desativado. Exige a projeção restrita já
existente; não aceita tenant/schema selecionado pelo cliente e não consulta
outros lotes ou histórico arbitrário. O UUID real fica só na configuração
privada da execução, não em fixtures ou binários.

`tenancy.Manager.ReadStore` resolve o tenant pelo cadastro da loja e confere
o principal autenticado: loja permitida no realm tenant ou papel de leitura
platform admin/support no QG. Abre a conexão existente da role daquele tenant
e entrega somente uma transação repeatable-read/read-only ao leitor.

`app.ReceivedSalesReader` consulta o agregado do dia vinculado ao recibo
analítico do lote configurado. Campo opcional `received_sales` nos contratos
existentes de relatório Dash e detalhe de loja QG; nenhum endpoint novo.
Ausência do lote não vira zero, e falha de leitura é exibida como indisponível.

A primeira publicação exibiu um quadro adicional. O usuário confirmou os
dados, mas rejeitou essa apresentação: a tarefa exige alimentar os indicadores
existentes. O quadro e o componente adicional foram removidos.

Com o lote do protótipo selecionado, o relatório declara `metric_basis: store`.
O agregado recebido entra nos dias da mesma mecânica `populateDashReport` /
`dashMetrics`: venda líquida, cupons, quantidade, ticket e série mensal. A tela
reutiliza os cards e gráfico existentes, identifica “Desempenho da loja” e
mantém a condição parcial/não homologada. Não atribui o total a um vendedor,
não calcula participação pessoal como loja/loja e não inventa CMV ou metas.

Os valores entram apenas quando a data do lote está no intervalo consultado.
O mês inicial usa a data disponível do lote autorizado, sem alterar o relógio
`today`; filtros posteriores são respeitados e não mantêm valores antigos.
Esse modo está limitado ao lote autorizado pelo operador, inclusive quando
histórico; não libera consulta genérica fora do histórico contratado. Sem o
seletor do protótipo, o comportamento pessoal anterior permanece inalterado.
No QG, o lote aparece na tabela existente “Últimos lotes”, sem quadro novo.

Validação adicional executada:

- testes Go completos; lint dos módulos envolvidos;
- PostgreSQL sintético: recibo/agregado → leitor → relatório Dash/detalhe QG;
- tenant e suporte platform com leitura read-only, escrita recusada, outra
  loja/tenant/lote sem acesso aos valores;
- testes dos cards nativos, cálculos decimais exatos, ausência/indisponibilidade,
  mês inicial e isolamento; suíte web completa, typecheck, lint e builds;
- navegador controlado desktop/mobile: valores nos cards existentes, gráfico
  anual, período sem dados e ausência do quadro adicional;
- publicação de API e assets Dash/QG, preservando mounts/custódia/configurações
  originais e o processo PostgreSQL, sem nova coleta, carga ou migração;
- consulta real com a role do tenant em transação read-only;
- HTTPS real em desktop/mobile: assets novos, sem erros de console, login
  exigido e respostas 401 sem dados para consultas anônimas.

Registros privados da publicação e verificações ficam em
`.tools/prototype-ui-release/` e no checkpoint do pipeline. Uma falha inicial
de compatibilidade Python ocorreu antes de qualquer ativação; foi preservada
e conferida a ausência de efeitos antes da correção e ativação única.

## O que falta no caminho solicitado

Conferir a correção dos indicadores existentes com o login original no Dash
e a tabela de lotes no QG. O usuário já confirmou a exibição anterior, mas não
aceitou o quadro separado; isso não foi tratado como aceite dos indicadores. O assistente não possui
a sessão/passkey do usuário; os testes públicos não são apresentados como
aceite visual autenticado. Não foram criadas sessões ou credenciais artificiais
na central para simular esse aceite. O protótipo não é declarado aceito antes
dessa conferência. O runtime HTTPS/dispositivos não foi ativado pelo envio SSH.

A cópia restaurada estava parada na inspeção inicial. Com autorização posterior
do usuário, foi iniciada uma vez e ficou pronta após a recuperação normal do
MariaDB, sem reinício adicional ou reparo. O acesso local foi verificado pelo
código nativo do conector no Windows, seguido de coleta real e inspeção positiva
do lote. Os registros e dados reais permanecem privados, fora dos builds/Git;
o ponteiro operacional é `.tools/prototype-source-current.txt`.

Foi preservado `network=none`/`skip_networking`, sem porta Docker publicada.
Uma ponte temporária de processo local aceita somente loopback e usa o socket
existente com usuário Unix não administrativo. O leitor temporário antigo
continua bloqueado; foi criado um leitor próprio para esta execução, somente
com SELECT na tabela mapeada. Credencial apenas no tmpfs privado do contêiner,
sem senha em argumentos, ambiente, logs ou arquivo plaintext no Windows.
Nenhuma identidade existente foi substituída e nenhum serviço foi instalado.
Disponibilidade do processo/credencial é estado de execução, não garantia de
continuidade após reiniciar Windows ou contêiner.
