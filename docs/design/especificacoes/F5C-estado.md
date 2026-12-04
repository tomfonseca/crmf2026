# F5C — implementação parcial; liberação depende do contrato final

- Lista por rede lembrada, busca/filtros/paginação, contadores, lojas sem agente e cartões no celular.
- Detalhe com estado calculado pela central, lotes, ciclos reais, hardware/spool e histórico paginado.
- Assistente: loja pesquisável, ocupadas desabilitadas, filial permanente, troca após revogação, código exato/cópia, renovação confirmada, expiração e pareamento.
- Resposta incerta bloqueia novas escritas; «Conferir agora» só consulta. Revogação exige nome exato.
- Rotas antigas redirecionadas; removidos `StoreDevices.tsx` e o painel duplicado de `Stores.tsx`.
- Lista/detalhe ativo consultam a cada 15 s; aba oculta pausa, visível retoma; revogados congelam.
- `api/device-sync.openapi.yaml` é snapshot do rascunho autorizado da F5B, com tipos gerados; unificar com `app.openapi.yaml` após a integração da F5B.
- Cliente real não tem fallback falso. Prévia `/__devices-design?screen=list|detail|new` e fixtures são exclusivas de desenvolvimento/testes; ausentes no bundle de produção.
- Validação: `python scripts/tasks.py gen`, `lint-backend` (0 issues) e `test-backend` aprovados; Python: 90 testes, 23 skips previstos.
- Web: `pnpm --dir web lint`, `typecheck`, `build` e `cd web && npm test -- --maxWorkers=1 --pool=threads`: 38 arquivos / 249 testes aprovados.
- Capturas: `.tools/design/f5c/{list,detail,new}-{desktop,mobile}.png` (fora do git); regenerar da raiz com `node web/scripts/capture-device-development.mjs`, Vite em 5193.
- Captura automatizada verifica erros de JavaScript e overflow; build do Dash conserva aviso de chunk >500 kB.
- BLOQUEADO: API não oferece cancelar a reserva pendente; revogar apenas seu código não cancela o cadastro. Estados PNG 27 não implementados.
- BLOQUEADO: 409 não identifica a loja dona da filial; há erro acessível no campo, sem nome inventado. API de lotes não fornece resumo de vendas/cancelamentos/ajustes nem timestamps de cada ciclo.
- Distribuição MSI não configurada: instrução usa instalador fornecido pela equipe, sem URL fabricada. Expiração usa o instante real da resposta, não promete 24 h contra o contrato legado de 72 h.
- Não validado contra central F5B executando; confirmar contrato final, todos os 34 estados e integração HTTP antes de aprovar a F5C como completa.
- Leituras extras: componentes/roteamento/fixtures/testes adjacentes, executor de tarefas e rascunho OpenAPI da worktree F5B; nenhum ERP, migração real, deploy ou push.
