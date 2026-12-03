# Referência de relógio MariaDB — sondagem explícita (item7)

Fonte/testes e CLI assistida implementados; **não é scheduler nem autorização de
captura**. Não acessa o ERP real automaticamente. O relógio PostgreSQL do canal de
presença permanece outra amostra, nunca substituto para `NOW()` da origem.

## Prova limitada e autoridade

`source.ProbeClock` reutiliza o preflight existente: config fechada sem senha/DSN,
TCP loopback numérico, conta não-admin, MariaDB10.4, sessão RO/RR confirmada,
limites de conexão/query/operação, grants mínimos e metadata/índices do perfil
local confirmado. Depois executa **uma** instrução constante, sem tabela de negócio:

```sql
SELECT DATE_FORMAT(NOW(6),'%Y-%m-%d %H:%i:%s.%f') AS source_now,
       DATE_FORMAT(UTC_TIMESTAMP(6),'%Y-%m-%d %H:%i:%s.%f') AS source_utc
LIMIT 1
```

As duas funções são amostras do início da **mesma instrução**, não dois relógios
independentes. O adaptador exige ambas as colunas/uma linha, timestamps canônicos
com6casas, perfil2000–2100 e correspondência **exata**, incluindo microssegundos,
com as regras pinadas `America/Sao_Paulo` de `storetime`. Resolve o segundo civil
pelo parser existente e soma apenas a fração validada; gaps/folds são recusados
mesmo se o UTC pudesse escolher um dos lados. Não normaliza data inválida.

Nenhum `time.Now()`, TZ/ZONEINFO do host, timezone Windows, calendário do banco de
controle ou último movimento escolhe a data. O probe não faz `SET time_zone`, SET
GLOBAL, DDL/DML, grants ou ajustes de clock. Sessão em UTC ou offset incompatível
é erro, não conversão/fallback silenciosos. Coincidência de offset neste instante
**não prova o nome IANA configurado na sessão** nem concordância futura.

Só retorna após ROLLBACK positivo da mesma transação. Falha de preflight, scan,
linha/coluna extra, NULL, leitura/cancelamento/fechamento da transação, mismatch,
gap/fold ou rollback retorna resultado zero e erro redigido; sem retries.

**O que isso não prova:** sincronização NTP/precisão externa, autenticidade do
relógio do servidor fora da confiança do endpoint, data máxima dos movimentos,
cobertura, loja↔filial, janela permitida/histórico/retention, geração/completude,
conector assinado ou retomada de snapshot. `source_local_date` descreve NOW do
servidor; fonte restaurada histórica não fica atual por passar nessa sondagem.
A confirmação local autorizada de `movment.data_hora` como hora da loja continua
separada; não é reinterpretação genérica de outros timestamps do ERP.

O resultado é `ClockObservation`: schema1, scope fixo, strings locais originais,
instante UTC correspondente, zona/digest das regras, `read_only:true`,
`business_rows_read:0`, `capture_authorized:false`. Sem DSN, conta, senha, IDs de
loja/tenant/dispositivo, dados de linha ou erros SQL. Não persistido/cacheado.

## CLI e identidade original

```text
agent source-clock --state <estado-original-autorizado>
```

Abre estado/lease originais. Prova nova da chave DPAPI original ao servidor
**antes** de abrir a fonte, então usa config/senha protegidas; falha não tenta
outra conta/origem, repareamento ou chave nova. CLI não aceita senha/token, data,
timezone ou referência imposta em flags/ambiente; saída somente após Close do
estado confirmado. Comando é assistido, não colocar em loop: cada chamada usa
uma sessão nova, sujeita ao limite original de sessões.

É preciso que endpoint/conta/escopo reais tenham autorização própria; perfil
local não expõe/unlocka automaticamente uma fonte restaurada socket-only. O SCM
não chama esse método. Não cria lotes, cursores, janelas, uploads ou tabelas, nem
passa a reportar `db_reachable:true` no heartbeatv2. Uso futuro pelo scheduler
precisa leitura dentro da transação de captura apropriada, fresh policy/conector
verificados e protocolo de completude; não reutilizar uma observação antiga como
snapshot ou licença de reextração.

## Validação

Testes puros/scripted: microsegundos/cross-midnight, data da fonte futura sem host
clock, regras históricas DST, mismatch UTC/-02/microssegundo, inválido/gap/fold,
resultado zero no erro tardio/rollback e nenhum business SELECT/SET adicional.
Testes Windows do estado original: DPAPI/SQLite/TLS/prova da chave reais; callback
SQL só após autenticação, erro não muda config/ciphertext/SQLite. Não é serviço
instalado/conta virtual ou end-to-end contra ERP de loja.

Fixture nativa MariaDB: imagem pinada/label nonce/port TCP loopback aleatório,
datadir/tmpfs sem volume persistente. `--default-time-zone=-03:00` definido **na
criação do servidor sintético**, não pelo probe. Só esse container é controlado;
global timezone/read_only e contagem zero de linhas sintéticas conferidos antes
do restante do ensaio preexistente de captura local. Sem uso do ERP restaurado,
readers aposentados, USB, VPS ou credenciais reais. Não é evidência nova de regra
de negócio, aceite de extração ou relógio externo.
