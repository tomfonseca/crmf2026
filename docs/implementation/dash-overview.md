# Dash — Visão geral, primeira entrega

## Escopo implementado

- Rota `/visao-geral`; página inicial de administradores de rede e gerentes.
  Colaboradores mantêm sua página de desempenho e não consultam a Visão geral.
- Filtros de mês/ano e loja, compartilháveis em `?month=AAAA-MM&stores=<uuid>`;
  histórico do navegador e limpeza dos filtros. A API também aceita múltiplas
  lojas em uma lista separada por vírgulas.
- Venda líquida, cupons, ticket médio e itens por cupom, calculados dos agregados
  existentes. Nenhuma nova extração ERP, migração ou alteração de plano.
- Série diária com mês anterior elegível, tabela alternativa de valores exatos,
  melhor dia completo e média dos dias completos com valores em todas as lojas.
- Resumo de lojas ordenado por venda recebida, localidade cadastral quando
  disponível, cobertura do período e estado de sincronização.
- Margem, CMV, categorias e recomendações explicitamente indisponíveis. Não há
  dados de demonstração, custos presumidos, categorias inferidas ou recomendações
  geradas a partir de limiares não homologados.

## API e autorização

`GET /v1/dash/overview?from=AAAA-MM-DD&to=AAAA-MM-DD&stores=<uuid,uuid>`

- Datas obrigatórias, válidas e dentro do mesmo mês; até 100 lojas ativas.
  Sem `stores`, seleciona todas as lojas elegíveis do usuário.
- Sessão tenant via cookie, módulo `core`; não exige nem ativa `realtime`.
- Administrador: lojas ativas autorizadas da rede. Gerente: somente lojas com
  grant de **gerente**. Um grant adicional de colaborador em outra loja não
  concede acesso agregado a essa loja. Colaborador: 403; loja fora do escopo: 404.
- Filtros desconhecidos, repetidos, UUIDs não canônicos, lojas duplicadas,
  conteúdo no GET e credenciais bearer são rejeitados.
- `Cache-Control: no-store`, cancelamento/timeout no cliente e validação de
  formato e grants da resposta. Falhas não viram sucesso vazio. Valores
  financeiros antigos são ocultados durante atualização ou erro; 401 encerra
  a apresentação autenticada. Sem persistência de vendas no navegador.

## Semântica de dados

A leitura financeira ocorre em uma única transação tenant `READ ONLY`,
`REPEATABLE READ`, reutilizando `agg_store_day` e `store_day_coverage`.
Cada loja é limitada pelo seu dia local e pela janela histórica contratada.
A série conserva os dias solicitados; datas fora da janela, futuras ou sem
valores ficam nulas, nunca zero artificial. Zeros existentes são preservados.

Valores monetários, contagens e razões trafegam como strings decimais.
Ticket e itens/cupom são razões de somas, não médias de médias.
Totais com lacunas são apresentados como parciais, com a quantidade de lojas
que possuem valores. Cobertura de extração e existência de valores são
informações diferentes: cobertura completa sem agregado não inventa venda zero.

Comparativos são conservadores: exigem cobertura completa nos períodos atual
**e** anterior, valores e a mesma quantidade de dias elegíveis por loja. A rede
só recebe comparação se todas as lojas selecionadas forem elegíveis. O mês
anterior usa os mesmos números de dia, nunca o mês anterior inteiro contra um
mês parcial. Dia inexistente no mês anterior não tem comparação. Denominador
zero não produz percentual. Os mesmos cuidados valem para cada ponto diário.

Melhor dia e média usam somente dias completos **com valores em todas as lojas**;
a interface informa esse denominador. Não são apresentados como estimativa do
mês inteiro nem incluem buracos como dias de venda zero.

`data_through` é a menor das últimas referências de processamento por loja
com valores exibidos. Não é watermark ERP, heartbeat nem prova de cobertura.
A sincronização tem leitura operacional separada do snapshot financeiro e usa
as mesmas evidências e prioridades de `StoreCatalog`/`SyncState` do QG. O Dash
recebe somente o estado das lojas elegíveis, não dispositivos, erros internos,
manifestos ou lojas fora do escopo. A contagem “em dia” não afirma cobertura
financeira completa. Sem dispositivo não significa loja offline.

## Limitações e validação

Esta entrega implementa o caminho de dados existentes. Não comprova quais dias
do ERP do piloto foram efetivamente carregados: esse diagnóstico operacional
continua dependendo de inspeção local autorizada. Não instala agente, ativa
plano nem modifica coleta. Publicação é uma etapa operacional separada, pelo
fluxo de PR, CI completo e deploy automático da VPS.

Testes incluem: precisão decimal, zero versus ausência, buracos atuais e
anteriores, comparação da rede, grants mistos gerente/colaborador, isolamento
entre redes, sincronização tenant, filtros HTTP estritos, cookies e no-store,
falha de atualização, rotas/voltar, responsividade e temas.

Validação frontend obrigatória: executar sequencialmente os cinco comandos de
[desenvolvimento local](../runbooks/local-development.md#frontend-validation-qg-and-dash),
incluindo a suíte Chromium completa. Fixtures são exclusivamente sintéticas e
os testes de integração usam o PostgreSQL local da aplicação, não o ERP.

Resultado local desta entrega:

- Lint, typecheck e build aprovados.
- 326 testes frontend em 48 arquivos aprovados.
- Suíte Chromium completa: 94 testes aprovados; capturas em 1440/390/320 px,
  nos temas claro e escuro, sem rolagem horizontal da página.
- `go test ./...`: 1.559 testes aprovados em 61 pacotes.
- Integração de provisionamento/isolamento (incluindo Visão geral): cinco casos
  aprovados; teste HTTPS específico da Visão geral também aprovado.
- Publicação solicitada separadamente pelo operador, via PR/CI; a conclusão
  depende dos checks remotos e da confirmação de readiness/HTTPS da release.
