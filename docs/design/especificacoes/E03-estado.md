# E03 — Estado da execução

## Feito

- Criado o worktree `D:\Dev\casa\crmf-e03`, ramo `sync/e03-eventos-recepcao`, a partir de `cee1340a7a4e1b7fdc25884199ed7db45437de2c`.
- Lidos os arquivos/faixas da leitura obrigatória: receptor, janela, migração 00030, configuração sqlc, exemplo de INSERT, cabeçalho do fixture de salesingest e ocorrências de erros no handler HTTP.
- Confirmados Go 1.27.4 (com o PATH indicado), pnpm 10.29.3, Docker Server 29.9.2 e Python 3.14.2.
- Nenhuma mudança funcional, migração ou teste foi criado. Nenhum banco foi alterado, nenhum ambiente real/ERP foi acessado e não houve push.

## Bloqueios e motivo da parada

A regra comum 1 do prompt determina parar e registrar quando for necessário ler além da lista. A implementação segura exige as consultas adicionais abaixo, que não foram feitas:

1. `internal/server/deviceauth/service.go`: contrato de `WithSession`, disponibilidade do principal após rollback e mecanismos de transação independente. Isso determina como registrar recusas sem mudar autenticação ou resultado.
2. `internal/rawbatch/store.go` e `internal/rawbatch/read.go`: erros tipados de hash/tamanho e suporte de plataforma. O receptor hoje converte a falha de `Put` em `ErrUncertain`; é necessário distinguir o código do evento sem modificar o contrato HTTP nem permitir novo envio.
3. `internal/server/deviceauth/raw_receiver_integration_test.go` e preparação reutilizada por ele em `internal/server/deviceauth/service_integration_test.go`: fixture real de recepção, autenticação e armazenamento. O cabeçalho autorizado de salesingest só prepara um schema analítico, não uma central autenticada com papel `crmf_core`.
4. `scripts/tasks.py`, `Makefile` e configuração do PostgreSQL descartável referenciada por eles: comandos de geração e integração, isolamento do fixture e execução dos testes no ambiente disponível.

Além disso, `make` não foi encontrado no PATH (`make --version`, `where.exe make` e busca por `mingw32-make`). Os comandos obrigatórios `make lint-backend test-backend integration` não puderam ser executados. Go, pnpm e Docker estão disponíveis; não se trata de ausência dessas ferramentas.

## Falta

- Autorizar as leituras adicionais e disponibilizar `make` (ou autorizar explicitamente os comandos equivalentes do runner).
- Implementar migração aditiva 00036, consultas sqlc e gerados.
- Implementar eventos independentes em CaptureAuthorization, Reserve, Upload, Complete e Inspect, sem tocar em policy ou no contador de taxa.
- Implementar e executar os testes unitários e de integração exigidos, incluindo permissões e falha de INSERT sem alteração do resultado HTTP.
- Executar geração, lint-backend, test-backend e integration. Nenhuma dessas validações foi executada nesta tentativa.
- Documentar a necessidade de retenção/purga futura (E18); nenhuma política de purga nesta etapa.

## Decisões necessárias do líder

- Ampliar a lista de leitura nos pontos acima; se os fixtures remeterem a outros auxiliares, delimitar também esses auxiliares.
- Resolver a disponibilidade de `make` ou aprovar o runner equivalente após inspeção autorizada.

Este registro é uma entrega de estado bloqueado, não uma implementação concluída ou validada de E03.
