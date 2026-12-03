# F1 — fixture e captura corrigidos; integração verde 2×

## Atualização após autorização explícita do líder

O usuário autorizou exclusivamente a correção do anúncio interno de
`CaptureAuthorization`. Em `internal/server/rawreceive/window.go`, a única
mudança de produção foi acrescentar `Version: 1` ao literal existente.
Nenhuma política, migração, dependência ou interface de produção foi alterada.

Adicionado `internal/server/rawreceive/window_test.go`, com o teste unitário
`TestCaptureAuthorizationValidWindowUsesV1Policy`, para janelas `hot` e `cold`.
Ele chama a API real `CaptureAuthorization`, valida toda a autorização retornada
e usa um stub do protocolo PostgreSQL em `net.Pipe`, sem servidor externo.
Isso preserva os tipos concretos existentes, sem criar pontos de injeção em produção.
Antes da correção, ambos os casos falharam com `raw reception request invalid`;
depois, o pacote inteiro passou. O teste também passou com `-count=10`.

### Validação desta atualização

Com o mesmo PATH e a mesma cópia temporária do harness descritos abaixo:

- `go test ./internal/server/rawreceive -run '^TestCaptureAuthorizationValidWindowUsesV1Policy$' -count=1 -v`: RED antes da correção (saída 1).
- `go test ./internal/server/rawreceive -count=1 -v`: PASS depois da correção.
- `go test ./internal/server/rawreceive -run '^TestCaptureAuthorizationValidWindowUsesV1Policy$' -count=10`: PASS.
- Harness integral, **duas execuções consecutivas**, sem alterações entre elas: `archive` PASS, `processing` PASS, `reception` PASS em ambas; zero falhas, saídas 0.
- Verificado que a cópia temporária difere do script versionado somente em `image=`.
- `python scripts/tasks.py test-backend`: PASS; Go passou e Python executou 72 testes, com 23 skips previstos.
- `python scripts/tasks.py lint-backend`: duas tentativas bloqueadas por outra execução de golangci-lint no ambiente; gofmt passou.
- O linter fixado foi executado independentemente com `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run --timeout 5m --allow-parallel-runners`: somente o QF1001 já conhecido em `internal/agent/privatefs/parent_lease_windows.go:115`, fora do escopo. Nenhuma ocorrência nos arquivos desta tarefa.
- `python scripts/check_connector_sql.py`, `terraform fmt -check -recursive infra` e `git diff --check`: PASS.
- Logs externos: `capture-unit-red.log`, `capture-unit-green.log`, `capture-unit-repeat.log`, `capture-harness-1.log`, `capture-harness-2.log`, `capture-test-backend.log`, `capture-lint-backend*.log`, `capture-lint-parallel.log` e `capture-independent-checks.log`, em `/tmp/crmf-f1-wkiYlI/`.

**Resultado atual:** aceite das três suítes verdes 2× atingido. Permanece apenas
a pendência de lint Windows fora do escopo. Sem push, deploy ou acesso ao ERP.

Leituras extras desta atualização: testes e implementação vizinhos de `rawreceive`;
`deviceauth/service.go` (faixas de construção, autenticação e sessão), `deviceauth/signer.go`;
`app/device_policy.go`, `app/stores.go:100–174`; definições SQL geradas de autenticação,
plano e bloqueio da rede em `db/control`; `go.mod` e assinaturas do backend pgproto3
no módulo Go já instalado. Necessárias para testar a API real sem modificar produção
além da versão do anúncio.

---

## Histórico da parada anterior (superado pela atualização acima)

### Ramo e escopo

- Worktree: `D:\Dev\casa\crmf-f1`.
- Ramo: `sync/f1-fixture-receptor`, base `86b0ea2`.
- Código alterado somente em `internal/server/deviceauth/raw_receiver_integration_test.go`.
- Este documento é a exceção de estado exigida pelo prompt quando há parada.
- Sem push, deploy, alteração de produção/migração ou acesso ao ERP/banco local protegido.

## Feito

- Adicionado `fixture.pairBound`, reutilizando `reserveInstaller(t, f, 4)` antes de parear.
- Verificada a preservação da identidade da matrícula no pareamento.
- `rawSetup` usa esse auxiliar; ingestão e transferência já reutilizam `rawSetup` e recebem a correção sem edições adicionais.
- Mantida a janela calculada pelo relógio do PostgreSQL em `America/Sao_Paulo`.
- As oito `TestDeviceRawReceiver*`, `TestDeviceReceivedParquetProcessing` e as duas `TestDeviceDurableTransfer*` descritas na tarefa passaram após a correção.

## Bloqueio de produção: não contornar no teste

A execução integral na base mostrou **12**, não 11, testes de topo falhando.
Além dos 11 descritos, já falhava `TestDeviceRawEventsOutcomesAndNoReplay` em
`raw_events_integration_test.go:114`, com `raw reception request invalid`.
Depois da correção do fixture, somente essa falha permaneceu.

Em `internal/server/rawreceive/window.go`, `CaptureAuthorization` constrói um
`batchmeta.Announcement` sem preencher `Version` (fica zero). Em seguida chama
`policy`, que em `internal/server/rawreceive/service.go:88` retorna `ErrInvalid`
quando `a.Version != 1`, antes mesmo de verificar matrícula e janela.
O teste já fornece matrícula com origem positiva e janela obtida do PostgreSQL;
não há entrada do fixture que preencha o anúncio interno de produção.

**Ponto de parada da spec:** corrigir esse caminho exige alteração de produção.
Nenhum teste foi removido, pulado ou alterado para aceitar a falha. O líder precisa
encaminhar uma correção de produção separada e depois repetir a aceitação 2×.

## Comandos e resultados

Ambiente: Go 1.27.4, Python 3.14.2, pnpm 10.29.3 e Docker disponíveis.
Em todos os comandos Go foi usado o PATH indicado no prompt:
`export PATH="/d/Dev/casa/crmf/.tools/go/bin:$PATH"`.

Foi criada fora do repositório a cópia `/tmp/crmf-f1-wkiYlI/sales-ingestion.sh`,
com **somente** a linha `image=` trocada para
`postgres@sha256:cd0e9518bda5f2ea667ff84d22795d089720c883f288e215d97ce57437e8ef37`.
Para preservar o `cd` relativo do script sem editá-lo, a execução em Git Bash foi:

```bash
cd /d/Dev/casa/crmf-f1
GO_BIN='D:/Dev/casa/crmf/.tools/go/bin/go.exe' \
  bash -c "$(< /tmp/crmf-f1-wkiYlI/sales-ingestion.sh)" \
  "$PWD/tests/integration/sales-ingestion.sh"
```

- Base, antes da edição: `archive` PASS, `processing` PASS, `reception` FAIL, 12 testes de topo falhando; saída 1 (`baseline.log`).
- Após a edição: `archive` PASS, `processing` PASS, `reception` FAIL somente em `TestDeviceRawEventsOutcomesAndNoReplay`; saída 1 (`after-binding.log`).
- `python scripts/tasks.py lint-backend`: FAIL em código Windows não alterado, `internal/agent/privatefs/parent_lease_windows.go:115`, staticcheck QF1001 (De Morgan). gofmt passou. Não corrigido por ser produção fora de escopo.
- `python scripts/tasks.py test-backend`: primeira execução FAIL em `TestSCMStopCancelsActiveOperationalQueueRead`, `queue config not reached`, com arquivo de lease ainda aberto na limpeza. Nova execução do mesmo alvo passou integralmente: Go PASS; Python 72 testes, 23 skips previstos pelo ambiente.
- `python -m unittest discover -s tests -v`: PASS, 72 testes, 23 skips, também executado independentemente após a primeira falha Go.
- `python scripts/check_connector_sql.py`: PASS; `terraform fmt -check -recursive infra`: PASS, executados independentemente porque o alvo lint para no staticcheck.
- `git diff --check`: PASS.
- Logs completos mantidos fora do repositório em `/tmp/crmf-f1-wkiYlI/` (temporários locais, não versionados).

## Falta e riscos

- Aceite de `archive`, `processing`, `reception` verdes 2× **não atingido**: bloqueio acima reproduzido também na base.
- Lint backend permanece bloqueado pelo QF1001 fora do escopo.
- Reavaliar o teste Windows intermitente caso a falha volte; a repetição integral passou.
- Web, MSI, agentes instalados e anúncio v1 não foram alterados.

## Leituras extras do projeto

Além da lista obrigatória: `tests/integration/sales-ingestion.sh`,
`tests/integration/device-auth.sh`, `scripts/tasks.py`,
`internal/server/deviceauth/raw_events_integration_test.go` (necessário para a
falha restante), `GLOSSARY.md`, `docs/adr/0031-isolated-device-authentication.md`
e mensagens dos quatro commits anteriores (convenção de commit/atribuição).
Nenhuma varredura recursiva do repositório foi feita.
