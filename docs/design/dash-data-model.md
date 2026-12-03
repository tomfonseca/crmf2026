# Dash — matriz de telas e modelo lógico v1

Plano: [duas fases](../implementation/pilot-two-phases.md), ADR0020.
Escopo inicial executável: **Meu desempenho e Minhas metas**, os dois HTMLs
presentes nas referências autorizadas. Os componentes demo examinados na etapa 1
mantêm constantes, nomes, datas e cálculos sintéticos que não são contrato de
negócio. O [workspace real](../implementation/dash-web.md) é separado e usa o
[backend pessoal](../implementation/dash-read-api.md).

## 1. Referências examinadas

- HTML de Meu desempenho e HTML de Minhas metas, mantidos fora do Git.
- Especificação de layout Dash: regras transversais e catálogo de 15 telas.
- `PerformancePage.tsx`, `GoalsPage.tsx` e `demo/data.ts` existentes.
- Spec de implementação, controle/identidade, tenancy e investigação ERP privada.

Não copiar nomes/valores/exemplos das referências para cadastros ou testes reais.
Os demais HTMLs `Dash-*.html` não foram encontrados nas referências extraídas;
o catálogo abaixo não equivale a validação visual dessas telas.

## 2. Tela/bloco → dados mínimos

| Tela/bloco | Dados persistidos necessários | Derivado na API |
| --- | --- | --- |
| Casca e Minhas lojas | `core.stores`, identidade e grants existentes | lojas autorizadas; nenhum catálogo fixo no browser |
| Meu desempenho — cartões | venda diária por loja e vendedor; cobertura; vínculo ERP do grant | líquido, cupons, ticket, unidades/cupom, participação |
| Meu desempenho — leitura/prioridades | metas do vendedor por ciclo e grupo + realizado diário | falta, projeção e necessidade/dia somente com ciclo/regra válidos |
| Meu desempenho — ano | agregado diário vendedor e loja | meses do ano; acumulado; média e melhor mês só entre meses com cobertura |
| Meu desempenho — Eu × loja | totais da loja/vendedor; base homologada de comparação | comparação sem revelar colegas; não presumir denominador da média |
| Minhas metas — filtros/plano/resumo | ciclo com início/fim, meta total, realizado diário e cobertura | dias corridos/restantes, atingimento, falta, projeção |
| Minhas metas — ritmo | mesmo ciclo e meta, com regra de calendário homologada | realizado × esperado; indisponível sem regra válida |
| Minhas metas — distribuição/tabela | realizado diário vendedor/grupo; cadastro do grupo; metas específicas | participação, projeção, status, ordenação e paginação |
| Minhas metas — CSV | mesmo conjunto autorizado e filtrado da tabela | todas as linhas filtradas, não só a página visível |
| Visão geral/Hoje | agregado loja/dia; futuramente loja/hora; cobertura e heartbeat | comparação, última venda/envio e frescor reais |
| Mix/Produtos/detalhe | produto/grupo; futuramente agregado produto/dia e dimensões de mix | participação, ABC, busca, série e preços médios |
| Lojas/Vendedores | agregados loja/vendedor + metas aplicáveis | ranking/posição e comparativos autorizados |
| Metas das lojas | meta por loja/mês, revisão e autoria | projeção linear conforme referência, conflito sem sobrescrita silenciosa |
| Usuários/convite/assinatura/suspensão | controle e identidade existentes | projeção autorizada, não tabelas analíticas duplicadas |
| Versões móveis/temas | mesmos dados das telas correspondentes | apresentação; não novos schemas |

## 3. Reaproveitar, não duplicar

`core.tenants`, `core.stores` (inclusive timezone), planos/assinaturas e módulos,
`auth.users`, grants, sessões e passkeys continuam no controle/identidade. Não
criar outro cadastro de rede/usuário no analítico. UUID de loja é o vínculo lógico
entre bases; não existe FK entre bancos distintos. O backend valida a loja pela
sessão/credencial antes de escolher pool e consultar/gravar dados.

Cada rede mantém schema e role próprios. Vendedor é identificado por
**(loja, código ERP)**; produto/grupo por loja e chave de origem até homologar
identidade compartilhada. Não unificar vendedores ou produtos por nome.

## 4. Modelo físico inicial por schema de rede

| Tabela | Grão/chave lógica | Campos principais |
| --- | --- | --- |
| `dim_product_group` | loja + chave de grupo da origem | nome opcional, grupo pai opcional |
| `dim_product` | loja + chave de produto da origem | chave técnica, descrição/EAN opcionais, grupo, fabricante/genérico opcionais |
| `dim_seller` | loja + código de vendedor | nome e atividade opcionais; ausência não vira pessoa fictícia |
| `fact_sale_item` | loja + chave estável de item da origem | cupom canônico, produto, vendedor opcional, data comercial/instante, quantidade, bruto/desconto/líquido/custo, estado, lote |
| `store_day_coverage` | loja + data comercial | janela recebida, parcial/completa, linhas, lote e instante processado |
| `store_dataset_status` | loja + dataset | recepção/processamento, validação e motivo conhecido |
| `agg_store_day` | loja + data comercial | valores, unidades, cupons e estado do custo |
| `agg_store_seller_day` | loja + data + vendedor opcional | mesmos valores; vendedor nulo permite linha não identificada, nunca vínculo inventado |
| `agg_store_seller_group_day` | loja + data + vendedor/grupo opcionais | líquido, unidades e custo; não guardar cupons somáveis entre grupos |
| `store_targets` | loja + mês | valor positivo, revisão, autoria e instante |
| `seller_targets` | loja + vendedor + início/fim do ciclo | meta total e estado de validação; sem rateio implícito |
| `seller_group_targets` | loja + vendedor + grupo + início/fim | meta específica e estado de validação; não somar metas sobrepostas |

Recepção/fatos e metas ERP não são alimentados na Fase 1; as tabelas preparam o
contrato da Fase 2. Consultas das telas usam agregados, não o fato bruto.
Agregado horário/produto/mix e estoque não entram nesta primeira migração das
duas telas; adicionar quando o recorte dessas telas for executado.

### Tipos e invariantes

- Valores e quantidades: decimal `numeric(14,4)` finito, sem ponto flutuante.
  API deverá transportar decimais sem perda; unidades monetárias não são os
  centavos sintéticos de `demo/data.ts` por convenção implícita.
- Custo desconhecido: NULL com estado explícito, nunca zero. Só custo completo
  e homologado pode produzir CMV/margem; soma parcial não vira total.
- Permitir vendas legítimas de valor negativo; não introduzir filtro `valor > 0`.
- Chave do item/cupom é opaca e definida pelo mapeador na Fase 2. Não afirmar
  correspondência ERP a uma coluna nova sem validar a origem.
- Sem particionamento obrigatório no piloto: PK estável do item independe da
  data comercial, permitindo corrigir sua data sem duplicar. Reavaliar por carga.
- Nenhum registro, média, meta, usuário ou loja é criado como seed analítico.
- Migração nova, sem alterar a baseline já aplicada. O provisioner existente
  publica a versão atual após migrar/testar a conexão; não forjar readiness.

## 5. Ausência, cobertura e comparação

- Sem registros de cobertura/dataset: `not_received`, não `offline` nem zero.
- Janela parcial: valores recebidos podem ser exibidos como parciais, com limite
  temporal explícito. Erro de consulta retorna erro, nunca `[]` como sucesso.
- Zero só é conhecido com cobertura correspondente comprovada. Ticket/unidades
  por cupom sem cupons são indisponíveis, não divisão por zero.
- `data_as_of` vem do processamento, não do horário da requisição.
- Cupons da loja são distintos na loja; não somar cupons entre vendedores/grupos.
  O mesmo cupom pode conter itens de mais de um vendedor/grupo.
- Sem população/calendário/base comparável homologados, média Eu × loja, ritmo,
  projeção ou variação ficam indisponíveis com motivo. Não usar o número atual
  de vendedores ativos como denominador histórico sem definição.
- Meta por vendedor/grupo do ERP continua sem regra homologada de vigência e
  sobreposição. Armazenar ciclos explícitos não autoriza importar/atribuir metas.
- Metas totais não são soma automática das metas por grupo; grupos pai/filho
  podem se sobrepor. Não ratear meta por intervalo arbitrário de busca.
- CMV/fidelidade não validados não ganham tabelas/valores fictícios para preencher
  cartões. Fidelidade permanece indisponível; não coletar dados do cliente final.
- Datas são interpretadas pelo fuso da loja, não pelo relógio fictício da demo.

## 6. Contrato de leitura a implementar no item 3

- Meu desempenho: resumo, série anual e comparação com loja no escopo da sessão.
- Minhas metas: ciclo e estado da meta, realizado por grupo, cobertura e paginação.
- Contexto comum: lojas permitidas, vínculo vendedor/loja, período efetivo,
  limite histórico aplicado e atualização por loja.
- Sem parâmetro de vendedor arbitrário nas rotas pessoais. Sem vínculo ERP,
  responder indisponibilidade de vínculo, nunca escolher vendedor de exemplo.
- Ausência de dados de negócio pode ser resposta válida tipada; falha de storage,
  autenticação ou permissão não é ausência. Não inventar HTTP 200/202 para falha.
- Login/cookies e autorização existentes são reaproveitados; módulos de conta
  e cadastro continuam separados do analítico.

## 7. Limites deste estudo

O modelo das duas telas foi materializado em `migrations/tenant/00002_dash_read_model.sql`
e validado em schemas/roles locais descartáveis; as extensões das demais telas
continuam inventário, não implementação. Ele não aprova fórmulas pendentes,
não lê MariaDB em campo, não demonstra API/Dash conectado nem publicação VPS.
A migração não é aplicada automaticamente aos tenants persistentes neste incremento.
