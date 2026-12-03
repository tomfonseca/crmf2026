# E05 — Estado: interrompida antes da implementação

## Feito

- Criado o worktree `D:\Dev\casa\crmf-e05`, ramo `sync/e05-anuncio-v2`, a partir de `cee1340a7a4e1b7fdc25884199ed7db45437de2c`.
- Lidos `announcement.go`, `announcement_test.go`, `contract_test.go` (118 linhas), as faixas autorizadas do OpenAPI e somente a função `policy` do receptor.
- A busca autorizada por `canonical`/`Marshal` em `internal/agent/spool/transfer.go` não encontrou correspondências nessa base; o restante do agente não foi lido.
- Confirmada a disponibilidade de Go (com o PATH indicado), pnpm, Python e Docker; o daemon Docker respondeu a `docker version`.
- Nenhuma implementação, contrato, gerado ou teste alterado. Nenhum acesso ao ERP, migração, deploy ou push.

## Falta

- Implementar o despacho e a validação v1/v2, preservando o JSON canônico v1.
- Restringir `policy` a v1 usando o erro existente e adicionar teste de rejeição de v2 no receptor.
- Acrescentar os casos da tabela, a cobertura de contrato v2 e preservar o teste de round-trip.
- Atualizar o OpenAPI e regenerar somente os artefatos do contrato de ingestão.
- Executar `make lint-backend test-backend`, a geração e a verificação de estabilidade dos gerados.

## Bloqueios / autorização necessária

A execução foi interrompida conforme a regra comum 1: antes de ler arquivos ou faixas fora da lista obrigatória, parar e registrar o motivo.

1. Autorizar a leitura das declarações de erros/imports do receptor (faixa anterior a `policy` em `internal/server/rawreceive/service.go`) e dos testes pertinentes em `internal/server/rawreceive/*_test.go`. A faixa autorizada não contém a declaração do erro de anúncio inválido nem exemplos de teste. Isso é necessário para reutilizar o erro correto e testar o comportamento exigido sem inspecionar o restante do receptor.
2. Autorizar a leitura do `Makefile`, dos trechos relevantes de `scripts/tasks.py` e das configurações de geração do contrato de ingestão. `make` não foi encontrado no PATH nem por `where.exe`; é necessário identificar o caminho suportado para executar os comandos obrigatórios e regenerar os artefatos corretos. Nenhum teste ou gerador foi executado.
3. Resolver a incompatibilidade entre acrescentar ponteiros ao contrato e a regra de não alterar testes existentes: `FuzzAnnouncementRoundTrip` compara `a != b`. Para um v2 aceito, duas decodificações alocam ponteiros distintos e essa comparação falha mesmo com valores iguais. É necessária autorização para substituir apenas essa comparação por igualdade de conteúdo, além de acrescentar seeds/casos v2.

Não houve leitura adicional de código fora da lista. Não há entrega funcional nem aceite de testes nesta interrupção.
