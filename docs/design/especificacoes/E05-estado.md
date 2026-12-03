# E05 — Implementada; ressalvas na validação Windows

## Feito

- Worktree `D:\Dev\casa\crmf-e05`, ramo `sync/e05-anuncio-v2`, base `cee1340a7a4e1b7fdc25884199ed7db45437de2c`.
- `Announcement` ganhou campos de valor, preservando comparabilidade com `==`; `MarshalJSON` mantém os nove campos v1 na ordem original e emite os doze campos v2, inclusive zeros.
- `Decode` exige os campos exatos de cada versão e valida snapshot/delta, marcas int64 e todas as restrições anteriores; limites v1 não mudaram.
- Apenas `policy` foi alterada no receptor: versões diferentes de 1 retornam `rawreceive.ErrInvalid`, antes do acesso ao banco, com o comentário solicitado.
- Acrescentados testes de JSON canônico, igualdade por valor, campos obrigatórios/nulos/duplicados, limites, versões, marcas, contrato embarcado e rejeição de v2 pelo receptor. O fuzz existente só ganhou seeds; sua comparação não mudou.
- OpenAPI atualizado; somente os gerados de ingestão Go e TypeScript foram alterados.
- Sem alteração do agente, SQL, migração, ERP, deploy ou push.

## Validação

Comandos executados no worktree, com o Go indicado no PATH:

- `pnpm --dir web install --frozen-lockfile`: passou, sem alteração do lockfile.
- `python scripts/tasks.py gen`: passou após instalar as dependências web; a primeira tentativa aguardou compilação das ferramentas e a seguinte encontrou `node_modules` ausente.
- `go test ./internal/batchmeta ./internal/server/rawreceive`: passou.
- `go test ./internal/batchmeta -run '^$' -fuzz '^FuzzAnnouncementRoundTrip$' -fuzztime=15s -parallel=2`: passou.
- `python scripts/tasks.py test-backend`: passou na repetição isolada; inclui todos os pacotes Go e 72 testes Python, com 23 skips previstos. A execução inicial concorrente falhou; não houve correção de código entre as execuções.
- `python scripts/tasks.py lint-backend` nativo: falha em `QF1001` de `internal/agent/privatefs/parent_lease_windows.go:115`, arquivo não alterado nesta etapa.
- `.tools/bin/golangci-lint-v2.15.0.exe run --timeout 5m --new-from-rev=cee1340`: zero ocorrências novas no Windows.
- `GOOS=linux python scripts/tasks.py lint-backend`: passou, incluindo privacidade e formatação Terraform. Foi necessário instalar o binário nativo do linter no cache `.tools/bin` do próprio worktree; `GOOS=linux` com `go run` tenta executar um binário Linux no Windows.
- `python scripts/tasks.py lint-web`: passou, incluindo typecheck.
- `python scripts/tasks.py test-web`: falhou por timeouts/interações assíncronas em execuções paralelas. `pnpm --dir web test --maxWorkers=1`: 35 arquivos e 192 testes passaram.
- `git diff --check`: passou. Estabilidade dos gerados verificada por nova geração e comparação com o conteúdo commitado.

## Leituras extras autorizadas

- `internal/server/rawreceive/service.go:1–85`: imports, declaração de `ErrInvalid` e contexto anterior a `policy`; busca de referências a `policy`/`ErrInvalid` no pacote, sem leitura integral do restante do receptor.
- Listagem de `internal/server/rawreceive`: não havia testes no pacote; criado `service_test.go`, sem necessidade de ler testes existentes.
- `scripts/tasks.py:1–155`: execução e geração dos alvos, incluindo as dependências de ferramentas. Nenhum alvo de ambiente/deploy foi invocado.
- `api/ingest.codegen.yaml`: identificação do gerado Go de ingestão.
- `api/ingest.openapi.yaml:701–717`: final de `BatchAnnouncement` e ponto de inserção das propriedades.
- `web/package.json:1–100` (arquivo completo, menor que a faixa): confirmar que `test` executa `vitest run` antes da repetição com um worker.
- Diff dos arquivos alterados e saídas locais de testes para conferência; nenhuma evidência real de ERP lida.
- O prompt atualizado foi relido na pasta original, sem modificar aquela árvore.

## Falta / decisões do líder

- Nenhuma implementação funcional pendente em E05.
- O aceite de lint nativo Windows continua dependente do tratamento separado do `QF1001` preexistente; não foi feita alteração fora de escopo no agente.
- Avaliar separadamente a instabilidade temporal da suíte web paralela neste ambiente. Nenhuma configuração ou teste web foi modificado para contornar falhas.
- Persistência e recepção de v2 continuam fora desta etapa; o receptor permanece restrito a v1.
