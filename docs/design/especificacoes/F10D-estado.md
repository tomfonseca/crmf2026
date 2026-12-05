# F10D — QG com evidência da central e agente v4

Base `99ee4ca`, branch `sync/f10d-qg-dados-reais`, worktree `crmf-f10d`.
Sem push, deploy, alteração de banco persistente ou acesso ao ERP restaurado/produção.

## Causa real de produção: CORS

Confirmado pelo dono em produção: o GET de
`/v1/hq/stores/{id}/devices/{device_id}/batches/{batch_id}` respondia **HTTP 200**,
mas sem `Access-Control-Allow-Origin`. O navegador bloqueava a resposta com
`No 'Access-Control-Allow-Origin' header` / `net::ERR_FAILED 200`.
**A causa do incidente não foi a 00042.**

A rota faltava em `internal/server/httpapi/auth.go`, na função `authRoute`.
Com isso, `authSecurity` não aplicava a política CORS/Origin nesse endpoint.
O handler ainda validava a sessão, mas o navegador não conseguia ler seu HTTP 200.
O diagnóstico inicial verificava status/JSON, sem exigir os headers CORS: esse
sinal não bastava para reproduzir a falha real do navegador.

Correção: entrada explícita **Platform / GET** para o detalhe de lote. A varredura
do contrato também encontrou e corrigiu as entradas GET ausentes de
`/v1/hq/batches` e `/v1/hq/batches/{id}`, além de restringir
`/v1/hq/stores/freshness` a GET antes de cair no padrão genérico GET/PUT de loja.

Regressões, ambas executadas primeiro em vermelho e depois em verde:

- `TestAuthRoutesCoverApplicationOpenAPI` lê **diretamente** `api/app.openapi.yaml`
  e percorre todas as rotas `/v1/*`, incluindo `/v1/hq/*`. Substitui os parâmetros
  por valores concretos e compara o realm e o conjunto exato de métodos de
  `authRoute` com o contrato. Não mantém uma lista manual de exceções/rotas.
- `checkDeviceBatchCORS`, na integração QG com MFA/sessão e ledger reais da fixture:
  Origin `https://qg.crmfarma.app.br` → **200**, corpo do lote aplicado,
  `Access-Control-Allow-Origin` exato, `Access-Control-Allow-Credentials: true`
  e `Vary: Origin`; origem estranha ou do Dash → **403** sem permissão CORS.
  Também verifica preflight GET → 204 e preflight POST → 403.

O nome público é apenas o valor do header Origin: todas as requisições dos testes
continuam no servidor TLS local, com PostgreSQL descartável. A confirmação de
produção veio do relato do dono, não de acesso remoto feito pelo agente.

### Proteção adicional para schema antigo (00042)

Executado primeiro o harness HTTP existente: verde. Acrescentada então a matriz
realista em `device_batch_v4_integration_test.go`, dentro do mesmo PostgreSQL
**descartável e sem rede externa**, com marcador obrigatório
`crmf-device-admin-fixture`. Nenhum banco publicado foi usado.

| Hipótese / fixture                                                                   | Resultado anterior à correção                                                                         |
| ------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------- |
| Hot recebido e depois aplicado no ledger tenant                                      | HTTP 200; ledger prevalece sobre recusa antiga                                                        |
| Cold v3 aplicado, inclusive carga inicial                                            | HTTP 200 no schema atual                                                                              |
| Cold recusado por `day_still_hot` e `checksum_mismatch`                              | HTTP 200 no schema atual                                                                              |
| Duas matrículas com filial ERP 4 na mesma loja, preservando o registro F4            | HTTP 200 pelo UUID proprietário; não é necessário resolver pelo binding atual                         |
| `cold_parts.received_at` **nulo**, como em peças conservadas anteriores à 00042      | HTTP 200; JSON omite o horário, cliente aceita                                                        |
| Schema sem a coluna `cold_parts.received_at`                                         | **HTTP 503**, `store_unavailable`, SQLSTATE **42703** (`undefined_column`), em todos os tipos de lote |
| Validação tipada: cold/initial/hot, datas civis, eventos da geração, horário omitido | Aceitos; não foi necessário desabilitar a validação                                                   |

**Falha distinta reproduzida em schema antigo:** a consulta `HQDeviceBatch` fazia `UNION ALL` entre raw e cold,
referenciando diretamente `p.received_at`, introduzido na 00042. PostgreSQL resolve
ambos os lados antes de aplicar os filtros: a coluna ausente derrubava inclusive
um GET de lote hot. Isso é diferente de a coluna existir com valor nulo.

A reprodução do schema anterior renomeia temporariamente **somente na fixture**
a coluna nova, restaurando-a ao terminar. Não executa Down de migração forward-only.
O sinal vermelho foi registrado antes de alterar consulta/cliente.

Esse teste permanece como proteção para instalações antigas: o erro SQL 503
reproduzido localmente **não explica o HTTP 200 bloqueado por CORS em produção**.
Não há evidência de ausência da 00042 na central publicada.

Proteção mantida: leitura opcional de `received_at` via `to_jsonb(p)`, com cast tipado.
Coluna ausente ou valor nulo não inventam um recibo; eventos e ledger continuam
sendo consultados nas fontes originais. O mesmo teste passa com/sem a coluna.
A validação do cliente continua exigindo identidade, datas válidas, limites e
estados/eventos conhecidos. Não há fallback para fixture ou para outro dispositivo.

## Fontes e precedência das faixas

### Histórico

`GET .../devices/{device_id}/sync` agora entrega **40 dias consecutivos** em
`history_days`, independentemente da presença de heartbeat v5:

1. Gerações cold da central, por loja e UUID exatos do dispositivo: aplicado,
   recusado com motivo, ou pendente. Consulta independente do limite de dez lotes
   da tabela; não deduz o histórico apenas das linhas visíveis.
2. `store_day_coverage` no banco tenant, via leitor restrito da loja: cobertura
   `complete` é prova prioritária de aplicação, inclusive dia completo com zero
   linhas. `partial` não prova aplicação nem substitui uma recusa conhecida.
3. `history_days` v5 só preenche dias sem evidência central; não troca uma cobertura
   aplicada por uma falha local antiga. `failures` acrescenta motivos locais.

A janela termina no **dia de negócio mais recente conhecido**, limitado ao instante
de consulta/revogação, e não no dia de recebimento do arquivo. Assim, uma carga
retroativa de agosto recebida em dezembro continua representável. Sem evidência,
a janela termina na data local atual e contém 40 dias `missing`.

Dias desconhecidos são `missing`, sem `at` nem `rows` fabricados. `empty` exige
prova de zero linhas, e não significa falta de informação. A faixa distingue
visualmente os dias desconhecidos (vazados), os conferidos sem linhas e as falhas.
A contagem é de **linhas**, nunca de vendas. Sem contagem comprovada, o tooltip
omite a linha. Não criamos ETA, duração, tentativas ou ligação falha→lote.

Consultas limitadas aos 40 dias distintos mais recentes de cada fonte; resposta
limitada a 40. Cobertura, gerações e enriquecimento respeitam `asOf`, inclusive
para dispositivo revogado. Falha de leitura não se transforma em ausência de dados.

### Dia a dia

A inspeção mostrou que o componente já percorria `cycles`; a hipótese de dependência
exclusiva do `cycle_log` não se confirmou no código-base. Foi preservado e testado
o caminho v4, com todos os resultados `a/p/r/f`, sem exigir v5.

- `cycles` v4 mantém os resultados e a ordem enviados pelo agente.
- `cycle_log` v5 só acrescenta horário/duração comprovados.
- Sem ciclos, lotes hot conhecidos (`delta`/`repair`) fornecem a atividade central;
  a faixa os identifica como **lotes recebidos**, não como ciclos medidos.
- Horário/duração de ciclo v4 permanecem explicitamente desconhecidos. Não se usa
  a posição no array para inventar horário ou associar uma falha próxima.

## Tabela e detalhes

Todos os tipos usam o mesmo formato de recebido: data **e** hora no fuso da loja.
O tipo cold usa o mês de criação da geração, como o detalhe: uma carga inicial
antiga não muda para “Histórico” apenas porque o calendário avançou. A integração
compara o tipo de cada lote listado com o respectivo detalhe, inclusive carga
inicial antiga.
A coluna Período conserva o resumo semântico somente quando fornecido; número de
linhas não vira quantidade de vendas/cancelamentos/ajustes. Metadado só com data
civil não vira intervalo horário fictício.

Cobertura de integração: hot aplicado via ledger, cold v3 aplicado, carga inicial,
recusas de dia quente/checksum, rematrícula F4, metadado nulo e coluna ausente.
Cobertura adicional: prioridade da cobertura sobre recusa, dia completo zero,
parcial, lacuna desconhecida e v5 complementando sem sobrescrever a central.

## Fidelidade D2 e agente v4

`web/e2e/device-sync-v4.spec.ts`: agente **0.4.3**, filial sintética 4, `cycles`,
histórico cold com dias de agosto, aplicação/recusa e peças com horário omitido.
Não inclui `cycle_log` nem `failures` v5. Nenhum payload ou identidade real do ERP.

Quatro cenários: **1440 / 390 px × claro / escuro**. Cada cenário verifica 40 blocos
em cada faixa, cores distintas de sucesso/falha, motivo central, ausência de
horário/duração fictícios, ausência de overflow da página e abertura de todos os
quatro tipos de detalhe, sem escrita ou rota inesperada.

Artefatos locais, fora do Git:
`D:\Dev\casa\crmf\.tools\design\fidelidade\f10d\`.

- `092-v4-{1440,390}-{light,dark}.png`: duas faixas com dados no formato v4.
- `098-v4-1440-{light,dark}.png`: painel recusado desktop.
- `106-v4-390-{light,dark}.png`: diálogo recusado celular.
- **12 comparações lado a lado**:
  `comparacao-{092,098,106}-{1440,390}-{light,dark}.png`.

As comparações usam os equivalentes responsivos aprovados: 092 ↔ 102 e
098 ↔ 106. Para 106 em desktop usa-se 098; para 098 em celular, 106. A legenda
identifica o arquivo-fonte efetivamente usado. Os PNGs D2 disponíveis são claros;
a referência original **não foi recolorida** para aparentar aprovação de uma
versão escura. As capturas da implementação mostram ambos os temas reais.

Diferenças intencionais em relação ao texto ilustrativo D2: sem ETA, sem horário
de ciclo v4, sem quantidade semântica inexistente, e sem recibo/tentativas não
comprovados. Valores, identidade e períodos são da fixture sintética, não da arte.

## Validação

Execução sequencial dos checks web, como exige o runbook:

- `python scripts/tasks.py gen`: SQL/OpenAPI regenerados; segunda execução sem
  alteração dos hashes dos arquivos gerados.
- `pnpm --dir web lint`
- `pnpm --dir web typecheck`
- `pnpm --dir web test --maxWorkers=1 --pool=threads`: **296 testes**.
- `pnpm --dir web build`
- `CI=true pnpm --dir web test:e2e`: **69 testes Chromium**, incluindo os quatro
  cenários v4 claro/escuro e os cenários v5 anteriores.
- `go test ./...`: **1537 testes / 61 pacotes**, incluindo a checagem de realm e
  métodos das 44 rotas de aplicação atuais diretamente do OpenAPI.
- `python -m unittest discover -s tests -v`: **103 testes**, 23 skips condicionais.
- `golangci-lint run --timeout 5m`.
- `bash tests/integration/sales-ingestion.sh`: **113 testes de topo**, incluindo
  processamento, recepção, arquivo bruto e administração QG.
- Suíte completa equivalente ao alvo integration: `tests/integration`,
  `internal/server/auth` e `internal/server/httpapi`, compiladas com tag integration
  e executadas em PostgreSQL/MariaDB/Mailpit descartáveis, no mesmo namespace
  **sem rede externa, portas publicadas ou volumes persistentes**: **140 testes
  de topo**, oito skips opt-in (cursor Linx/projeção nativa), incluindo os testes
  de e-mail reais contra Mailpit. Não usamos o compose persistente da máquina.

Logs locais: `D:/Dev/casa/f10d-{go,python,golint,integration,integration-full,lint,type,unit,build,e2e,v4-e2e}.log`.
Regressões CORS: `D:/Dev/casa/f10d-cors-{contract,http}-{red,green}.log`.
Proteção adicional de schema antigo: `D:/Dev/casa/f10d-diagnostic-red.log` e
`D:/Dev/casa/f10d-diagnostic-green.log`. Ferramenta de composição das comparações:
`D:/Dev/casa/f10d-compare.py`.
