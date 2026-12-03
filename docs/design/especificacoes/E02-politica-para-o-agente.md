# E02 — Política efetiva entregue ao agente

## Objetivo
O agente passa a receber da central, a cada sinal de vida, a **política efetiva** do plano:
intervalo (já existe como `hot_interval_seconds`), **início do histórico** e se o tempo real está
habilitado. E o instalador/perfil passa a aceitar intervalo a partir de **10 s**.

## Estado atual
- `internal/server/deviceauth/operational.go` monta `agentcontrol.Config` com
  `HotInterval = app.DeviceConfiguredInterval(...)` (plano + overrides; nulo se não há plano),
  `HeartbeatInterval: 60`, `Commands: []`, e `Version = Digest()`.
- `api/ingest.openapi.yaml`: config com `hot_interval_seconds` (nullable, ≥ 1) e
  `heartbeat_interval_seconds` enum `[60]`; perfil de instalação com `hot_interval_seconds`
  **mínimo 60** (linha ≈ 372).
- E01 já impõe 10–86400 s, histórico 1–12 meses e `realtime` para ≤ 30 s em `calculateLimits`.

## Fora de escopo
Agente consumir os novos campos e baixar o seu mínimo de 60 s (E13); recusar lotes fora do
histórico (E07); comandos.

## Leitura (≈ 900 linhas)
`internal/server/deviceauth/operational.go`, `internal/shared/agentcontrol/*.go` (sem testes,
depois os testes de `Config`), `internal/server/app/device_policy.go`, `limits.go`,
`api/ingest.openapi.yaml` (schemas de config e perfil, `grep -n`),
`internal/server/deviceauth/install_preflight.go` (uso do intervalo no perfil),
`internal/server/deviceauth/operational_integration_test.go` (setup).

## Mudanças
1. `app.DevicePolicy(ctx, tx, tenant) (*DevicePolicy, error)` substitui o uso de
   `DeviceConfiguredInterval` no fluxo operacional: `IntervalSeconds int`, `HistoryFrom string`
   (data civil `AAAA-MM-DD` = hoje no fuso `America/Sao_Paulo` pelo relógio do PostgreSQL menos
   `history_months`, primeiro dia do mês resultante), `Realtime bool`. Sem plano → `nil` (como hoje).
   `DeviceConfiguredInterval` continua existindo para quem já usa.
2. `agentcontrol.Config`: campos novos **opcionais** `history_from` e `realtime`, entram no
   `Digest()`; `Valid()` aceita config sem eles (agentes antigos não quebram). Nada de novo campo
   obrigatório.
3. OpenAPI: config ganha `history_from` (date, nullable) e `realtime` (boolean, nullable);
   perfil de instalação `hot_interval_seconds` mínimo **10**. Regenerar com `gen` e commitar só os
   gerados de ingestão.
4. `operational.go` preenche os campos novos.

## Testes
Unitários de `HistoryFrom` (virada de ano, 12 meses, 1 mês, fuso); `Config.Valid`/`Digest` com e
sem os campos; integração (fixture de `operational_integration_test.go`, rodando pelo harness da
regra 9): plano de 6 e 12 meses, com e sem `realtime`, mudança de plano muda o digest.

## Aceite
`gen`, `lint-backend`, `test-backend` verdes; integração pelo harness (falhas preexistentes da
suíte `reception` podem aparecer até a F1; as **suas** precisam passar); agente atual continua
validando a config nova (teste com o decodificador do agente).
