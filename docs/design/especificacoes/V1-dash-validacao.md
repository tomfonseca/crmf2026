# V1 — Dash: fidelidade das superfícies existentes (entrega parcial)

Ramo `sync/v1-fidelidade`, base `4f2cad6` (V0 integrada); worktree `D:/Dev/casa/crmf-v1`. Sem push/deploy/migração/ERP.
Evidência: `.tools/design/fidelidade/dash/` neste worktree; 48 comparações lado a lado `NUMERO-{antes,depois}-{1440,390}.png`.
Cobertura: 227, 234, 235, 276, 002–004, 062, 064–066 nas duas larguras; 001 desktop e 005 mobile (mesma tela). Demais PNGs sem mobile próprio são reduzidos proporcionalmente na esquerda, não redesenhados.
Baseline de desempenho/metas/usuários precede alterações; login/conta não precisaram mudar e tiveram baseline complementar. Fixtures interceptadas, sintéticas; não há igualdade pixel a pixel nem aceite de todas as variantes.

| Tela/componente | Diferenças antes → correção | Diferenças restantes / motivo |
|---|---|---|
| 227, 234 / casca | CSS de login tornava botões azuis e exibia controles mobile no desktop → isolamento só no realm tenant; ações agrupadas, trilha Meu espaço/Análises/Administração, selo Rede/Loja e rodapé | Identidade não fornece nome/avatar; nenhuma notificação ou página nova presumida; QG conserva seu wrapper anterior |
| 227 / KPIs e leitura | CMV e Fidelidade ocupavam posições diferentes → Itens por cupom da API, Participação e Hoje na loja nas posições previstas; barras de ritmo | Hoje, comparação mensal, calendário e prioridades indisponíveis; totais da loja não são média de vendedores; valores exatos mantêm centavos |
| 227 / anual | Linha com área → barras azuis, eixos monetários, lacunas tracejadas e tabela alternativa preservando decimais | Série por ano civil, não últimos 12 meses; seletor e estatísticas existentes preservados; a fixture tem só um mês recebido, não doze meses inventados |
| 235 / metas | Seis KPIs, faixa superior azul, donut extra e onze colunas → cinco KPIs com ícones, destaque esquerdo, sem donut e sete colunas (inclui filial) | Datas arbitrárias, busca, paginação, resumo pessoal e CSV seguros preservados; API sem calendário homologado não gera ritmo/projeção/prioridades. Campos adicionais continuam no CSV |
| 276 / usuários | Cartões extensos → tabela de seis colunas, nome/e-mail juntos, selos e primeira coluna fixa no celular | Somente leitura; sem convite/filtros globais/quota/expiração presumidos. API só fornece IDs de lojas, sem último acesso; escopo/grants e paginação continuam integrais |
| 001–005 / login | Comparação feita: estrutura e estados já implementados; sem mudança funcional necessária | Capa real autorizada substitui placeholder do PNG; Inter vem da V0; enviando, credenciais inválidas e obrigatórios capturados sem credenciais reais |
| 062, 064–066 / conta | Comparação feita: abas, perfil, senha, sessões e segurança existentes preservados | Nome/e-mail/último acesso ausentes da identidade; IDs não viram nomes inventados; segurança/passkeys ainda tem partes previstas; sem habilitar funções novas |
| 287–297 / Visão geral | **Bloqueio de escopo:** `/` já redireciona para `/meu-desempenho` tanto no demo como na área autenticada | Não existe componente Visão geral nem série diária neste contrato. Requer decisão do líder para autorizar funcionalidade nova; não houve implementação/captura fictícia |
| 228–233, 236–242, 277–280, 341 / variantes e papéis | Menus continuam limitados às rotas existentes; Usuários apenas admin; sem ampliar consultas/permissões | Matriz visual completa não encerrada: falta Visão geral e a API não fornece telemetria/limites/estados para reproduzir todas as pranchas. Suíte de autorização existente preservada |

Validação final: `pnpm --dir web lint`, `typecheck`, `test --maxWorkers=1 --pool=threads` (**266/42**), `build`, `test:e2e` (**61 Chromium**) verdes; `git diff --check` verde.
Backend: `python scripts/tasks.py lint-backend` (0 issues) e `test-backend` (Go verde; Python 99, 23 skips) verdes, usando Go local em `../crmf/.tools/go/bin`; primeiro Python teve timeout transitório de Git Bash/DNS e passou na repetição integral sem alterar testes.
Regressões novas: CSS neutro/controles responsivos do Dash autenticado, tabela de usuários, ausência verdadeira, estados de login/conta e barras distinguindo zero/negativo/null; teste V0 aguarda animação antes de medir, com a mesma tolerância.
Reprodução das imagens: `CRMF_DESIGN_REFERENCES=D:/Dev/casa/crmf/docs/design/telas pnpm --dir web test:e2e dash-fidelity` (Git Bash); `CRMF_DESIGN_PHASE=antes` só sobre baseline original ou superfícies inalteradas.
Leituras extras: introdução da spec fase 1, `README.md`, runbook local, `docs/data/README.md`, relatório V0; arquivos vizinhos de Dash/auth/ui/charts, fixtures, configurações web, testes E2E e `scripts/tasks.py`; sem regras dependentes de evidência ERP nem alteração de contrato.
