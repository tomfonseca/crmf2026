# E11 — Checksum do dia por hora e sessão única de leitura do ciclo (agente)

## Objetivo
No pacote `internal/agent/source`, sobre a E10 já entregue:
1. **Checksum** do dia e de cada hora, calculado no MariaDB só com SELECT, e a mesma conta
   reproduzível em Go a partir das linhas brutas (para a central comparar depois).
2. **`ReadCycle`**: probe + delta + checksum de D0 por hora em **uma única sessão** de
   leitura, porque `Probe` e `ReadDelta` separados abrem duas conexões e repetem o preflight.
3. **`ReadHours`**: reler só as horas cujo checksum mudou.

## Medições (laboratório, 2026-12-03)
Checksum D0..D-7 por dia: 41–57 ms com o índice `(filial_id, data_hora)`; dia típico de poucos milhares de
linhas. Não há coluna de alteração em `movment`: cancelamento e alteração só aparecem pelo
checksum. IDs mudaram de sequência em algumas lojas: o delta por ID é atalho, o checksum é a
garantia.

## Fora de escopo
Fila local, marca-d'água persistida, envio, ciclo do serviço (E12), central.

## Base
Ramo da E10 (`sync/e10-leitura-incremental`, commit `897353f`): reutilize `readSource`,
validação de linha e o driver falso de testes.

## Leitura obrigatória (≈ 900 linhas)
| Arquivo | Faixa |
|---|---|
| `internal/agent/source/incremental.go` | inteiro (171) |
| `internal/agent/source/incremental_test.go` | cabeçalho e 2 testes, para o driver falso |
| `internal/agent/source/incremental_integration_test.go` | inteiro (200): fixture MariaDB sintética |
| `internal/agent/source/capture.go` | linhas 35–60 (janela local do dia via `storetime`) |
| `internal/agent/source/diagnose.go` | `readSource` e `projection` (`grep -n`) |
| `internal/shared/rawsales/row.go` | inteiro |

## Definição canônica (normativa)
Por linha, `crc = CRC32(CONCAT_WS(CHAR(31), c1, …, c12))` onde cada `ci` é
`IFNULL(CAST(col AS CHAR), '\N')`, nas colunas e ordem de `projection()`.
Por grupo (dia ou hora local, pela `data_hora`): `count = COUNT(*)`,
`sum = SUM(crc)` (DECIMAL, sem estouro), `xor = BIT_XOR(crc)`.
Em Go: `rawsales.RowCRC(r Row) uint32` (arquivo novo `internal/shared/rawsales/checksum.go`)
monta o mesmo texto a partir de `r.Cells()` (nil → `\N`) e usa `crc32.ChecksumIEEE`;
`rawsales.Sum(rows) Checksum{Count int64; Sum uint64; Xor uint32}`.
O teste de integração **prova** que, para todas as linhas da fixture, o CRC do MariaDB é
igual ao de Go (atenção a formato de `datetime` e `decimal` como texto).

## Interface
```go
type HourSum struct{ Hour int; Sum rawsales.Checksum }
type DaySum struct{ Day string; Total rawsales.Checksum; Hours []HourSum } // só horas com linhas
type Cycle struct{ MaxID int64; Delta Delta; Today DaySum }
// ReadCycle: uma sessão; probe, delta (after/overlap/limit como ReadDelta) e checksum por hora do dia `day`.
func ReadCycle(ctx, c Config, password []byte, day string, after, overlap int64, limit int) (Cycle, error)
// ReadDaySums: checksum por dia e hora de vários dias (D-1..D-7), uma sessão.
func ReadDaySums(ctx, c Config, password []byte, days []string) ([]DaySum, error)
// ReadHours: linhas das horas pedidas de um dia, ordenadas por (data_hora, movment_id).
func ReadHours(ctx, c Config, password []byte, day string, hours []int, limit int) (Delta, error)
```
`Probe`/`ReadDelta` da E10 continuam existindo e passam a usar o mesmo núcleo interno.

## Regras
- Só SELECT, mesma transação de leitura e mesmas verificações de `readSource`.
- Janela do dia pelo fuso da loja (`storetime`, como `captureLocal`), consulta pelo índice
  `filial_id` (`filial_id=? AND data_hora>=? AND data_hora<?`), `GROUP BY HOUR(data_hora)`.
- `ReadHours`: mesmas validações de linha da E10; limite ≤ `spool.MaxRows` com lookahead.
- Nada de log de valores ou senha.

## Testes
- Unitários (driver falso): `RowCRC` com vetores fixos (NULL vs vazio vs `\N` literal,
  datetime, decimal negativo); `Sum` independe da ordem; `ReadCycle` faz **uma** abertura
  de conexão; dia sem linhas; horas ausentes não aparecem; erro em qualquer parte descarta tudo.
- Integração (gate `CRMF_AGENT_SOURCE_FIXTURE=1`, mesma fixture da E10, que o agente **pode**
  rodar): CRC MariaDB = Go para todas as linhas; alterar `cancelado` de uma linha muda só a
  hora dela; EXPLAIN do checksum usa `filial_id` com `type=range`; tempo de `ReadCycle`
  registrado no relatório.

## Aceite
`python scripts\tasks.py lint-backend test-backend` (QF1001 preexistente: registre e siga);
integração da fixture verde; E10 e `CaptureLocal` sem mudança de comportamento.

## Armadilhas
- `CONCAT_WS` ignora NULL: por isso o `IFNULL(..., '\N')` em cada coluna.
- `SUM` de CRC32 em MariaDB vira DECIMAL: leia como texto e converta para `uint64`.
- `BIT_XOR` de conjunto vazio devolve 0: não confunda com "dia sem linhas" (use `count`).
