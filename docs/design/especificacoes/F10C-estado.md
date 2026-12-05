# F10C — QG: falhas e detalhe do lote

- Base original: `2495d7e` (F10AB); ramo `sync/f10c-qg` rebaseado sobre `a8cfa78` (main), worktree própria; sem push.
- `DeviceSyncTracks`: duas faixas, legenda única, dicas por mouse/foco/toque, resumo do histórico e compatibilidade com telemetria legada.
- `DeviceBatchPanel`: painel lateral desktop / diálogo de tela cheia mobile, Escape, foco restaurado, carregamento, erros e nova consulta.
- Cliente tipado: detalhe restrito a loja/dispositivo/lote, sessão, abort/timeout, limites e validação da resposta.
- Motivos/etapas traduzidos por tabela fixa; código desconhecido não vira texto livre na tela.
- Limite do contrato: falhas não têm `batch_id`; clique na falha mostra telemetria, sem inferir vínculo com lote. A tabela abre o lote real.
- Partes mostram somente `part`/`parts` e geração recebidos; não se inventa progresso/estado de outras partes nem etapas locais do ERP.
- Sem ETA ou tentativas não comprovadas; resumo semântico mostrado somente quando `summary` traz contagens válidas, nunca inferido de linhas.
- Revisão D2 098/106: cabeçalho compacto, X à esquerda no mobile, ícones, alerta com destaque, motivo chave/valor, divisórias, orientação e eventos em uma linha hora/status; campos ausentes somem.
- Tabela: incremental/reparo com hora de recebimento; histórico com data. Período horário só com timestamps reais: o contrato atual fornece datas e não autoriza fabricar horas.
- Campos operacionais anteriores preservados em seção expansível; hardware e origem permanecem abaixo da sincronização.
- Evidência local: `D:/Dev/casa/crmf/.tools/design/fidelidade/f10c/`, capturas 1440/390 e `comparacao-092` até `comparacao-107` lado a lado com D2; fora do Git.
- Comparação visual: faixas/cores, barra, legenda e formatos de painel conferidos; não é equivalência pixel a pixel (dados sintéticos e limitações acima).
- Web após rebase: `pnpm --dir web lint`, `typecheck`, `test --maxWorkers=1 --pool=threads`, `build`, `test:e2e` — aprovados; 289 testes e 65 E2E Chromium. `CI=true pnpm --dir web exec playwright test devices.spec.ts --repeat-each=20`: 40/40 (1440 e 360). 16 comparações visuais da revisão preservadas.
- Busca: o ramo condicional de erro desmontava também os filtros. Controles agora independem do resultado/refetch; regressão reproduzida na versão anterior e corrigida, com identidade DOM/foco/valor preservados durante erro, polling e recuperação, sem mostrar resultados obsoletos.
- Backend: `python scripts/tasks.py lint-backend` e `test-backend` aprovados na entrega inicial; revisão restrita à web, sem alteração backend/OpenAPI/SQL.
- Leituras extras: componentes/clientes/testes/CSS vizinhos, tipos gerados, contrato de telemetria/spool/recepção e consulta SQL de eventos para distinguir eventos do lote e da geração.
- Sem ERP real, migração, deploy ou push.
