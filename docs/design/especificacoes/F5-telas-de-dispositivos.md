# F5 — Telas de Dispositivos do QG (fluxo unificado + estado da sincronização)

Referência visual aprovada: protótipos D1 revisão 1 (PNGs `crmf-pngs-dispositivos-d1_1`,
34 telas; Q20 Lista, Q21 Detalhe, Q18 Cadastro). Conteúdo e estados: `prompts/P-D1-telas-dispositivos.md`
+ `prompts/P-D1-revisao-1.md`. Depende da **F4** (troca de dispositivo na mesma filial).

## Divisão
| Tarefa | Onde | Depende de | Paralelo com |
|---|---|---|---|
| F5A | agente: telemetria de sincronização no heartbeat (v4) | contrato §1 | F5B |
| F5B | central: aceitar heartbeat v4 + API de resumo (§2) | contrato §1, F4 | F5A |
| F5C | QG: telas novas (§3) | contrato §2 (pode começar com dados falsos) | F5A, F5B |

## §1 Contrato — heartbeat v4 (agente → central)
O heartbeat **v3 já existe** (`internal/shared/agentcontrol/protocol.go`: v3 = telemetria com
`inventory`). Portanto: `schema_version: 4` = tudo da **v3** (inclusive `inventory`, obrigatório)
**mais** o objeto `sync`, dentro da telemetria (≤ 1 KiB serializado; o total segue
≤ 4096 bytes). Sem valores do ERP, sem SQL, sem caminhos, sem mensagens de erro livres.
```json
"sync": {
  "interval_seconds": 30,              // intervalo efetivo em uso (E13)
  "mode": "delta",                     // delta | initial | repair | idle | blocked
  "last_cycle_at": "RFC3339",          // fim do último ciclo
  "last_cycle_ms": 1200,
  "next_cycle_at": "RFC3339",
  "data_through": "RFC3339",           // instante da LEITURA do ERP cuja parte delta foi toda aceita (ver nota)
  "hour_check": {"state": "ok", "hour": "RFC3339"},   // ok | repairing | pending; hour = início da hora
  "history": {"months_target": 12, "months_done": 7, "percent": 62},  // percent 0..100
  "cycles": "aaapaaaa…",              // últimos ≤40 ciclos, mais antigo primeiro:
                                       // a=sem novidades p=lote aplicado r=reparo/retomada/orçamento f=falhou
  "spool_volume": "D:",               // unidade do spool (casa com inventory.volumes)
  "erp_last_read_at": "RFC3339"
}
```
- **Valor desconhecido = campo omitido** (nunca `null`, nunca valor inventado). Sempre presentes:
  `interval_seconds`, `mode` e `cycles` (pode ser `""` antes do 1º ciclo). Os demais só aparecem
  quando existem de verdade: `data_through` após o primeiro delta integralmente lido e aceito, inclusive vazio; `erp_last_read_at` só
  após a 1ª leitura; `last_cycle_at`/`last_cycle_ms`/`next_cycle_at` só após o 1º ciclo;
  `hour_check` só após a 1ª conferência; `spool_volume` só se a unidade for conhecida.
- **`history` só é enviado quando existir processamento de histórico (backfill, etapa E16).** Até
  lá o agente **omite** `history` (não manda 0), e `mode: "initial"` não é usado. Quando existir:
  `months_target` = meses do plano; `months_done` = meses **completos** já cobertos (inteiro);
  `percent` = piso(100 × horas do período histórico já cobertas ÷ horas totais do período). Por
  isso 7 meses completos podem dar 62%.
- Campos desconhecidos são recusados (padrão do projeto: `exact`). v1/v2/v3 continuam válidas e
  inalteradas; `sync` só é aceito em v4 (e obrigatório nela).
- **`data_through` é frescor, não horário de venda.** É o instante em que o agente leu o ERP no
  último ciclo cuja parte delta (IDs novos) foi lida integralmente e aceita pela central,
  inclusive delta vazio. Reparo pode continuar pendente: o ciclo permanece `r`, com modo
  `repair`, mas isso não impede o avanço do frescor. Retomada seguida de nova leitura delta
  completa também pode avançar. Falha, lote pendente ou orçamento insuficiente para o próprio
  delta não avançam. O instante é o da leitura delta, não de envio, venda ou reparo posterior.
  Assim uma loja sem vendas de madrugada continua "em dia"; `sync_state` da central não muda.
- **Negociado**: a central anuncia `heartbeat-sync-v4` no cabeçalho de **resposta**
  `X-CRMF-Config-Capabilities` das chamadas autenticadas de configuração e heartbeat (lista
  separada por vírgula, junto das capacidades já existentes). O cabeçalho de requisição do agente
  não muda. Sem o anúncio, o agente continua em v3.
- Agente antigo continua mandando 1/2/3; a central mostra "—" onde faltar.

## §2 API de resumo (central → QG), só sessão de plataforma
1. `GET /v1/hq/devices/overview?tenant_id=…&q=…&status=…&cursor=…` — **uma linha por loja**
   da rede (com ou sem dispositivo), ordenada por gravidade e depois nome; até 50 por página;
   mais `counters` da rede inteira (independem do filtro).
   - linha: loja (id, código, nome), `source_store`, dispositivo atual (id, nome, situação
     `active|pending|none`, versão do agente, SO, `last_contact_at`), `revoked_count`,
     `sync_state` (§2.3), `data_age_seconds`, `interval_seconds` (do plano), `realtime`
     (bool), `history_percent`, `inspection_count`, `pairing_expires_at`.
   - `counters`: `ok, late, no_contact, pending, inspection` e totais por filtro
     (`all, attention, pending, revoked`).
   - `status` ∈ `all|attention|pending|revoked`; `q` busca código/nome da loja, filial e nome do
     dispositivo.
2. `GET /v1/hq/stores/{id}/devices/{device_id}/sync` — o bloco Sincronização do Detalhe: os
   campos de §1 (última telemetria v4), mais plano (`plan_name`, `realtime`), `inspection_count`
   e os **últimos 10 lotes** (recebido, tipo `delta|repair|initial|history`, período, resumo
   `new_sales/cancellations/adjusted`, linhas, situação `applied|inspection|rejected`). Funciona
   para revogado (dados congelados, `revoked_at`).
3. `sync_state` (calculado na central, regra única para Lista e Detalhe):
   - `none` sem dispositivo ativo; `pending` aguardando pareamento;
   - `no_contact` heartbeat > max(5 min, 3× intervalo);
   - `inspection` existe lote em inspeção;
   - `late` `data_age` > 2× intervalo (mín. 60 s);
   - `initial` `history` presente com `percent` < 100 (sem `history`, nunca entra aqui);
   - `ok` caso contrário. Prioridade nessa ordem.
   - `data_age` = agora − `data_through` (v4) ou, sem ele, agora − último lote aplicado; sem
     nenhum dos dois, desconhecido (não vira `late`; a tela mostra "—").
   - Campo ausente na telemetria → ausente na API; o QG mostra "—" ou "Não informado".
4. Histórico da loja: `GET /v1/hq/stores/{id}/devices` passa a incluir os revogados com
   `revoked_at` e o nome (já existe parcialmente; completar).
5. Desempenho: `overview` de uma rede com 300 lojas < 300 ms no harness; sem N+1.

## §3 QG
- Rotas: `/devices` (Lista, com seletor de rede lembrado), `/devices/{store}/{device}` (Detalhe),
  `/devices/new` e `/devices/new?replace={device}` (Cadastro/Troca). Links antigos (Plano ›
  Dispositivos, Loja › Dispositivos da loja) redirecionam.
- Remover `StoreDevices.tsx` e o painel duplicado; `DeviceSetupPanel` vira o assistente.
- Atualização automática a cada 15 s (Lista e Detalhe ativo), pausada com a aba oculta.
- Todos os estados dos PNGs, incluindo celular; perfil só consulta sem ações.
- Código de pareamento: 8 caracteres, sem alterar caixa; agrupamento 4+4 só visual; copiar
  sem espaço.

## §4 Decisões após a primeira rodada (04/12)
- **Resumo dos lotes** (`new_sales/cancellations/adjusted`): não existe dado que o comprove.
  Fica fora: a tabela mostra tipo, período, linhas e situação. Sem inventar.
- **Validade do código**: usar sempre `pairing_expires_at` da resposta (hoje 72 h), nunca "24 h"
  fixo.
- **`data_through`** = frescor da leitura (§1), não horário da última venda.
- **F5D (central)**: (a) `DELETE /v1/hq/stores/{id}/enrollments/{device_id}` cancela um cadastro
  **pendente** (status `cancelled`, código revogado, auditoria; idempotente; 409 se já pareado;
  libera a loja para novo cadastro, mantendo o vínculo da filial); (b) o 409 de filial de outra
  loja devolve `conflict: {reason: "source_store_taken", store_id, store_code, store_name}` — só
  nesse caso, e só para sessão de plataforma.
