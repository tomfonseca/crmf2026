# V2 — QG: registro de comparação

Base: `4f2cad6` (V0 integrada); ramo `sync/v2-fidelidade`.
Evidência local: `D:/Dev/casa/crmf/.tools/design/fidelidade/qg/`.
Capturas Playwright `before/`, `after/`; pares `comparacoes-before/` e
`comparacoes-after/`, sempre 1440 e 390 px. PNGs originais preservados.
Quando não existe prancheta mobile, o lado esquerdo é a referência desktop
escalada e explicitamente identificada, não uma referência mobile inventada.

## Diferenças antes da edição

| Tela/referência | Diferenças observadas |
|---|---|
| Painel 142 | Trilha azul inadequada; subtítulo genérico; KPIs ausentes em travessão grande; tabelas com borda dupla; saúde e alertas sem composição do protótipo. |
| Redes 187 | Composição próxima; contagens/assinatura/data ausentes; paginação adicional necessária ao contrato. |
| Rede 164/166 | Composição próxima; campos indisponíveis corretamente indicados; ações de assinatura sem serviço. |
| Nova rede 179 | Campos adicionais de CNPJ e identificador conforme contrato; formulário vazio em vez de preenchido no protótipo. |
| Preparação 183 | Composição próxima; convites previstos, não concluídos artificialmente. |
| Ação 174 | Ação indisponível na API: botão desabilitado, sem diálogo operacional. |
| Lojas 132 | Composição próxima; colunas operacionais sem dados; campos do controle não comprovam saúde. |
| Loja 121 | Dados/Agente e tabela presentes; telemetria e lotes indisponíveis; link de dispositivo plural. |
| Formulário loja 127 | Composição próxima; CNPJ obrigatório do contrato; estado inicial vazio. |
| Planos 158 | Composição próxima; assinaturas ausentes; valores monetários sintéticos válidos em vez de `[preço]`. |
| Formulário plano 152 | Composição próxima; unidade selecionável preserva contrato; módulos operacionais não inventados. |
| Excluir/Conflito 149/148 | Exclusão existente; conflito precisa ser capturado com resposta 409 sintética, não simulado por CSS. |
| Dispositivos 105 | D1 já implementado; preservar contadores, estados e permissões; conferir números e fonte. |
| Dispositivo 079 | Cabeçalho mistura selos com título; inventário expandido alonga tela; rótulos de máquina fortes e cabeçalho de tabela sem maiúsculas. |
| Novo dispositivo 092 | D1 já implementado; primeira etapa e busca funcionais; sem alterar pareamento. |
| Envios/Lote 116/138 | Composição próxima; filtros empilhados no desktop; frescor adicional previsto em E04. |
| Usuários 193 | Só título e faixa; faltam tabela e ação indisponível identificada. |
| Auditoria/Evento 072/077 | Só título/faixa; rota do evento não é distinguida; faltam filtros, tabela e cartões de detalhe. |
| Login 006–009 | Layout compartilhado já próximo; conferir validação e tema, sem alterar fluxo de autenticação. |
| Conta 067–071 | Perfil empilhado com fundos de campo em vez de pares rótulo/valor compactos; tabela de sessões sem cabeçalho do catálogo. Captura autenticada confirma senha/sessões integradas e passkeys ainda indisponíveis. |

## Limites de escopo
Não criar endpoints, dados de produção, convites, cobrança ou comandos operacionais.
Referências de dispositivos conferidas também com `.tools/design/d1_1/` (D1).
Leituras adicionais: componentes/testes CSS/TSX de QG e auth, fixtures E2E,
runbook local, relatório V0 e `scripts/tasks.py`, necessárias à validação segura.

## Correções e diferenças restantes

| Tela | Resultado / diferença restante e motivo |
|---|---|
| Casca (todas) | Notificações sem herdar margem/borda de details de autenticação; ícones alinhados ao cabeçalho. Nome/avatar genérico e ausência de contador de notificações preservados: API não fornece esses dados. |
| Painel 142 | Mesma hierarquia de cartões, rótulos, alertas, cinco categorias de saúde e tabela; números alinhados e cabeçalhos em maiúsculas. Em produção, KPIs em `Indisponível` a 20 px, sem barra nem faturamento inventado: inexiste API do Painel. Prévia DEV compartilha a apresentação com dados de exemplo equivalentes. |
| Redes 187 | Grade, filtros e tabela preservados. Assinatura, contagens e data continuam ausentes: contrato não os fornece. Paginação adicional preservada para não ocultar resultados. |
| Rede 164/166 | Abas, cartões e tabelas preservados. Não se presume assinatura a partir de status administrativo; ajustes e cobrança continuam indisponíveis por falta de API. |
| Nova rede 179 | Formulário funcional preservado; CNPJ e identificador seguem contrato vigente, não exemplo fictício da prancheta. Estado inicial vazio é intencional. |
| Preparação 183 | Etapas e estado confirmado preservados. Etapa de convite não aparece concluída: serviço ainda não implementado. |
| Ação 174 | Nenhuma suspensão/reativação/cancelamento artificial. Captura mostra ação indisponível na Rede, em vez de diálogo com comando sem serviço. |
| Lojas 132 | Tabela e filtros preservados. Saúde/último envio continuam ausentes: configuração da loja não comprova integração. |
| Loja 121 | Cartões e tabela preservados. Agente/lotes permanecem sem dados na API da loja; não combinar endpoints para inventar evidência de saúde. |
| Formulário loja 127 | Grade e estados funcionais preservados. CNPJ obrigatório e campos extras seguem contrato; não removidos para caber na prancheta. |
| Planos 158 | Tabela, filtros, ações e mobile preservados. Preço sintético válido em reais, não `[preço]`; contagem de assinaturas indisponível. |
| Formulário plano 152 | Grade e validações preservadas. Seletor de unidade mantém intervalo válido conforme contrato. |
| Excluir/Conflito 149/148 | Diálogos/faixas funcionais preservados; conflito capturado com PUT sintético respondendo 409. Autor/revisão atual não são inventados: resposta não os fornece. |
| Dispositivos 105 | D1 preservada, incluindo rede, contadores e estados. Contatos e contagens do adaptador DEV são exemplos identificados pela rota isolada. |
| Dispositivo 079 | Selos e contexto separados do título; resumo de máquina compacto com inventário completo expansível; cabeçalho da tabela e rótulos corrigidos. Horários absolutos e GiB preservam os valores reais do contrato, em vez de tempos relativos/unidades arredondadas fictícias. Tipo do banco e histórico continuam ausentes se a API não informa. |
| Novo dispositivo 092 | Assistente D1 e busca reais preservados; sem alterar código, renovação ou confirmação de pareamento. |
| Envios/Lote 116/138 | Filtros do desktop em linha, cores informativas e estados de frescor no escuro corrigidos. Cartões de frescor E04 e tentativas são dados existentes e permanecem; não eliminados por não constarem da prancheta antiga. |
| Usuários 193 | Tabela e aviso de separação de clientes presentes; convite indisponível para admin e ausente para suporte. Sem usuários/convites fictícios: não há API da equipe da plataforma. |
| Auditoria/Evento 072/077 | Filtros e tabela, cartões de detalhe e retorno à lista presentes. Nenhum evento, exportação ou detalhe técnico inventado: API de consulta ainda inexistente. |
| Login 006–009 | Layout e validações existentes preservados; estados de envio/credenciais capturados com adaptador DEV; login e obrigatórios também capturados pelo fluxo real com HTTP sintético. |
| Conta 067–071 | CSS exclusivo do QG aproxima perfil compacto e cabeçalhos de tabela; dados indisponíveis continuam explícitos. Sessões/senha são funcionais; colunas extras de expiração/UUID permanecem por serem dados reais. Não identificar navegador sem dado na API, nem simular gerenciamento de passkeys. 068 é a variante visual de realm cliente, não mudança de realm autenticado. |

## Evidência e validação
- 64 pares por rodada (32 telas/estados × 2 larguras), antes e depois; imagens fora do git.
- Baseline capturada da revisão imutável `4f2cad6` na porta 5377; implementação na 5277.
- Comparações incluem rotas autenticadas com modelo HTTP fechado e sem chamadas inesperadas;
  dispositivos usam adaptador DEV da apresentação real, sem comandos reais.
- Sem prancheta móvel própria, referência desktop escalada fica identificada no comparativo.
- `pnpm --dir web lint`, `typecheck`, `test --maxWorkers=1 --pool=threads`, `build`: verdes; 41 arquivos / 265 testes.
- E2E completo Chromium: **57/57 verdes**, incluindo as novas verificações de fidelidade,
  quatro faixas responsivas, ausência de dados fictícios, permissões, perfil e notificações.
- Comando: `pnpm --dir web test:e2e --config <evidência>/e2e-isolated/playwright.config.ts`.
  Portas 5175/5177/5178 já usadas pelo trabalho paralelo: cópias temporárias de TODOS os
  specs/fixtures alteram somente essas portas para 5275/5277/5278 e resolvem imports para
  os arquivos originais deste worktree. Nenhuma asserção foi removida ou relaxada.
  Script reproduzível: `<evidência>/run-e2e.py`; log: `<evidência>/e2e.log`.
- `python scripts/tasks.py lint-backend` e `python scripts/tasks.py test-backend` (Go local no PATH): verdes;
  lint Go sem problemas, `go test ./...` verde; Python 99 testes, 23 skips condicionais de infraestrutura.
- Nenhuma migração, deploy, acesso ao ERP ou push. V1 e arquivos locais do usuário preservados.
