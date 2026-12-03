# E10 — Leitura incremental no ERP (agente)

## Objetivo
Adicionar ao pacote `internal/agent/source` duas leituras **somente-SELECT** pela chave
primária `(filial_id, movment_id)`: o **probe** do maior `movment_id` da loja e a
**leitura do delta** com sobreposição. Sem tocar na fila local, na rede ou no ciclo
(E12 integra).

## Medições que embasam (laboratório, 2026-12-03)
Com `FORCE INDEX (PRIMARY)`: leitura incremental e probe em 30–50 ms (≈40 ms é abrir o
cliente); EXPLAIN `range` na PK (≈200 linhas) e `Select tables optimized away` no
`MAX`. Com o índice `filial_id` o mesmo custa 450–700 ms: **não usar**. IDs por loja
crescem em ordem, mas algumas lojas mudaram recentemente de sequência de IDs; por isso o delta é um atalho e a correção vem do checksum (E11).

## Fora de escopo
Checksum (E11), gravação no spool, marca-d'água persistida (E12), mudança do
`CaptureLocal`, qualquer escrita no ERP.

## Leitura obrigatória (≈ 800 linhas)
| Arquivo | Faixa |
|---|---|
| `internal/agent/source/capture.go` | inteiro (156) |
| `internal/agent/source/diagnose.go` | linhas 100–260 (`readSource`, `projection`) e 259–262 |
| `internal/agent/source/capture_test.go` | cabeçalho e o primeiro teste, para ver o **driver falso** usado |
| `internal/agent/source/diagnose_integration_test.go` | linhas 1–70 (gate `CRMF_AGENT_SOURCE_FIXTURE=1`) |
| `internal/agent/spool/spool.go` | só `type Row`, `FromCells`, `MaxRows` (use `grep -n`) |
Não ler: managed, transfer, servidor.

## Interface (arquivo novo `internal/agent/source/incremental.go`)
```go
type Delta struct {
    MaxID     int64       // maior movment_id lido (0 se nenhuma linha)
    Rows      []spool.Row // ordenadas por movment_id estritamente crescente
    Truncated bool        // true se havia mais linhas além do limite
}
// Probe devolve MAX(movment_id) da loja; loja sem linhas devolve 0.
func Probe(ctx, c Config, password []byte) (int64, error)
// ReadDelta lê linhas com movment_id > max(after-overlap, 0), até limit (<= spool.MaxRows).
func ReadDelta(ctx, c Config, password []byte, after, overlap int64, limit int) (Delta, error)
```
Versões internas recebem `open func(*mysql.Config)(*sql.DB, error)` como `captureLocal`.

## Regras de implementação
- Reusar `readSource` (mesma transação de leitura, mesmas verificações de usuário
  somente-SELECT, motor InnoDB e colunas). **Não** abrir conexão por outro caminho.
- Consulta exata do delta: `SELECT <projection()> FROM gerente.movment FORCE INDEX
  (PRIMARY) WHERE filial_id=? AND movment_id>? ORDER BY movment_id LIMIT ?`. Probe:
  `SELECT MAX(movment_id) FROM gerente.movment FORCE INDEX (PRIMARY) WHERE filial_id=?`
  (`NULL` → 0). Paginar de 200 em 200 como o `captureLocal`, sem `OFFSET`.
- Validar cada linha como o `captureLocal`: `filial_id` igual à loja configurada,
  `movment_id` inteiro canônico, **estritamente crescente**, `data_hora` no formato de 19
  caracteres. Erro de validação → `ErrCapture` (sem dados no erro).
- `after-overlap` nunca negativo; `limit` entre 1 e `spool.MaxRows`; `Truncated` quando a
  linha `limit+1` existir (ler uma de lookahead, como no captureLocal).
- Nada de log de senha ou de valores de venda.

## Testes
- Unitários com o **mesmo driver falso** de `capture_test.go`: delta vazio; delta com
  sobreposição que reentrega linhas já vistas; `after=0`; `overlap` maior que `after`;
  ordem não crescente → erro; filial divergente → erro; `limit` com e sem truncamento;
  probe com loja vazia; probe após leitura; SQL emitido contém `FORCE INDEX (PRIMARY)` e
  não contém `OFFSET`.
- Integração (gate `CRMF_AGENT_SOURCE_FIXTURE=1`, mesma preparação do teste existente):
  `EXPLAIN` do delta mostra `type=range` e `key=PRIMARY`; delta de uma loja do laboratório
  (loja sintética da fixture) devolve linhas em ordem. **Quem implementa não consegue acessar o MariaDB do
  Windows**: escrever o teste e deixar o comando para o operador rodar
  (`CRMF_AGENT_SOURCE_FIXTURE=1 go test ./internal/agent/source -run Incremental`).

## Aceite
`make lint-backend test-backend` verdes; `CaptureLocal` e seus testes **intocados**;
nenhuma dependência nova no `go.mod`; relatório inclui o SQL exato e o EXPLAIN esperado.

## Armadilhas
- Sobreposição é em **IDs**, não em linhas: em lojas com sequência compartilhada o
  intervalo tem buracos; K=1000 IDs pode ser poucas linhas. Isso é intencional.
- `sql.RawBytes` só vale até o próximo `Next`: copiar antes de guardar (padrão atual).
- Não confiar em `MAX(movment_id)` como prova de completude: o chamador (E12) usa o
  checksum (E11) para isso.
