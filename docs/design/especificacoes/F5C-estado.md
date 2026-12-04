# F5C — rodada final

Acabamento visual posterior: [F5C-acabamento.md](F5C-acabamento.md).

- Branch `sync/f5c-telas` baseada na main `e88ad73` (F5A/F5B/F5D); alterações locais preexistentes preservadas antes do rebase.
- Removidos contrato/tipos provisórios `device-sync`; clientes usam exclusivamente os tipos gerados de `api/app.openapi.yaml`.
- Cancelamento exige confirmação e usa DELETE da reserva; invalida as listas e retorna a «Sem dispositivo». 409 recarrega o dispositivo pareado, sem reenviar.
- Conflito usa nome/código da loja retornados pela central no erro acessível do campo; ausência de `conflict` mantém mensagem genérica.
- Nome sugerido acompanha a loja escolhida; expiração continua baseada em `pairing_expires_at`.
- Lotes mostram recebido, tipo, período, linhas e situação, sem resumo (§4). Campos desconhecidos continuam desconhecidos.
- Encontrado no stack real: overview/sync não entravam no wrapper CORS de plataforma. Corrigido com testes de rota exata/preflight, sem liberar rotas vizinhas.
- Encontrado no cancelamento real: formulário sugerido era tratado como alterado e bloqueava navegação. Sucesso remove o formulário antes de navegar; teste de regressão incluído.
- Aceite real: `crmf-dev` do repositório, API rebuild da worktree, autenticação com passkey virtual Chromium, rede provisionada pelo provisioner e cinco lojas sintéticas criadas via HTTP.
- Fluxos reais aprovados: criar/cancelar; cancelamento após pareamento retorna 409 e mostra Pareado; conflito com outra loja; revogar e substituir mantendo a filial; seleção troca o nome sugerido.
- Heartbeat v4: assinatura de pareamento + desafio/token reais e POST no handler TLS real, usando o banco/role de aplicação do stack; nenhum dispositivo/ERP real.
- Lista/detalhe conferidos contra a central: sem dispositivo, pendente, ativo, histórico revogado, telemetria v4 e ciclos. Sem mocks ou interceptação de respostas nos testes de navegador.
- Evidência local: `.tools/design/f5c/validation.log`; capturas `{list,detail,new}-{desktop,mobile}.png`, `cancel-desktop.png` (código mascarado) e `conflict-desktop.png`.
- Captura autenticada: `DEVICE_PREVIEW_ORIGIN=http://localhost:5173 DEVICE_CAPTURE_FIXTURE=<fixture público> DEVICE_AUTH_STATE=<sessão sintética privada> node web/scripts/capture-device-development.mjs`.
- Validação verde: `gen`; web `lint`, `typecheck`, `npm test -- --maxWorkers=1 --pool=threads` (39 arquivos/253 testes), `build`; backend `lint-backend`, `test-backend`, `build-backend`.
- Backend: lint 0 issues; Go aprovado; Python 90 testes/23 skips previstos. Build Dash mantém aviso conhecido de chunk >500 kB.
- Sem push, deploy externo, migração em banco real ou acesso ao ERP restaurado. Fixtures/migrações somente no stack sintético autorizado; segredo original de autenticação preservado.
