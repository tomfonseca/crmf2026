# Dash Hoje — consulta dos dados recebidos

`GET /v1/dash/today?store=<uuid opcional>` serve o recorte D03 da tela Hoje.
É uma consulta somente leitura ao PostgreSQL analítico do tenant, não ao ERP
MariaDB. Não instala agente, não dispara extração e não promete tempo real.
O endpoint está ligado à API quando há projeção de credenciais de leitura;
sem esse backend, retorna `503`, nunca dados de demonstração.

## Acesso e contrato

- Sessão de navegador do realm tenant e módulos `core` e `realtime` obrigatórios;
  módulo ausente retorna `403 module_not_in_plan`. Não altera o plano do piloto.
- Só consulta lojas dos grants atuais; loja fora do escopo retorna `404`.
- Aceita apenas um `store`, UUID canônico não nulo. Query desconhecida, duplicada,
  corpo, `Content-Encoding` ou credencial `Authorization` são recusados.
- `stores[]` contém o detalhe autorizado. Sem filtro, inclui `network` com soma
  das lojas; com filtro, omite `network`. `realtime` é sempre `false`.
- Valores decimais e contagens são strings; ausência é `null`, não zero.
  O contrato público é `api/app.openapi.yaml`, com clientes Go/TypeScript gerados.

## Cálculo e períodos

Cada loja usa a própria `timezone` para definir a data civil de hoje e D-7.
Uma única transação `REPEATABLE READ`, somente leitura, mantém uma fotografia
consistente das lojas consultadas.

O recorte usa apenas `fact_sale_item.status='sold'`: venda líquida é a soma de
`net_amount`, cupons são `count(distinct source_sale_key)` por loja/período e
ticket é líquido/cupons, indisponível quando o denominador não é positivo.
A última venda é o maior `sold_at` até o instante da consulta. Cancelamentos não
são subtraídos novamente do subconjunto já classificado como vendido.

O comparativo dos KPIs é D-7 até a mesma hora local, exclusivamente com
`store_day_coverage.status='complete'` e dentro do histórico permitido pelo plano.
Sem essa evidência, valores anteriores e variações são `null`. Um D-7 completo
sem vendas tem base zero comprovada; percentual sobre base não positiva é `null`.

A série horária vai de 7h a 22h, com hora corrente marcada `in_progress` e horas
futuras de hoje `null`. A linha de D-7 mostra as horas completas daquele dia,
inclusive as posteriores à hora atual, quando o dia é comparável. Cada item é
atribuído à hora do seu `sold_at`; cupons não são somados entre horas. Vendas de
hoje fora dessa faixa aparecem em `outside_window_net` para conciliação do KPI.

Uma hora passada sem itens só é zero se estiver inteiramente contida em um
intervalo explicitamente completo de `store_day_coverage` para hoje. Na ausência
dessa cobertura, permanece `null`, mesmo com processamento recente.
**`agg_store_day.data_as_of` é horário de processamento, não watermark de extração**;
ele não comprova que uma hora vazia foi lida integralmente.

A rede soma os dados disponíveis e informa `stores_total`, `stores_with_data`
e `stores_stale`. As somas podem ser parciais: não representam lojas sem dados.
KPIs anteriores, variações e série de D-7 da rede só aparecem quando todas as
lojas têm valores de hoje e comparação elegível. Não se comparam conjuntos
diferentes de lojas. Ticket da rede usa líquido total/cupons totais.

## Frescor e limites

`freshness` expõe `last_received_at`, `data_as_of`, `age_seconds` e limiar de
1.800 segundos. O estado é `no_data` sem registro de recebimento de vendas,
`ok` até 30 minutos desde o recebimento e `stale` depois disso. Esse estado mede
recebimento do dataset, não abertura da loja, completude do dia ou saúde do
agente; recebimento recente de histórico não comprova vendas de hoje.

Ainda não há, neste endpoint, heartbeat nem estados de agente sincronizando ou
offline. Fora do expediente o limiar continua valendo. `movment.data_hora` é hora
local no piloto, mas a atribuição funcional item versus fechamento do cupom
continua sem comprovação. Cancelamentos posteriores podem alterar valores antigos
após releitura; o resultado representa apenas os dados já entregues/processados.

A consulta de fatos é o recorte transitório deste endpoint para obter horas e
cupons distintos, sem criar migrações ou novo agregado horário. Não implementa o
read model horário agregado alvo da spec nem comprova sua meta de latência sob
carga. Não há ativação de plano ou homologação financeira implícitas.

## Tela no Dash

No workspace autenticado, abra **Hoje** no menu lateral ou acesse `/hoje`.
A tela consome somente este endpoint, sem consultas aos relatórios históricos.
Exibe quatro cartões, barras de hoje com linha D-7, tabela alternativa de valores
horários e resumo por loja com data/fuso, recebimento e processamento.

O filtro de loja é compartilhável por `/hoje?store=<uuid>` e respeita a navegação
voltar/avançar. A consulta se repete a cada 60 segundos enquanto a página está
ativa; sair da tela cancela a consulta. Também há atualização manual. Durante
uma consulta ou após erro, valores anteriores não continuam sendo apresentados
como atuais. Dados de negócio não são persistidos no armazenamento do navegador.

Resposta `403 module_not_in_plan` mostra o estado bloqueado, sem alterar planos
ou prometer ativação automática. No Essencial sem `realtime`, esse bloqueio é
esperado. Indisponibilidade, ausência, sessão expirada e payload incompatível
são estados distintos; nenhum usa dados de demonstração.

A apresentação segue as referências locais D03/202 e 204, com adaptação dos
textos ao contrato real: recebimento recente/atrasado não é saúde do agente nem
completude; sem heartbeat, não há status offline ou sincronizando. A data de cada
loja é fornecida pela API, não calculada pelo relógio do navegador.
