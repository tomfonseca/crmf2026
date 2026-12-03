# Sincronização contínua agente ↔ central — desenho (v2)

Estado: **proposta para aprovação** (2026-12-03). Nada aqui está implementado.
Substitui a v1, que assumia um lote por dia. **Requisito novo do operador:**
sincronização em períodos curtos, chegando a **30 segundos ou menos**.

Base: leitura de `internal/agent/managed`, `spool`, `transfer`, `deviceclient`,
`source` e dos documentos `agent-first-cycle`, `raw-receiver`,
`offline-sales-ingestion` e `linxbig-mapping-homologation`.

## 1. Ponto de partida (o que existe)

- Sinal de vida: `POST /v1/devices/heartbeat` a cada 60 s. Não leva vendas.
- Ciclo de vendas: um único ciclo armado à mão (`cycle-arm`), um dia, uma loja,
  fila local vazia. capture → prepare → send → process, com `.intent`/`.json`
  duráveis em cada etapa. Não repete, não agenda.
- Captura: lê o dia inteiro da loja em páginas de 200 linhas
  (`WHERE filial_id=? AND data_hora>=? AND data_hora<?`), teto de 1.000 linhas.
- Fila local: SQLite + Parquet/zstd selado (SHA-256).
- Fio: TLS 1.3, **sem keep-alive**, desafio Ed25519 + token a cada ciclo
  (2 chamadas), reserva `POST /v1/batches`, `PUT .../content` (1 B–4 MiB),
  processamento. Nenhum retry automático de escrita.
- Central: um dia civil por lote, 120 ops/min por dispositivo, 128 reservas e
  64 MiB de registro (reserva incompleta nunca expira). Não registra falhas.

## 2. Por que o requisito de 30 s muda o desenho

O modelo da v1 (reenviar o dia inteiro, trocar o dia por uma geração nova) não
serve a cada 30 s: custo no ERP, volume de bytes e janela de inconsistência
crescem com o tamanho do dia. Também não serve parar e esperar um operador a
cada incerteza, porque a cada 30 s ela acontece o tempo todo. Mudanças
obrigatórias:

1. **Delta em vez de snapshot**: cada ciclo envia só o que mudou.
2. **Upsert idempotente na central**, por chave de linha, em vez de substituir o dia.
3. **Retry automático seguro** das escritas idempotentes (hoje proibido).
4. **Caminho curto**: uma chamada para lotes pequenos, token reaproveitado.
5. **Conferência barata e contínua** (checksum por dia) no lugar da revarredura
   completa, com o snapshot por geração reservado ao reparo.
6. **Orçamentos da central** pensados para milhares de lotes por dia por loja.

## 2.1 Requisito do operador (2026-12-03): ritmo e histórico por plano

O ritmo e o histórico são atributos do plano e **já estão modelados no QG**
(tela Planos, `core.plans`): `sync_interval_seconds` (inteiro positivo),
`history_months` (inteiro positivo) e `modules` (`core`, `realtime`, `export`,
`pulse`). A assinatura pode sobrescrever intervalo, histórico, cotas e módulos
(`EffectiveLimits`, [effective-limits.md](../implementation/effective-limits.md)).
Exemplos citados pelo operador: intervalos de 1 hora, 5 minutos, 30 s e 10 s;
histórico de 6 ou 12 meses. Piloto: **3 lojas**; janela
proibida para ler o ERP: **nenhuma** (a priori).

**Este desenho não cria modelo de plano novo; consome o existente.** O que falta
ligar (a própria documentação lista como pendente: "not yet wired into ...
retention, historical date clamping or agent configuration"):

| Lacuna hoje | O que a sincronização exige |
|---|---|
| Intervalo do plano não chega ao agente | política efetiva (`EffectiveLimits`) entregue ao agente no heartbeat/capture-authorization; o agente nunca decide o ritmo |
| `sync_interval_seconds` só exige `> 0` | piso de 10 s e teto validados na API de planos e no banco; **intervalo ≤ 30 s só com o módulo `realtime`** (regra aprovada), checada na API de planos, nos overrides da assinatura e na central |
| `history_months` não limita nada | a central **recusa** lotes e dias fora do histórico efetivo e o backfill respeita a profundidade |
| Teto de histórico inexistente | **decisão aprovada: histórico máximo de 12 meses.** "Todo o histórico" = 12 meses; sem valor ilimitado e sem sentinela. Validar `history_months` entre 1 e 12 na API, no banco e nos overrides |
| Retenção (apagar além do histórico) inexistente | decidir se reduzir de plano oculta, mantém ou apaga o já recebido (F0) |
| Módulo `realtime` existe mas não é usado na ingestão | passa a condicionar o intervalo ≤ 30 s (aprovado) |
| Subscription reassignment e elegibilidade pendentes | mudança de plano troca a política em até um ciclo e dispara o backfill do trecho que faltou |

Consequências:
- Capacidade da central dimensionada pelo plano mais exigente (10 s) vezes o número
  de lojas nele.
- Mudar de plano nunca apaga dado recebido sem decisão explícita de retenção.
- Volume e custo da consulta: medidos na base ERP de laboratório com
  `scripts/medir_volume_erp.ps1` (saída em `E:\crmf\medicoes`, fora do repositório).

## 3. Meta de latência (a confirmar na F0)

Duas medidas, que o operador precisa dizer qual quer:
- **Intervalo de ciclo**: configurável por loja, piso de 10 s, padrão 30 s.
- **Frescor ponta a ponta** (venda gravada no ERP → visível no QG/Dash):
  meta p95 ≤ 45 s com ciclo de 30 s; ≤ 15 s com ciclo de 10 s.

Orçamento por ciclo: probe no ERP < 1 s, selagem local < 0,5 s, uma chamada
HTTPS < 1 s, processamento na central < 1 s; o resto é espera até o próximo ciclo.

## 4. Arquitetura-alvo

```
Agente (loja)                                   Central
─────────────                                   ───────
tick a cada T (10–60 s, política da central)
 1. probe leve no ERP: MAX(movment_id) e contagem
    das linhas desde a marca-d'água (índice filial_id)
 2. nada novo? → não cria lote; heartbeat leva a marca-d'água
    (prova de frescor, sem custo de fila)
 3. algo novo? → lê o delta (com sobreposição de segurança),
    sela um mini-lote Parquet (KBs)
 4. POST /v1/batches/inline  (corpo + hash + Idempotency-Key)  ─►  reserva+grava+processa
    em UMA transação; resposta com recibo                          upsert por (loja, movment_id)
 5. grava recibo e avança a marca-d'água só com recibo positivo      + hash de versão da linha
 6. conferência periódica: checksum do dia (contagem, soma,    ─►  compara com o dia na central;
    hash agregado de estados) → se divergir, pede reparo              divergiu → reparo direcionado
```

A central continua comandando por política: intervalo, janelas de reparo,
backfill. O agente executa e comprova. Conferência e reparo reaproveitam o
caminho de 3 chamadas (lotes grandes, geração completa).

## 5. Pontos técnicos críticos

**Detectar mudança no ERP.** A homologação já registrou que a PK não é tempo de
alteração e que `data_hora` é o instante da venda, não da edição. Logo:
- *Inserções novas*: seguir `movment_id` por loja. A **chave primária real é
  `(filial_id, movment_id)`** (medição de 2026-12-03), então
  `filial_id=? AND movment_id>?` é um range direto na PK. Atenção: a medição
  mostrou IDs que **não são densos nem comparáveis entre lojas** (seção 5-B); usar
  `MAX(movment_id)` como marca-d'água pode pular linhas. Em validação.
- *IDs fora de ordem*: transações concorrentes podem gravar um ID menor depois
  de um maior. Mitigação: reler uma sobreposição (ex.: últimos K IDs ou últimos
  N minutos por `data_hora`) a cada ciclo; o upsert idempotente absorve a repetição.
- *Alterações* (cancelado/apagado/valor mudou em linha antiga): não aparecem no
  delta por ID. Cobertas pela conferência por checksum e por reparo direcionado
  (seção 6, F6). Latência de correção: minutos, não segundos — a decidir.
- *Alternativa de tempo real puro*: ler o binlog do MariaDB (CDC). Exige
  configuração no ERP do cliente; **fica como opção a avaliar, não é premissa**.

**Idempotência.** Chave natural da linha: `(filial_id, movment_id)`. Cada linha
carrega um hash de versão dos campos relevantes. A central faz upsert: mesma
versão = no-op; versão nova = atualiza e registra a mudança. Repetir um lote,
por retry ou por sobreposição, nunca duplica.

**Retry seguro.** O `POST` com a mesma `Idempotency-Key` e o `PUT`/corpo com o
mesmo hash são idempotentes por desenho. Passam a ser repetidos automaticamente
com backoff exponencial e teto, e cada tentativa fica em `raw_attempts`. A regra
"nunca reenviar sozinho" deixa de valer para esses dois casos e permanece para
qualquer estado em que a identidade do lote não possa ser provada. Exige ADR.

**Autenticação e conexão.** Cachear o token até perto de expirar (hoje são 2
chamadas por ciclo). Avaliar keep-alive TLS (hoje desligado de propósito). Sem
isso, 30 s com handshake completo ainda funciona, mas desperdiça tempo.

**Ordem e atraso acumulado.** Um ciclo por loja por vez (single-flight). Se o
envio demorar mais que T, o próximo tick espera, não empilha. Depois de uma
queda longa, o agente drena o atraso em partes maiores, do mais antigo ao mais
novo, para preservar a marca-d'água contígua; o frescor aparece como "atrasado".

**Orçamento do dispositivo.** Hoje 120 ops/min. Um ciclo com token em cache e
caminho inline usa 1 chamada (2 com heartbeat): ~4 ops/min a cada 30 s e ~12 a
cada 10 s. Folga ampla. O limite de 128 reservas e 64 MiB de registro **não
serve** para milhares de lotes por dia e precisa de compactação e retenção.

## 5-A. Detecção de alteração no mesmo tempo do ciclo (impacto da decisão)

Com ciclo de 10 s e correção no mesmo prazo, o delta por `movment_id` não basta:
um cancelamento muda uma linha antiga, sem ID novo. Há três caminhos, que o
operador precisa escolher com base em medição (F0):

1. **Log binário do MariaDB (CDC).** O agente lê o fluxo de alterações da tabela
   `movment` e envia exatamente as linhas inseridas, alteradas ou apagadas, em
   ordem, sem consultar a tabela a cada ciclo. Menor carga e menor latência;
   cobre exclusão física. Exige que o ERP do cliente tenha `log_bin` ligado com
   formato ROW e um usuário com privilégios de replicação. **Muda a configuração
   do ERP do cliente**, o que o projeto vinha evitando (leitura estritamente
   somente-SELECT). Precisa de autorização do operador e do cliente.
2. **Releitura do dia corrente com hash agregado.** A cada ciclo, calcular um
   checksum das linhas do dia (ou de blocos de IDs) e reler só o bloco que mudou.
   Só consultas SELECT, nenhum acesso especial. O custo cresce com o tamanho do
   dia e com a frequência; para ciclos de 10 s em lojas grandes pode pesar.
3. **Coluna de alteração do ERP.** Se `movment` tiver um carimbo de alteração
   confiável e indexado, basta `WHERE alterado_em > ?`. A homologação diz que a
   existência de `dtalteracao` não prova índice nem valor não nulo; **a medição
   vai verificar se a coluna existe em `movment` e se serve**.

Resultado da medição (2026-12-03): opção 3 inexistente; **opção 2 aprovada para o
piloto** (≈45 ms por loja por ciclo); opção 1 só para clientes futuros muito
maiores. Ver 5-B e 5-C.

## 5-B. Medições na base de laboratório (2026-12-03)

Medido numa cópia local do ERP de uma loja piloto (MariaDB 10.4.34). Os números
detalhados ficam **fora do repositório** (evidência de ERP real, ver AGENTS.md);
aqui só as conclusões que orientam o desenho.

| Achado | Consequência |
|---|---|
| Volume típico de dezenas a poucas centenas de linhas por hora por loja; dia inteiro na casa de poucos milhares | a cada ciclo de 10–30 s chegam 0 a poucas dezenas de linhas: mini-lotes minúsculos |
| Picos históricos muito maiores, de cargas em massa antigas | dimensionam o backfill (partes de até 5 mil linhas), não o ciclo |
| Cancelamento é frequente | precisa ser detectado a cada ciclo |
| **Não há coluna de alteração** em `movment` | detecção de mudança por checksum (5-A, opção 2) |
| Log binário desligado na cópia | CDC exigiria configurar o ERP do cliente |
| Leitura incremental e probe pela PK `(filial_id, movment_id)`: dezenas de ms (EXPLAIN `range` na PK) | custo no ERP desprezível por ciclo; com o índice `filial_id` fica uma ordem de grandeza mais caro |
| Checksum do dia corrente e dos 7 anteriores: dezenas de ms; dos 12 meses: alguns segundos | D0 a cada ciclo; 12 meses fora do ciclo |
| IDs crescem em ordem por loja, mas **algumas lojas mudaram de sequência de ID** recentemente, e há retrocessos de ID em relação à hora | `MAX(movment_id)` é só atalho; a correção vem do checksum |

## 5-C. Algoritmo de ciclo definido pelas medições

Para ciclos de 10 a 30 s, o ERP gasta cerca de 0,1 s por loja por ciclo. Como não há
coluna de alteração e a sequência de IDs pode mudar, **a correção vem do checksum, e
o ID é só atalho**:

1. **Atalho por ID**: `MAX(movment_id)` pela PK (≈35 ms). Se subiu, ler o intervalo
   novo com **sobreposição** (últimos K IDs; PK, ≈35 ms) e enviar o delta.
2. **Checksum de D0 em cada ciclo** (contagem, soma e hash agregado dos estados,
   ≈45 ms). Igual ao último enviado e confirmado = nada a fazer.
3. **Se divergir**, calcular o checksum por **bloco de hora** de D0 e reenviar só os
   blocos que mudaram (no pior caso, uma hora de um dia de ≤ 2.200 linhas). Isso
   cobre cancelamento, alteração, linha atrasada, ID fora de ordem e a mudança de
   sequência, sem depender do ID.
4. **D-1…D-7** a cada minuto (mesmo método); **12 meses** por dia de hora em hora
   (1–4 s de leitura, fora do ciclo); histórico além disso só no backfill.
5. A central aplica por upsert idempotente (F2) e confirma por recibo; a marca-d'água
   só avança com recibo positivo.

Consequência: **o log binário não é necessário no piloto**. Fica como opção futura
para clientes maiores. A causa da mudança de sequência de ID em algumas lojas é
desconhecida (atualização do ERP? migração?) e deve ser confirmada com o operador;
o desenho tolera, mas um alerta de "salto de ID" será gerado.

## 6. Fases

### F0 — Decisões e medições (sem código de produção)
- Confirmar se a autorização de captura está ligada na VPS e por qual flag.
- Medir na base nativa (3,9 M linhas): EXPLAIN e tempo da consulta incremental
  `filial_id=? AND movment_id>?`, do probe e do checksum do dia.
- Medir tamanho real de um mini-lote Parquet (10, 100, 1.000 linhas).
- Fixar números em ADR: intervalo padrão/piso, meta de frescor, sobreposição,
  retry, política de correção.
- Aceite: ADR assinada e relatório de medição no repositório.

### F1 — Falhas e tentativas visíveis
- Migração (manual, autorizada): `core.raw_attempts` (lote/requisição, dispositivo,
  etapa, resultado, código curto, instante, duração). Sem payload.
- Receptor registra reserva, upload, processamento e recusas.
- Agente leva o último erro e a marca-d'água no heartbeat.
- API HQ e QG: estados `Falhou`, `Atrasado`, `Parado`; frescor por loja.
- Aceite: hash divergente e janela inválida aparecem no QG como "Falhou".

### F2 — Modelo delta na central
- Contrato v2 do anúncio: `mode` (`delta` | `snapshot`), `watermark_from`,
  `watermark_to`, `row_hash` por linha no Parquet.
- Tabela de fatos por `(loja, movment_id)` com hash de versão e `updated_at`;
  histórico mínimo das mudanças.
- Processador idempotente (upsert). Compatível com v1 (snapshot de um dia).
- Aceite: replay do mesmo lote 10×, lotes sobrepostos e fora de ordem produzem o
  mesmo estado final; testes de propriedade.

### F3 — Caminho curto e retry
- `POST /v1/batches/inline` (corpo ≤ 256 KiB, hash e Idempotency-Key no cabeçalho),
  uma transação: reserva + conteúdo + processamento + recibo.
- Cache de token; avaliar keep-alive; retry automático com backoff para os dois
  casos idempotentes.
- Reservas órfãs do caminho longo passam a expirar (TTL).
- Aceite: queda de rede no meio do envio, 100×, nunca duplica nem perde linha.

### F4 — Captura incremental no agente
- Marca-d'água persistida por loja no estado local, avançada só com recibo positivo.
- Probe leve; sem mudança = sem lote. Leitura do delta com sobreposição.
- Single-flight por loja; adaptação de intervalo (mais lento quando ocioso,
  piso respeitado).
- Substitui `cycle-arm` como caminho principal (que vira modo de diagnóstico).
- Aceite: serviço ligado 1 h no laboratório com inserções simuladas no MariaDB
  nativo; todas chegam à central; sem lote vazio.

### F5 — Política por plano e comandos vindos da central
- Ligar `EffectiveLimits` (plano + overrides da assinatura) à entrega ao agente:
  intervalo efetivo, profundidade de histórico e módulos, por tenant/loja.
- Piso de 10 s e teto validados na API de planos e no banco; validação de
  history_months entre 1 e 12; auditoria já existente (`hq.plan_*`) cobre a mudança.
- Intervalo por loja, janela de reparo e backfill entregues por política.
- Heartbeat sobe de 60 s para o mesmo intervalo (ou menos) e a resposta pode
  carregar "sincronizar agora".
- Aceite: mudar o intervalo no QG muda o ritmo do agente em até um ciclo.

### F6 — Conferência e reparo
- Checksum do dia por loja (contagem, soma de valores, hash agregado dos estados):
  hoje a cada 1–2 min, D-1…D-7 a cada hora, D-8…D-31 diário.
- Divergência → reparo direcionado do dia (snapshot em geração completa, troca
  atômica na central, geração anterior retida por N dias).
- Exclusão física só é aplicada por geração completa e verificada (ausência nunca
  apaga).
- Aceite: alterar, cancelar e apagar linhas no ERP de teste; a central converge
  dentro do prazo definido na F0, sem nunca expor geração incompleta.

### F7 — Histórico (backfill)
- Profundidade vem do plano: 6 ou 12 meses (máximo do sistema: 12 meses). O backfill
  tem teto fixo e finito.
- Faixa separada, prioridade baixa; hot sempre vence.
- Do mais recente ao mais antigo, K dias por hora por loja, pausa automática
  quando a latência do ERP sobe.
- Marcador por loja: "histórico completo desde AAAA-MM-DD".
- Aceite: janeiro–dezembro de uma loja de laboratório bate mês a mês com SQL
  independente.

### F8 — Cadastros
- Snapshots paginados por PK (produtos, grupos, vendedores, produto→grupo),
  versionados por hash; diários mais disparo manual. Não depende de `dtalteracao`.
- Aceite: Dash mostra nomes reais; renomear no ERP aparece no snapshot seguinte.

### F9 — Capacidade da central
- Compactar mini-lotes brutos em Parquet diário (rotina noturna) e definir
  retenção; remover o teto de 128 reservas/64 MiB para o novo regime.
- Revisar limites por dispositivo e por tenant; pool de conexões do PostgreSQL;
  índices dos fatos.
- Atualização incremental dos agregados lidos pelo Dash (sem recalcular o dia).
- Aceite: simulação de N lojas × ciclo de 30 s, mais backfill, com p95 de
  processamento < 1 s e sem fila crescente.

### F10 — Frescor no QG e no Dash
- QG: frescor por loja ("há 12 s"), atraso, tendência, alerta de loja muda.
- Dash: atualização automática a cada 15–30 s (polling ou SSE) sobre os agregados
  incrementais.
- Aceite: venda inserida no ERP de teste aparece na tela dentro da meta da F0.

### F11 — Aceite final
- Teste de duração 24 h simulado e 7 dias na rede piloto.
- Caos: cortar a rede, matar o serviço, reiniciar a máquina e o MariaDB, relógio
  adiantado, disco cheio. Nenhuma duplicata, nenhuma perda, recuperação sozinha.
- Conferência contínua contra SQL do ERP em amostra: zero divergência.

## 7. Ordem e dependências

F0 → F1 → F2 → F3 → F4 → F5 → F6 → (F7 ∥ F8) → F9 → F10 → F11.
F2 e F3 antes de F4: o agente só pode ficar contínuo depois que a central aguenta
repetição e o retry é seguro. F9 deve começar em paralelo com F4, porque o
volume de lotes cresce já no primeiro dia ligado.

## 8. Mudanças por componente

| Componente | Mudanças |
|---|---|
| Agente | probe e captura incremental; marca-d'água; single-flight; token em cache; retry; frescor no heartbeat |
| Fila local | mini-lotes pequenos, limpeza após recibo; teto de disco |
| Contrato (OpenAPI ingest) | anúncio v2, endpoint inline, política e comandos no heartbeat |
| Central | upsert por linha, hash de versão, TTL de reserva, `raw_attempts`, compactação |
| Banco (tenant) | fatos por `(loja, movment_id)`, dimensões, gerações de reparo, agregados incrementais |
| HQ API / QG | frescor, Falhou/Atrasado/Parado, progresso do histórico, política por loja |
| Dash | atualização automática, histórico, nomes reais |

## 9. Riscos

- **Carga no ERP**: uma consulta a cada 10–30 s por loja. Depende do EXPLAIN real;
  se o índice não servir, a frequência cai ou o CDC entra como alternativa.
- **Correções lentas**: o delta por ID não vê alterações em linhas antigas; o
  prazo depende da frequência do checksum (F6).
- **Alteração concorrente no ERP**: leitura READ COMMITTED não é snapshot;
  sobreposição e checksum compensam, mas não eliminam.
- **Volume de lotes**: milhares por dia por loja; sem a F9 o armazenamento e o
  registro estouram.
- **Relaxar "nunca reenviar"**: é uma decisão de segurança; exige ADR e testes de caos.
- **Compatibilidade**: agentes antigos falam v1; a central aceita v1 e v2.

## 10. Perguntas para o operador

Respondidas em 2026-12-03: número de lojas piloto (3), janela proibida (nenhuma
a priori), histórico (definido por plano), intervalo (definido por plano).

Decididas em 2026-12-03 (segunda rodada): intervalo ≤ 30 s restrito ao módulo
`realtime`; histórico máximo de 12 meses (sem "ilimitado").

Decididas em 2026-12-03 (terceira rodada):
- O "30 s" é o **intervalo do ciclo** (não o atraso ponta a ponta). O frescor ponta
  a ponta será medido e publicado, mas o compromisso contratual é o ciclo.
- **Cancelamento e alteração devem aparecer no mesmo tempo do ciclo do plano.**
  Isso derruba a ideia de "correção em minutos por checksum" para os planos curtos:
  a mudança em linha antiga precisa ser detectada em cada ciclo. Ver seção 5-A.
- Repetição automática de escritas idempotentes: **autorizada** (exige ADR e testes
  de caos na F3).

Decididas em 2026-12-03 (quarta rodada):
- Causa da mudança de sequência de `movment_id` em algumas lojas: **desconhecida**
  (o operador não tem o histórico do ERP). O desenho não depende dela: checksum
  garante a correção, e o salto de ID gera alerta.
- Ao reduzir de plano ou passar dos 12 meses, o histórico já recebido é **mantido**
  (não é ocultado nem apagado). O plano limita só o que a central aceita e o que o
  backfill busca dali em diante; a retenção não apaga dados.

Ainda abertas: nenhuma bloqueando o início da implementação.
