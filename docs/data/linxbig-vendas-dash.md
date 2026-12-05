# Vendas da loja no Dash — Linx Big

## Fórmula `linxbig-sold-map-v1`

A unidade de origem é a linha de `movment`, identificada por `(filial_id,
movment_id)`. O conector admite a filial configurada da loja e agrupa pelo dia
civil de `data_hora` (DATETIME local, `America/Sao_Paulo` no conector atual).
Selecione `oper IN (2,3)`, `E_S = 'S'`, `apagado = 'N'`, `cancelado = 'N'`,
com comparação exata das flags. Outros estados não viram vendas; um item
vendido com campos obrigatórios inválidos não vira zero: o lote falha na
validação. Não filtre por sinal nem subtraia estornos/devoluções novamente.

- **Líquido:** `SUM(valor_tot)`. A origem já informa o líquido do item.
- **Quantidade:** `SUM(quanti_uni)`, não a contagem de linhas; preserve o sinal.
- **Cupons:** número de chaves distintas `(filial_id, numlanc)` **por dia**.
  Com uma filial e um dia fixos, `COUNT(DISTINCT numlanc)`. Some os totais
  diários para obter o total do período, sem deduplicar entre dias/lojas.
- **Bruto:** `SUM(preco_cad * quanti_uni)`. **Desconto:** bruto menos líquido.
  Use aritmética decimal, sem arredondar por linha nem reconstruir o líquido
  pelo preço unitário. O Dash usa strings decimais; ticket e itens por cupom
  dividem totais da mesma base apenas quando há denominador positivo.

Referências de código: [`soldcore.Project`](../../internal/linxbig/soldcore/project.go),
[`salesingest.mapRow`](../../internal/server/salesingest/row.go) e
[`reprojectDay`](../../internal/server/salesingest/apply.go). Esta regra não
homologa devoluções, CMV, vendedor nem metas pessoais.

## Cobertura e comparação

O relatório usa `agg_store_day` por loja autorizada no intervalo solicitado,
limitado pelo histórico do plano e pelo dia atual no fuso da loja. O início
do histórico (`history_from`) é o dia 1 do mês corrente menos os meses do
plano, no fuso America/Sao_Paulo. Em 05/12, por exemplo, seis meses começam
em 01/06. O mesmo limite é usado pelo agente, pelo progresso no QG e pelos
filtros do Dash. Há três estados diários: `complete` com cobertura completa em `store_day_coverage`,
`partial` com agregado mas sem cobertura completa, `none` sem agregado nem
cobertura completa. Cold pode comprovar um dia vazio sem criar agregado; a
cobertura fica `complete` e os valores continuam `null`. Sem agregado nunca
se inventa zero. Um zero que está no agregado é preservado.

KPIs e série anual somam apenas agregados disponíveis. Qualquer lacuna ou
dia parcial dentro do recorte torna a cobertura parcial. Dias fora do
recorte não são gerados. Custo diário só é lido com `cost_status=complete`;
CMV do período exige cobertura e custos completos. No relatório de um mês,
a comparação usa o intervalo de dias correspondente do mês anterior, com
fim ajustado ao calendário. Só há base se o dia inicial existir no mês
anterior e todos os dias desse intervalo estiverem completos e dentro do plano. A variação percentual de líquido
exige também líquido atual e denominador anterior positivo.

## Conferência autorizada (filial 4, laboratório)

Em PowerShell, com o cliente MariaDB instalado e o laboratório em loopback,
use a conta **somente leitura** do laboratório. Entre no Dash de teste com
uma sessão autorizada para a loja CRMF correspondente à filial 4. Disponha do
valor de `__Host-crmf_tenant` dessa sessão sem copiá-lo para o terminal como
argumento, arquivo ou log. Execute:

```powershell
.\scripts\conferir_dash.ps1 -DashBase 'https://<dash-de-teste>' `
  -Loja '<uuid-da-loja-de-teste>' -UsuarioERP '<usuario-somente-leitura>' `
  -MariaDbExe '<caminho-do-mariadb.exe>' -PortaERP 3306
```

O script pede a senha e o cookie com entrada oculta, executa um `SELECT` em
transação `READ ONLY` local e só faz `GET /v1/dash/report` por HTTPS. Mostra o
líquido e os cupons de cada dia de setembro e novembro de 2026. Falha se
houver diferença em dia `complete` ou se um mês não tiver nenhum dia
`complete`. Dias parciais, sem cobertura ou fora do plano não são prova de
reconciliação; um dia completo sem agregado só confere como vazio se a
origem também não tiver linhas elegíveis. O plano e os dados de teste devem
alcançar os dois meses. Não rode na base real nem coloque resultados no Git.
