# H1 — recusa e continuidade do histórico

## Estado da entrega

**Parcial; incidente real ainda não encerrado.** Sem push, deploy, instalação,
reenvio ou alteração do ERP. Worktree `D:\Dev\casa\crmf-h1`, ramo
`sync/h1-historico-recusa`, criado da main disponível na criação
(`172518952ab0e6cb961819536dc5a6d71bd944d5`).

### Rebase sobre F10E — 05/12/2026

- Ramo rebaseado sobre a main solicitada,
  `1fc580d6983e2a4ef0c495049755d4dce92dbd4a`, que incorpora F10E.
  O rebase foi automático, sem conflitos textuais; a composição foi conferida
  no diff e pelos testes combinados, sem substituir o layout por uma versão antiga.
- Preservados o limite de coluna de 1100 px, faixas flexíveis, tooltip contido
  e rodapé responsivo F10E, junto com resumo, marcador de erro e diagnóstico H1.
  `devices.css`, `device-sync.css` e a regressão `device-layout.spec.ts` permanecem
  idênticos à main. Não houve nova regra de sincronização ou alteração da origem.
- `python scripts/tasks.py gen` executado: contratos regenerados sem diff adicional.
- A main termina em `00042_device_failure_observations.sql`. Logo,
  **00043_cold_validation.sql é a próxima migração control**, sem colisão de número.
  A integração padrão conferiu aplicação/idempotência apenas nas bases sintéticas.
- Retry solicitado pela central **não implementado**, conforme prioridade explícita
  do dono. Consultas de produção continuam pendentes; serão fornecidas pelo dono
  depois do deploy. Nenhuma consulta à VPS/ERP foi executada neste rebase.

### O que foi comprovado e corrigido

- `history.Next` escolhia o dia mais recente não confirmado; `Runner.Step`, ao
  receber `rejected/invalid`, devolvia erro sem mudar a elegibilidade de `sent`.
  Logo, voltava ao mesmo recibo indefinidamente. A regressão
  `TestPermanentRefusalDoesNotBlockPreviousDay` falhou antes da correção e passou
  depois, exercitando Runner + spool SQLite reais. Isso comprova o defeito no
  código, **não comprova o estado do processo instalado**.
- Recusas permanentes ficam como `failed` na projeção local, com motivo e versão
  preservados em `history_retries`. Não contam como cobertura. O dia anterior
  torna-se elegível na próxima passagem. A geração recusada é conservada.
- Falhas transitórias e recibos ainda pendentes têm prazo por dia, persistente:
  30 segundos inicialmente, crescendo até uma hora. Mantêm geração e chaves
  idempotentes. Dias em espera não bloqueiam os demais. O loop externo não aplica
  novamente seu backoff global a uma operação já adiada por dia; falhas anteriores
  à seleção de um dia continuam com o backoff existente.
- Uma versão diferente do agente recoloca os dias permanentemente recusados em
  leitura, descartando apenas as partes locais da geração explicitamente
  recusada e gerando nova identidade. Não altera dias confirmados.
- A central conserva `reason=invalid` e acrescenta diagnóstico separado: código,
  campo, parte e linha (base 1 dentro da parte; 0 em regras de lote/geração).
  Nenhum valor ERP, SQL, erro de driver ou identificador de movimento compõe o
  diagnóstico. Exemplos de regras: `canonical_int32`, `civil_time`,
  `duplicate_movement`, `movement_other_day`, `parquet_schema_count`.
- Migration control **00043** adiciona `cold_generations.validation`. O QG recebe
  esse diagnóstico no detalhe do lote. O recibo do agente só inclui o campo
  quando o cliente envia `X-CRMF-Cold-Validation: 1`; clientes antigos continuam
  recebendo o JSON estrito anterior. Agente novo aceita ambos e conserva o
  diagnóstico específico no motivo local quando disponível.
- O resumo do QG usa o menor dia tratado pela fila cold central, independente dos
  40 dias exibidos. O último erro não superado por geração mais nova tem consulta
  independente e botão que abre o lote, mesmo que esteja fora da faixa.

### Bloqueios e limites que NÃO foram resolvidos

1. **Motivo exato de 03/08/2026: ainda desconhecido.** O `invalid` antigo apagou a
   distinção entre validação Parquet, mapeamento, duplicidade e colisão com outro
   dia. Não é possível recuperá-la só da palavra `invalid`. Não foi inventada
   uma linha culpada nem flexibilizada qualquer regra de venda.
2. `C:\ProgramData\CRMF` e `C:\ProgramData\CRMF.history` recusaram leitura com
   `Permission denied`. Não houve elevação, alteração de ACL, parada de serviço
   ou abertura do banco protegido. Portanto retry/lock/boundary a–d no processo
   real continuam **não verificados**.
3. Não havia credencial autorizada disponível para `crmf_leitura`. Não houve
   tentativa com root, credencial alternativa ou banco de outro ambiente.
   `E:\crmf\db` e `crmf-local-db-1` não foram acessados.
4. **Lacuna de 20/11 a 03/12: não verificada.** A VPS não foi acessada; só o dono
   pode executar as consultas abaixo. `missing` na tela não prova dia vazio.
   A fila percorre D-2 até o início autorizado pelo plano, incluindo o mês atual;
   isso prevê a passagem por novembro, mas não prova cobertura já feita. Dias
   locais já confirmados não são automaticamente reenviados por uma lacuna da
   central. Primeiro é necessário cruzar as evidências.
5. **Pedido explícito de retry pela central adiado pelo dono.** Não foi
   implementado neste rebase. O caminho automático existente é mudança de versão
   do agente. Não há botão/rota de comando de retry e não se deve usar UPDATE
   manual na VPS como substituto.
6. O replay opt-in abaixo foi compilado, mas **não executado com dados reais**
   (skip sem autorização/credencial). Ele testa leitor real → encoder real do
   Runner → `salesingest.Decode`; não testa colisão com fatos já existentes na
   central. Se o replay passar, investigar também `movement_other_day`, partes,
   checksum e o bruto original conservado. Nenhuma correção de origem pode ser
   declarada antes dessa evidência.

## Validação local

- Regressão vermelha executada antes da correção:
  `go test ./internal/agent/history -run TestPermanentRefusalDoesNotBlockPreviousDay -count=1`.
  Resultado anterior: `history stuck after refusal`, apenas o mesmo dia no spool.
- `python scripts/tasks.py test-backend`: Go (`go test ./...`) passou; Python
  executou 103 testes, com 23 skips opt-in/plataforma esperados, sem falhas.
- `go vet ./...`, `python scripts/tasks.py lint-backend` (gofmt, golangci-lint,
  guard de privacidade SQL e Terraform fmt) e `build-backend`: passaram.
- `python scripts/tasks.py integration`: 126 testes de topo passaram, com
  20 skips opt-in esperados. Apenas PostgreSQL/MariaDB/Azurite sintéticos do
  projeto `crmf-dev`; nenhuma instância ERP real. A suíte isolada abaixo cobre
  também recepção, transferência e administração opt-in que esse alvo pula.
- `bash tests/integration/sales-ingestion.sh`: 114 testes de topo passando,
  PostgreSQL descartável sem rede, sem ERP. Inclui diagnóstico durável/recibo
  negociado, rollback da recusa sem alteração de fatos, transferência real,
  autenticação e HTTP/QG. Os testes de polling simulam o vencimento do prazo
  por dia para não aguardar 30 segundos por iteração.
- Frontend: lint, typecheck, Vitest (296 em 44 arquivos), build e suíte Chromium
  completa (**85 testes**), sequencialmente. Build apenas com os avisos existentes
  de tamanho de chunks do Vite.
- Mantidos os 8 cenários F10E originais. `history-refusal.spec.ts` agora cobre
  também 8 combinações: 1440/1920/2560/390 px × light/dark. Confere erro de agosto
  fora da faixa de dezembro → abrir lote → código/campo/parte/linha visíveis,
  limite/alinhamento da coluna F10E, faixa preenchida, tooltip contido,
  painel sem overflow e ausência de escritas/rotas inesperadas/erros JavaScript.
- Fixtures exclusivamente sintéticas. O teste `-tags=lab` é opt-in e não faz
  upload, não escreve arquivo de vendas e só imprime contagem ou diagnóstico.

## MSI 0.4.4

Regenerados do ramo rebaseado, não instalados, em
`D:\Dev\casa\crmf-h1\dist\`. Os executáveis x64 e x86 foram consultados com
`agent.exe version`; ambos retornaram `0.4.4`:

| Arquivo | SHA-256 |
| --- | --- |
| `CRMF-Agente-0.4.4-x64.msi` | `b55625795290185c53e4024fa7668f6c45c8de864bc979874ea9f2b0c4a4d573` |
| `CRMF-Agente-0.4.4-x86.msi` | `2b3958307870d4960b6bac93f79f498c33012a8a62c8654142ce7295e28ae6bf` |

São candidatos locais, sem assinatura/aceite de upgrade do laboratório.
**Não considerar a geração do MSI prova de resolução do incidente.**

## O que o dono precisa fazer — laboratório

1. Em PowerShell elevado, somente consultar os serviços; não alterar ACL ou banco:

```powershell
Get-CimInstance Win32_Service -Filter "Name='MariaDB' OR Name='CRMFAgent'" |
  Select-Object Name, State, ProcessId, PathName
```

Confirmar que MariaDB usa a instalação/configuração em `D:\crmf\erp-nativo`
e porta 3306. Se divergir, não executar o replay até ajustar o procedimento
com acesso autorizado. Não consultar a instância de E: ou containers antigos.

2. Consultar apenas metadata do spool protegido (terminal autorizado; Python
   usa `mode=ro`, sem abrir payloads). Não usar o `spool-inspect` que exige lease
   exclusivo enquanto o serviço estiver ativo:

```powershell
@'
import json, sqlite3
c = sqlite3.connect('file:C:/ProgramData/CRMF.history/state.db?mode=ro', uri=True, timeout=2)
print('identity', c.execute('SELECT version,source_store FROM identity').fetchall())
print('days', c.execute("SELECT day,state,generation FROM history_days ORDER BY day LIMIT 8").fetchall())
print('parts', c.execute("SELECT day,part,attempts,received,json_extract(announcement,'$.row_count') FROM history_parts WHERE day='2026-08-03' ORDER BY part").fetchall())
if c.execute("SELECT 1 FROM sqlite_master WHERE name='history_retries'").fetchone():
    print('retries', c.execute("SELECT day,reason,agent_version,attempts,next_attempt,permanent FROM history_retries WHERE day='2026-08-03'").fetchall())
c.close()
'@ | python -
```

A leitura dessa metadata distingue `sent`/partes recebidas de tentativa de envio;
ela sozinha não identifica locks de processo nem prova boundary a–d. Para
boundary também é necessário inspecionar o hot spool (Pass/Verify, lotes sem
transferência e hot sem confirmação), preservando seu estado. Não apagar o
spool ou marcar dias confirmados manualmente.

3. Replay em Git Bash na worktree, senha digitada silenciosamente (não colocar
   em argv, arquivo versionado, chat ou saída). Não usar `set -x`:

```bash
cd /d/Dev/casa/crmf-h1
read -rsp 'Senha de crmf_leitura: ' H1_LAB_PASSWORD; printf '\n'
export H1_LAB_PASSWORD
H1_LAB_ON_D=1 go test -tags=lab ./internal/server/salesingest \
  -run '^TestLabAugust03ReaderToCentralValidation$' -count=1 -v
unset H1_LAB_PASSWORD
```

Compartilhar só a contagem/diagnóstico seguro, não o payload. Com o resultado,
localizar a regra/linha e corrigir a origem comprovada. Depois combinar a
publicação da migration/API/QG com upgrade pelo MSI da arquitetura instalada.
Não executar reenvio de venda, pareamento novo ou limpeza destrutiva como parte
deste relatório. A versão 0.4.4 libera o restante da fila mesmo quando o dia ainda
precisa de correção, mas não promete que o dado recusado passará na validação.

## O que o dono precisa consultar — VPS (somente leitura)

Os comandos abaixo assumem o projeto documentado `crmf-pilot`, socket local do
PostgreSQL e bases `crmf_control`/`crmf_analytics`. Primeiro confirmar o nome:

```bash
docker ps --format '{{.Names}}\t{{.Image}}'
```

Não usar `docker inspect` completo nem imprimir ambientes/arquivos de segredo.
Se o nome não for `crmf-pilot-postgres-1`, parar e informar somente o nome do
serviço para ajustar o comando, sem improvisar outra base.

### Geração recusada e cobertura de recepção de novembro

```bash
docker exec -i -u postgres \
  -e PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=10000' \
  crmf-pilot-postgres-1 psql -X -h /run/postgresql -d crmf_control -v ON_ERROR_STOP=1 <<'SQL'
BEGIN READ ONLY;
SELECT g.day,g.state,g.reason,g.attempts,g.next_attempt_at,g.created_at,g.finished_at,
       p.part,p.announcement->>'row_count' AS rows,
       t.schema_name,g.store_id
FROM core.cold_generations g
JOIN core.tenants t ON t.id=g.tenant_id
LEFT JOIN core.cold_parts p USING(device_id,day,generation)
WHERE g.generation='01a24396-f5f8-743e-8573-104beeb343c5'
ORDER BY p.part;
WITH target AS (
 SELECT store_id FROM core.cold_generations
 WHERE generation='01a24396-f5f8-743e-8573-104beeb343c5'
)
SELECT d::date AS day,g.state,g.reason,g.created_at,g.finished_at
FROM generate_series(date '2026-11-20',date '2026-12-03',interval '1 day') d
CROSS JOIN target t
LEFT JOIN core.cold_generations g ON g.store_id=t.store_id AND g.day=d::date
ORDER BY d,g.created_at;
WITH target AS (
 SELECT store_id FROM core.cold_generations
 WHERE generation='01a24396-f5f8-743e-8573-104beeb343c5'
)
SELECT d::date AS day,r.state,count(r.id) AS hot_receptions
FROM generate_series(date '2026-11-20',date '2026-12-03',interval '1 day') d
CROSS JOIN target t
LEFT JOIN core.raw_receptions r ON r.store_id=t.store_id
 AND r.announcement->>'track'='hot'
 AND left(r.announcement->>'window_from',10)<=d::date::text
 AND left(r.announcement->>'window_to',10)>=d::date::text
GROUP BY d,r.state ORDER BY d,r.state;
COMMIT;
SQL
```

A coluna de diagnóstico nova não é consultada acima porque a produção pode
não ter migration 00043. Não migrar só para executar a consulta.

### Cobertura analítica por dia (inclusive dias vazios)

O comando resolve loja/schema pela geração informada, sem senha e sem escolher
uma rede pelo nome. Exige exatamente uma correspondência:

```bash
binding=$(docker exec -u postgres \
  -e PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=10000' \
  crmf-pilot-postgres-1 psql -X -qAt -h /run/postgresql -d crmf_control \
  -v ON_ERROR_STOP=1 -c "SELECT t.schema_name,g.store_id FROM core.cold_generations g JOIN core.tenants t ON t.id=g.tenant_id WHERE g.generation='01a24396-f5f8-743e-8573-104beeb343c5'")
if [[ $binding =~ ^(t_[a-z0-9_]+)\|([a-f0-9-]{36})$ ]]; then
  docker exec -i -u postgres \
    -e PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=10000' \
    crmf-pilot-postgres-1 psql -X -h /run/postgresql -d crmf_analytics \
    -v ON_ERROR_STOP=1 -v schema="${BASH_REMATCH[1]}" -v store="${BASH_REMATCH[2]}" <<'SQL'
BEGIN READ ONLY;
SELECT d::date AS day,c.status,c.source_row_count,c.processed_at,
       a.generation AS applied_cold_generation
FROM generate_series(date '2026-11-20',date '2026-12-03',interval '1 day') d
LEFT JOIN :"schema".store_day_coverage c
 ON c.store_id=:'store'::uuid AND c.business_date=d::date
LEFT JOIN :"schema".cold_applied_days a
 ON a.store_id=:'store'::uuid AND a.business_date=d::date
ORDER BY d;
COMMIT;
SQL
else
  printf '%s\n' 'Alvo ausente ou ambíguo; nenhuma consulta analítica executada.' >&2
fi
unset binding
```

`complete` com `source_row_count=0` é dia conferido vazio; ausência de linha não
é zero. Cruzar isso com recepções/estado local antes de concluir o motivo ou
prometer reparo automático. Se faltar uma data, a consulta seguinte (a definir
com o resultado) deve separar ausência de coleta, recepção sem aplicação e
cobertura incompleta. Nenhum dado de venda detalhado é necessário nessa etapa.
