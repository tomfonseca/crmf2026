# F10A+B — agente e central

## Implementado
- Ramo `sync/f10-falhas`, worktree `D:/Dev/casa/crmf-f10`, rebase sobre a
  `main` **`2a20b45`**, após `git fetch` e `git rebase main`. A correção F9
  `a12a9d8` foi preservada no rebase como `8abd1e4`.
- R1 (período da loja/coverage) e F10 preservadas no OpenAPI. O único conflito
  ocorreu em `appcontract/generated.go`; resolvido por `python scripts/tasks.py gen`,
  sem edição manual dos gerados Go/TS. Nova geração não produz diferenças.
- Conferido com `git ls-tree -r --name-only main migrations`: nenhuma `00042`
  na main. Neste ramo há somente `migrations/control/00042_device_failure_observations.sql`.
- Falhas persistidas (até cinco, recentes primeiro), ciclos com horário/duração/resultado
  alinhados a `cycles`, e dias cold com estado/linhas/horário. Somente vocabulário
  fechado da F9; sem mensagens de erro, caminhos, credenciais ou valores do ERP.
- Heartbeat v5: `sync` até 3072 bytes, mensagem até 8192. As janelas detalhadas
  preservam as amostras mais recentes que cabem, até 40 ciclos e 40 dias; não há
  promessa de transportar 40+40 objetos simultaneamente em 3 KiB. Redução mantém
  `cycle_log` e `cycles` alinhados, sem descartar os escalares de frescor.
- Negociação usa `X-CRMF-Heartbeat-Capabilities: heartbeat-sync-v5`, separado da
  lista legada. Só esse opt-in faz a central anunciar v5 na resposta autenticada.
  Isso evita que parsers antigos descartem inclusive a capacidade cold ao ver
  um token novo. Agente novo com central antiga usa v4; v1–v4 continuam aceitos.
- Inventário continua limitado a 4 KiB; a mensagem v5 respeita também seu teto total.
- Falhas de heartbeat e anteriores ao Runner são best-effort no spool existente;
  a indisponibilidade do próprio spool pode impedir seu registro. Nenhuma consulta
  nova ao ERP é feita para produzir telemetria.
- `GET /v1/hq/stores/{id}/devices/{device_id}/sync` expõe os detalhes novos.
- `GET /v1/hq/stores/{id}/devices/{device_id}/batches/{batch_id}` retorna metadados,
  propósito conhecido, dia/janela, geração/partes, linhas, recepção, aplicação e
  eventos em ordem cronológica. Aplicação hot exige ledger analítico; recibo bruto
  não vira aplicação. Propósito legado desconhecido é omitido.
- Eventos e aplicação cold têm escopo de geração, explicitado por `scope` nos
  eventos. Até 200 eventos recentes, com `events_truncated` explícito. Recepção
  por parte antiga sem timestamp é omitida, não retroativamente inventada.
- Migração aditiva control **00042** amplia a observação e registra timestamps
  por parte cold futura. OpenAPI Go/TS e sqlc regenerados. Sem mudança de tela (§3).

## Validação local após o rebase
- `python scripts/tasks.py gen lint-backend test-backend build-backend` (alvos
  executados individualmente): passaram; geração determinística verificada.
- `GOARCH=386 go test -p 1 ./...`: **1489 passaram**, 61 pacotes, na validação
  anterior ao rebase; não repetido nesta rodada. O MSI x86 foi recompilado.
- Harness `sales-ingestion.sh` repetido após o rebase: passou, inclusive PostgreSQL
  descartável, migração, isolamento por vínculo, recusa, ledger, limite/ordem dos
  eventos, v5 persistido/exposto, negociação e parsers instalados. O harness
  `agent-portable.sh` havia passado antes do rebase; não repetido nesta rodada.
- `python scripts/tasks.py integration`: passou novamente após o rebase.
- Etapas do job integration do CI executadas localmente: integração, `mail-dev`,
  três testes de captura/auth Mailpit, round-trip HTTPS e Trivy 0.76.2 da imagem
  `crmf-mailpit:local` (nenhum HIGH/CRITICAL corrigível). Nenhum CI remoto disparado.
- Frontend: lint, typecheck, Vitest **266**, build e Chromium completo **63** passaram
  sequencialmente; só clientes gerados foram alterados em `web/`.
- Na validação anterior, uma compilação portable concorrente com 386/frontend
  falhou ao iniciar `asm` (0xc0000142); a repetição sequencial completa passou.
- Autoteste SCM amd64/386 continua pendente: a execução anterior foi bloqueada
  por terminal sem elevação administrativa. Não foi repetido neste rebase e não
  houve solicitação de elevação/senha nem substituição de token. Comandos abaixo.
- MSI **0.4.3** x64/x86 regenerados do ramo rebaseado por
  `python scripts/tasks.py installer`, em `dist/`. Versão conferida pela API MSI
  somente leitura. Não assinados, não instalados. SHA256 atuais:
  - x64: `4779d456b53570d994a23d101cb74f006b258d52be989a7d1da2f78daca3c71d`
  - x86: `0b526287c864728119e00df80515e0be95e02bfc0e6ac5861a596864d2453913`
- Logs desta rodada: `.tools/f10/rebase-*.log` (ignorados pelo Git).

## Autoteste SCM — execução pelo dono

Executar o bloco abaixo em **PowerShell como Administrador**, na máquina Windows
com a worktree e o Go local disponíveis. Não instalar os MSIs para este teste.
Os testes usam o serviço de fixture `CRMFAgentTest`, não o serviço instalado
`CRMFAgent`; rodar as arquiteturas sequencialmente. O bloco executa ambas mesmo
se a primeira falhar, informa falha no final e restaura o ambiente do processo.
Não foi solicitado acesso elevado nem senha ao dono durante esta entrega.

```powershell
Set-Location 'D:\Dev\casa\crmf-f10'
$names = 'Path', 'GOOS', 'GOARCH', 'CGO_ENABLED', 'CRMF_SERVICE_INTEGRATION'
$previous = @{}
foreach ($name in $names) {
    $previous[$name] = [Environment]::GetEnvironmentVariable($name, 'Process')
}
try {
    $env:Path = "$PWD\.tools\go\bin;$env:Path"
    $env:GOOS = 'windows'
    $env:CGO_ENABLED = '0'
    $env:CRMF_SERVICE_INTEGRATION = '1'

    $env:GOARCH = 'amd64'
    & .\.tools\go\bin\go.exe test ./internal/agent/privatefs/servicetest -run '^TestVirtualServicePrivateFiles$' -count=1 -v
    $amd64Exit = $LASTEXITCODE

    $env:GOARCH = '386'
    & .\.tools\go\bin\go.exe test ./internal/agent/privatefs/servicetest -run '^TestVirtualServicePrivateFiles$' -count=1 -v
    $x86Exit = $LASTEXITCODE

    if ($amd64Exit -ne 0 -or $x86Exit -ne 0) {
        throw "Autoteste SCM falhou: amd64=$amd64Exit; 386=$x86Exit"
    }
}
finally {
    foreach ($name in $names) {
        [Environment]::SetEnvironmentVariable($name, $previous[$name], 'Process')
    }
}
```

## Limites e leituras auxiliares
- Sem deploy, push, migração em ambiente real ou acesso ao ERP restaurado.
- Leituras extras necessárias: agentcontrol/deviceclient, spool/history/deltasync/
  managed, serviço/runlog, app/httpapi/deviceauth, queries/ledger/migrações e testes
  vizinhos; scripts de geração/instalador/harnesses, CI e runbook local.
- Evidências de execução em `.tools/f10/` (ignoradas pelo Git). Falta exclusivamente
  executar e aprovar o autoteste SCM em terminal Windows elevado para aceite integral.

## Exemplo do campo sync v5
```json
{"interval_seconds":30,"mode":"blocked","cycles":"f","failures":[{"at":"2026-12-04T12:00:00Z","track":"cold","stage":"cold_send","reason":"http_429","day":"2026-12-02"}],"cycle_log":[{"at":"2026-12-04T12:00:00Z","ms":120,"result":"f"}],"history_days":[{"day":"2026-12-02","result":"failed","rows":0,"at":"2026-12-04T12:00:00Z"}]}
```
