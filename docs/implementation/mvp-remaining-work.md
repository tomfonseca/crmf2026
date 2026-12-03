# CRMF — Plano de ação do protótipo funcional

## Objetivo

Fazer funcionar este caminho, de ponta a ponta:

**Base local → conector → central → PostgreSQL → Dash e QG.**

O trabalho desta etapa se limita às quatro tarefas abaixo, usando os mapas e os componentes que já temos. Não é necessário encerrar o backlog anterior para entregar este protótipo.

## 1. Conectar à base local e coletar os dados

- [x] Fazer o conector acessar a base local.
- [x] Executar as consultas e coletar os dados usando os mapas existentes.

**Executada no recorte confirmado:** coleta real pelo código nativo do conector e lote local conferido pelo agente. O mesmo lote já foi entregue e processado na central, sem reextração.

**O que será feito:** ligar a leitura da base local ao conector e obter os registros que já sabemos mapear. Não abrir uma nova investigação nem ampliar o mapeamento nesta etapa.

**Etapa pronta quando:** uma execução do conector consegue ler os dados reais da base local, conforme os mapas que já temos.

## 2. Enviar os dados para a central identificando a loja

- [x] Incluir a identificação da loja nos dados enviados.
- [x] Entregar a coleta do conector para a central, em execução assistida.

**Executada de forma assistida:** envio pelo SSH original, com vínculo da loja conferido na central e recibo/hash do arquivo. Não foi ativado nem demonstrado o POST/PUT HTTPS do agente.

**O que será feito:** aproveitar a coleta da etapa 1 e entregá-la à central, de forma que a central saiba a qual loja os registros pertencem.

**Etapa pronta quando:** os dados coletados chegam à central com a identificação correta da loja.

**Isso encerra a etapa do conector neste protótipo.**

## 3. Processar na central e gravar no PostgreSQL

- [x] Fazer a central receber e processar os dados coletados.
- [x] Aplicar os mapas existentes e gravar o resultado no PostgreSQL, associado à loja correspondente.

**Executada com dados reais:** o arquivo recebido foi processado na VPS e os itens/agregados foram conferidos por consulta SQL. Registros fora do recorte vendido continuam preservados; dados desconhecidos não foram preenchidos.

**O que será feito:** conectar o recebimento dos dados ao processamento e à gravação nas tabelas que serão consultadas pelas telas. Reutilizar o modelo e os componentes disponíveis, sem inventar informações que os mapas não fornecem.

**Etapa pronta quando:** os dados enviados pelo conector estão processados e podem ser consultados no PostgreSQL da central, na loja correta.

## 4. Exibir os dados nas telas do Dash e do QG

- [x] Ligar as consultas aos dados gravados no PostgreSQL.
- [ ] Conferir a exibição nas telas existentes do Dash e do QG, na sessão autenticada original.

**Corrigida e publicada:** removido o quadro adicional rejeitado pelo usuário. O lote alimenta os cards e o gráfico existentes do Dash em visão de loja, com mês inicial da coleta e filtros de período; no QG, aparece na tabela existente de lotes. Líquido, cupons e ticket usam a mesma mecânica dos indicadores. Participação pessoal, CMV e metas não são inventados. Testes de cálculo, filtros e navegador desktop/mobile passaram; falta a confirmação visual da correção.

**O que será feito:** conectar o resultado da etapa 3 às telas, usando o que já existe de interface e API e fazendo apenas as adaptações necessárias para mostrar os dados recebidos.

**Etapa pronta quando:** é possível executar o conector e ver, no Dash e no QG, os dados reais que ele enviou e a central processou.

## Ordem de execução

**1. Coletar → 2. Enviar com a loja → conector encerrado → 3. Processar e gravar → 4. Exibir no Dash e no QG.**

## Critério de conclusão do protótipo

Uma execução real demonstra o caminho completo: os dados saem da base local, chegam à central identificando a loja, são processados e gravados no PostgreSQL e aparecem no Dash e no QG.

## Limite desta etapa

Não abrir frentes de segurança, performance, instalador, serviços Windows, updater/OTA, assinatura, monitoramento, backup, cobrança ou homologação prolongada como requisitos deste protótipo.

O que já existe pode ser reutilizado; isso não é uma tarefa para remover mecanismos existentes.

**Qualquer recomendação, requisito ou trabalho fora das quatro tarefas precisa da aprovação prévia do usuário.**
