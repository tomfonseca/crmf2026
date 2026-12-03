# Dash/API — Meu desempenho e Minhas metas

[Plano ativo](pilot-two-phases.md), [contrato backend](dash-read-api.md),
[modelo](../design/dash-data-model.md) e [ADR0021](../adr/0021-personal-dash-read-contract.md).

## Recorte implementado localmente — item 4

Os caminhos `/meu-desempenho` e `/minhas-metas`, inclusive acessos diretos, passam
pelo `AuthPortal` tenant existente. Senha, passkey, confirmação dos recovery codes,
conta própria e logout mantêm seus fluxos. Não foi alterado o administrador.

O workspace usa o cliente OpenAPI gerado para `/v1/dash/report`, com cookie,
`no-store`, cancelamento e sem retry automático. Não aceita selecionar vendedor,
rede ou schema. Confere o dono da resposta e as lojas contra a identidade atual;
401 remonta a autenticação. Filtros substituídos, troca de conta, erro de refresh,
aba oculta e saída não deixam valores antigos aparentarem resultado novo.
Cache é apenas de memória, por identidade, e é eliminado ao ocultar/desmontar;
voltar à aba exige nova verificação de identidade. Storage contém somente tema
literal e preferência da sidebar, nunca pessoa, lojas, sessão, prova ou negócio.

- Meu desempenho: filtros mês/ano/loja, KPIs derivados na API, leitura e
  indisponibilidades explícitas, série anual com tabela alternativa e Eu × Loja
  sem divulgar colegas. Nenhum mês ausente vira ponto zero.
- Minhas metas: período real, busca, estados de ciclo/meta, cartões, ritmo e
  prioridades honestamente indisponíveis sem calendário homologado; distribuição
  dos grupos recebidos/conciliados, tabela com ordenação exata, busca e paginação.
- CSV UTF-8 BOM/`;`: **todas** as linhas filtradas, não só a página, respeitando
  `export_allowed`; números decimais validados, textos protegidos de fórmulas,
  estado parcial/indisponibilidade e nenhuma projeção fictícia.
- Valores monetários não passam por soma em float nem pela escala de centavos da
  demo. Formatação/ordenação usam BigInt. Só as coordenadas dos gráficos usam
  números de visualização; tooltips/tabelas preservam strings formatadas exatas.
- Há cobertura desktop, temas e 320–360 px, skip link, drawer com foco/teclado,
  conta acessível e tabela horizontal sem alargar a página.

Média mensal, projeção/necessidade diária, fidelidade e base comparativa ainda
não homologadas permanecem **indisponíveis**, não zero. O melhor mês só considera
meses com cobertura completa. A distribuição visual usa o componente de até seis
grupos; valores negativos, grupo sem base conciliada ou quantidade maior ficam
preservados na tabela, sem um gráfico enganoso.

## Demonstração separada

O comportamento padrão é o workspace real. Para a prévia sintética, abrir outro
frontend DEV com `VITE_DASH_DEMO=true`; os testes de demo usam um servidor distinto
do real. O opt-in é condicionado a `import.meta.env.DEV`, e o módulo demo é lazy:
a build de produção não inclui seus nomes/cenários/constantes. Não publicar Vite.

A API local só pode servir leitura de tenants efetivamente provisionados e com
projeção de credenciais autorizada. Sem isso, o erro 503 é visível. Não alimentar
analytics manualmente nem copiar credenciais locais para aparentar integração.

## Evidência e limites

- Testes unitários do cliente/apresentação/workspace: decimais, zero versus
  ausência, resposta de outra identidade/loja, erro, cancelamento, troca de período,
  limpeza por ciclo de vida, filtros, paginação e CSV sem fórmula.
- Playwright/Chrome: API **interceptada e sintética**, filtros e erros, CSV completo
  e filtrado, temas/320–360 px, foco e expiração. Não é navegador autenticado
  contra produção nem prova de dados ERP.
- A integração Go exerce **HTTPS real → autenticação → manager → PostgreSQL
  restrito**, com valores negativos/exatidão e falha real de SELECT que retorna
  503. Os schemas/usuários são descartáveis; a permissão retirada para o teste é
  restaurada antes do cleanup.
- A regressão de passkey do browser continua com autenticador virtual, UV/origin/
  RP ID, códigos e ações de login/logout. Só o contrato da área protegida vazia
  e o acionamento do novo menu de conta foram ajustados, sem relaxar assertivas.
- Resultado local: **147 Vitest, 35 Playwright/Chrome**, typecheck, lint e build
  passaram; Go unitário completo e suítes de integração executadas separadamente
  também passaram, assim como Python e as auditorias Go/pnpm. Lint Go: zero issues.
- Verificação dos assets compilados confirmou ausência dos identificadores e
  conteúdo da demonstração; nenhuma imagem nova foi enviada à VPS.
- Evidências locais: `.tools/dash-live-*.log` e `.tools/dash-api-*.log`. CI remoto,
  implantação, backup/restauração e aceite público não são derivados desses logs.

São somente os dois HTMLs disponíveis, não o catálogo de 15 telas. A migração
persistente, a rede do piloto e sua entrada em produção continuam no item 5.
A coleta e a conferência real continuam nos itens 6–9.
