# E05 — Contrato v2 do anúncio de lote

## Objetivo
Definir e validar o **anúncio v2** (modo delta com marca-d'água), mantendo o v1
**byte a byte** inalterado. Nenhum comportamento de servidor ou agente muda nesta
etapa: o receptor continua aceitando só v1.

## Fora de escopo
Persistência delta (E06), envio inline (E08), agente (E10–E12), `row_hash` no Parquet
(etapas seguintes).

## Leitura obrigatória (≈ 450 linhas)
| Arquivo | Faixa |
|---|---|
| `internal/batchmeta/announcement.go` | inteiro (95) |
| `internal/batchmeta/announcement_test.go` | inteiro (57) |
| `internal/batchmeta/contract_test.go` | inteiro (verificar tamanho antes) |
| `api/ingest.openapi.yaml` | linhas 255–270, 560–575 e 665–700 (`BatchAnnouncement`) |
| `internal/server/rawreceive/service.go` | linhas 86–133 (`policy`) |
| `internal/agent/spool/transfer.go` | só as linhas que fazem `json.Marshal(r.Announcement)` e comparam o canônico (ver `grep -n canonical`) |
Não ler: resto do receptor, agente, `salesingest`.

## Formato v2
Os 9 campos do v1 mais **três obrigatórios**:
- `mode`: `"snapshot"` ou `"delta"`.
- `watermark_from`: inteiro ≥ 0 (último `movment_id` já confirmado, exclusivo).
- `watermark_to`: inteiro ≥ `watermark_from` (maior `movment_id` incluído, inclusivo), ≤ 2^63−1.
`schema_version` = 2. Em `snapshot`, `watermark_from` e `watermark_to` devem ser 0.
Em `delta`, `watermark_to` > `watermark_from`, ou os dois iguais quando `row_count` = 0. As regras existentes de `window_from/to` (≤ 31 dias, anos
2000–2100), `size_bytes ≥ 1`, `row_count` e SHA-256 valem para ambos.

## Mudanças
1. `Announcement`: acrescentar **campos de valor** `Mode string`, `WatermarkFrom int64`,
   `WatermarkTo int64` (tags `json:"mode,omitempty"` etc. só para o `Unmarshal`).
   **Não usar ponteiros**: o tipo é comparado com `==` em vários pontos (fila local,
   `matches`, ciclo, fuzz), e ponteiros comparariam endereços. Implementar
   `func (a Announcement) MarshalJSON()`: versão 1 emite **exatamente os 9 campos na ordem
   atual** (bytes idênticos aos de hoje; a fila local compara o JSON canônico e rejeita
   divergência); versão 2 emite os 12 campos, **inclusive zeros**. Com isso o fuzz
   existente e as comparações atuais continuam válidos sem alteração.
2. `Decode`: despachar por `schema_version`. 1 → exatamente os 9 campos como hoje
   (campo extra continua erro). 2 → exatamente 12 campos, sem nulos, sem duplicados, sem
   documentos extras, valores conforme acima. Qualquer outra versão → `ErrInvalid`.
3. `internal/server/rawreceive/service.go`, em `policy`: recusar `Version != 1` com o
   erro de anúncio inválido já usado, com comentário `// v2 habilitado na E06/E08`.
4. `api/ingest.openapi.yaml`: `schema_version` enum `[1, 2]`; propriedades opcionais
   `mode`, `watermark_from`, `watermark_to` com descrição da regra v2 (o `Decode` é a
   autoridade). `required` do v1 não muda. Regenerar (`python scripts/tasks.py gen`) e
   commitar só os gerados do contrato de ingestão.

## Testes
Em `announcement_test.go` (tabela): v1 válido continua válido e com o **mesmo JSON de
saída**; v1 com `mode` é recusado; v2 válido (`snapshot` e `delta`); v2 sem um dos três
campos; `mode` desconhecido; marcas negativas, invertidas ou acima de int64; snapshot com
marca ≠ 0; versão 3; campo duplicado; null; documento extra; 4097 bytes. Em `service`:
um v2 válido é recusado pelo receptor (comportamento v1 preservado).

## Aceite
`make lint-backend test-backend` verdes; `git diff --exit-code` dos gerados limpo;
nenhum teste existente alterado além de acrescentar casos; agente e receptor sem
mudança de comportamento observável.

## Armadilhas
- `omitempty` em `int64` descartaria o valor 0 no v2: por isso o `MarshalJSON` explícito.
- Não mexer em `MaxBytes`/`MaxRows` (limites do v1) nesta etapa.
- `contract_test.go` pode comparar o decodificador com o OpenAPI: atualizar junto.
