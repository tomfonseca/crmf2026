# F2 — Imagens fixadas recuperáveis e pequenos reparos de base

Tarefa de manutenção, sem mudança de comportamento de produção.

## 1. Imagens fixadas por ID local
`tests/integration/sales-ingestion.sh` e `tests/integration/agent-portable.sh` usam
`image=sha256:e1e9c270…`, um **ID local** que não existe mais e não pode ser baixado. Trocar por
referência de registro recuperável, como a fixture MariaDB já faz:
`postgres@sha256:cd0e9518bda5f2ea667ff84d22795d089720c883f288e215d97ce57437e8ef37`
(postgres:16-bookworm, PostgreSQL 16.16). Usar `--pull=never` só se o script também documentar o
`docker pull` prévio; preferir permitir pull do digest. Atualizar a documentação que cita o ID.
Validar rodando os dois scripts.

## 2. Lint QF1001 no Windows
`internal/agent/privatefs/parent_lease_windows.go:115`: reescrever a condição `!(a || b || c)`
pela forma equivalente que o staticcheck pede, **sem mudar a lógica**. Conferir com
`python scripts\tasks.py lint-backend` no Windows (deve ficar verde) e `GOOS=linux`.

## 3. Teste instável do serviço do agente
`cmd/agent/TestSCMStopCancelsActiveOperationalQueueRead` (`service_fixture_windows_test.go:161`,
"queue config not reached", `lease.lock` em uso na limpeza) falhou sob carga em 3 execuções de
outras etapas. Investigar: é tempo limite curto do teste, corrida real no código ou limpeza do
arquivo travado? Corrigir no teste se for do teste; se for corrida no código de produção,
**parar e relatar** com evidência (não corrigir sem aprovação). Rodar o teste 20× isolado
(`go test ./cmd/agent -run TestSCMStopCancels -count=20`) e sob carga (junto com `./...`).

## 4. Timeouts do test-web em paralelo
`python scripts\tasks.py test-web` tem timeouts no Windows com muitos workers; com
`--maxWorkers=1` ou `VITEST_MAX_WORKERS=2` passa. Avaliar se o padrão deve limitar workers
(ex.: `maxWorkers` no `vitest.config`) ou aumentar o timeout dos testes lentos. Sem desligar teste.

## 5. Harness portátil com pacotes removidos
`tests/integration/agent-portable.sh` (linha 10) compila `./cmd/updater`, `./internal/agent/release`
e `./internal/agent/update`, que foram removidos na simplificação do instalador. Tirar da lista os
pacotes que não existem mais (conferir com `ls cmd internal/agent`), sem remover os que existem, e
atualizar o comentário da linha 14. Validar rodando o script inteiro.

## Aceite
Os dois scripts rodam do início ao fim com a imagem nova (a suíte `reception` pode manter a falha de autorização de captura até a correção da F1 entrar no `main`; registre); `lint-backend`, `test-backend` (inclusive 20× do teste do
serviço) e `test-web` verdes no Windows; nenhuma mudança de produção sem aprovação.
