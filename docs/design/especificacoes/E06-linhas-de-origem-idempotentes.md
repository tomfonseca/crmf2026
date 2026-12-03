# E06 — Linhas de origem com gravação idempotente e reprojeção do dia

## Objetivo
Criar na central (banco da rede, schema do tenant) o armazenamento **por linha de origem**
`(loja, movment_id)` com hash de versão, e a função que aplica um conjunto de linhas
brutas de forma **idempotente**: mesma linha = nada muda; linha alterada (ex.: cancelada)
= atualiza, registra a mudança e **reprojeta** os fatos e o agregado do dia afetado.
É a base do modo delta: repetir, sobrepor ou reordenar lotes nunca duplica nem perde.

## Fora de escopo
Ligar ao receptor/processamento HTTP (E08), aceitar anúncio v2 no receptor, histórico
pelo plano (E07), exclusão física de linhas (E15), vendedor/grupo (E17), mudar `Import`.

## Leitura obrigatória (≈ 900 linhas)
| Arquivo | Faixa |
|---|---|
| `internal/server/salesingest/store.go` | inteiro (95): `Import`, travas, colunas gravadas |
| `internal/server/salesingest/decode.go` | inteiro (167): como uma linha bruta vira `salesbatch.Item` (regra de venda, chaves `RowKey`/`SaleKey`, dia, `SoldAt`) |
| `internal/salesbatch/sales.go` | só `type Item` e `Summarize` (`grep -n`) |
| `internal/shared/rawsales/row.go` | inteiro (curto) |
| `migrations/tenant/00002_dash_read_model.sql` | linhas 1–120 (`dim_product`, `fact_sale_item`, `agg_store_day`) |
| `migrations/tenant/00003_sales_ingestion.sql` | inteiro |
| `internal/server/salesingest/store_integration_test.go` | inteiro (144): preparação do PostgreSQL e asserções |
| `tests/integration/sales-ingestion.sh` | inteiro (harness que roda no Windows via bash + Docker) |
Leituras extras do mesmo pacote são permitidas; registre no relatório.

## Mudanças
1. **Migração do tenant** `migrations/tenant/00004_source_sale_rows.sql` (aditiva):
   - `source_sale_rows(store_id uuid, movement_id bigint, source_filial int, cells jsonb
     (array de 12 textos ou null, na ordem de `rawsales.Row.Cells`), version_hash text
     CHECK hex 64, business_date date NULL, first_batch_id uuid, last_batch_id uuid,
     first_seen_at timestamptz, updated_at timestamptz, PRIMARY KEY(store_id, movement_id))`
     e índice `(store_id, business_date)`.
   - `source_sale_row_changes(id bigserial PK, store_id, movement_id, old_hash NULL,
     new_hash, batch_id, changed_at)` somente-anexação (grants como os da 00003; sem
     UPDATE/DELETE para o papel da aplicação).
   - Down irreversível, como as demais. **Não aplicar** em ambiente real.
2. **Hash de versão** em `internal/shared/rawsales/version.go` (arquivo novo):
   `func VersionHash(r Row) string` = SHA-256 hex de uma serialização canônica e
   inequívoca das 12 células (distingue NULL de texto vazio; ex.: prefixo de tamanho).
   Determinístico, documentado e com teste de vetores fixos.
3. **Mapeamento por linha**: extrair de `decode.go` a conversão de **uma** linha bruta em
   `salesbatch.Item` (ou "não é venda") para uma função interna reutilizável, **sem mudar o
   comportamento de `Decode`** (testes existentes continuam iguais).
4. **`salesingest.ApplyRows(ctx, pool, store uuid, batch uuid, filial int32, rows
   []rawsales.Row) (ApplyReport, error)`** em arquivo novo `apply.go`:
   - Uma transação; `pg_advisory_xact_lock` por loja, igual ao `Import`.
   - Valida cada linha (filial igual à configurada, `movment_id` inteiro canônico, sem
     duplicata no lote). Erro = nada gravado.
   - Para cada linha: compara `VersionHash` com o gravado. Igual: nada. Novo ou diferente:
     upsert em `source_sale_rows` (mantém `first_*`, atualiza `last_batch_id`/`updated_at`),
     registra em `source_sale_row_changes`, guarda o(s) dia(s) afetado(s) (o antigo e o novo,
     se a data mudou).
   - **Reprojeção** dos dias afetados: para as linhas alteradas, remove de `fact_sale_item`
     a chave antiga e reinsere se a versão atual for venda (mesmas chaves e colunas que o
     `Import` usa, inclusive `dim_product`); depois recalcula `agg_store_day` do dia a
     partir de `fact_sale_item` (soma bruta, desconto, líquido, quantidade, cupons =
     `COUNT(DISTINCT source_sale_key)`, `last_sale_at = MAX(sold_at)`,
     `cost_status='unvalidated'`); dia sem venda → remove a linha do agregado (não cria
     dia zero). Atualiza `store_dataset_status` como o `Import`.
   - `ApplyReport{Received, Unchanged, Inserted, Updated, DaysReprojected int}`.
   - Não escreve `store_day_coverage` (cobertura continua não estabelecida).
5. Comentário no topo de `apply.go` explicando a convivência com `Import`: as chaves são
   as mesmas; um dia carregado por `Import` pode depois ser corrigido por `ApplyRows`.

## Testes
- Unitários: vetores fixos de `VersionHash` (NULL ≠ vazio, ordem importa); mapeamento por
  linha idêntico ao de `Decode` em uma tabela de casos.
- Integração (padrão de `store_integration_test.go`, tag `integration`):
  1. aplicar o mesmo lote 10× → estado e agregado idênticos, `Unchanged` cresce;
  2. dois lotes sobrepostos em ordem invertida → mesmo estado final;
  3. venda depois cancelada (`cancelado` N→S) → some de `fact_sale_item`, agregado do dia
     diminui; recolocada → volta;
  4. linha que muda de dia → os dois dias reprojetados;
  5. dia que fica sem vendas → linha do agregado removida;
  6. filial divergente ou `movment_id` duplicado → erro e nada gravado;
  7. o histórico de mudanças não aceita UPDATE/DELETE pelo papel da aplicação;
  8. dia antes importado por `Import` corrigido por `ApplyRows` sem duplicar.
- Rodar com o harness: `bash tests/integration/sales-ingestion.sh` (Git Bash no Windows, já
  usado pelo projeto; compila os binários Linux e sobe PostgreSQL descartável sem rede).

## Aceite
`python scripts\tasks.py gen lint-backend test-backend` verdes (QF1001 de
`parent_lease_windows.go` é preexistente; registre e siga); `sales-ingestion.sh` verde;
`Decode`/`Import` e seus testes intocados; migração 00004 testada e **não aplicada**.

## Armadilhas
- Agregado sempre recalculado do zero para o dia a partir dos fatos; nunca somar delta.
- `cupons` não se soma entre lotes: sempre `COUNT(DISTINCT)` no dia inteiro.
- Hash de versão é da linha **bruta**, não do item mapeado (cancelamento muda o bruto).
- O lote pode ter até `rawsales.MaxRows` linhas; mantenha uma única transação curta.
