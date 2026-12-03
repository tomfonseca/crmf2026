# E13 — Agente usa o intervalo do plano (até 10 s)

## Objetivo
O serviço do agente passa a seguir o **intervalo efetivo** que a central entrega (E02) em vez do
intervalo fixo gravado na instalação, e aceita intervalos de **10 s** em diante.

## Estado atual
- `internal/agent/managed/state.go:113` recusa `IntervalSeconds < 60` no perfil de instalação.
- `cmd/agent/service_windows.go:119` cria um `time.Ticker` fixo com `store.Config().IntervalSeconds`.
- `cmd/agent/setup.go:264` grava `IntervalSeconds` a partir do perfil (`HotInterval`).
- A E02 já entrega `hot_interval_seconds` (efetivo do plano) na config/heartbeat, com a negociação
  `X-CRMF-Config-Capabilities: effective-policy-v1` que o cliente atualizado já envia.

## Fora de escopo
Ciclo contínuo de vendas (E12), envio (E09), servidor.

## Base e leitura (≈ 1.000 linhas)
Base `1ac83a7`. `cmd/agent/service_windows.go`, `service_cycles.go`, `setup.go` (trecho do perfil),
`internal/agent/managed/state.go`, `operational.go`, `work.go`, `internal/shared/agentcontrol/protocol.go`,
`cmd/agent/service_fixture_windows_test.go` (padrão de teste do serviço).

## Mudanças
1. Mínimo do perfil local: 60 → **10** s (máximo 86400 mantido). Perfis antigos continuam válidos.
2. O laço da fila usa o intervalo **efetivo**: o último `hot_interval_seconds` válido recebido no
   heartbeat/config; até receber o primeiro, usa o do perfil. Valor nulo/inválido mantém o atual.
3. Troca de intervalo vale em até um ciclo (reset do ticker), sem perder um tick em andamento e sem
   dois ciclos simultâneos (single-flight).
4. Piso de segurança local de 10 s mesmo se a central mandar menos; teto 86400.
5. O heartbeat continua no intervalo que a central manda (`heartbeat_interval_seconds`, hoje 60).

## Testes
Unitários do seletor de intervalo (perfil → efetivo, nulo, abaixo de 10, acima do teto, mudança);
teste do serviço (padrão da fixture Windows) mostrando que a mudança de intervalo vinda da config
altera o ritmo em até um ciclo e que não há ciclos sobrepostos. Rode no Windows:
`python scripts\tasks.py lint-backend test-backend` e `go test ./cmd/agent -count=5`.

## Aceite
Tudo verde no Windows e com `GOOS=linux`; perfis instalados continuam aceitos; nenhuma mudança de
servidor.
