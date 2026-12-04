# F5C — regressão dos testes de navegador

- Base `main` `09b5a97`; ramo `sync/f5c-e2e`, sem alterações no produto/API.
- Reproduzidas as cinco falhas anteriores: chamadas novas não declaradas e expectativas da UI antiga.
- Fixtures HTTP tipadas e fechadas em `web/e2e/device-fixture.ts`: tenants, overview, loja, enrollments, DELETE, histórico e sync; método/origem/parâmetros/payload/CSRF conferidos. OPTIONS só para métodos/rotas declarados.
- Cadastro 1440/360 px: Lista por rede → combobox → passos 1/2/3 → código misto copiado integralmente → cancelar via DELETE → loja sem dispositivo → novo cadastro → pareamento aprendido por polling → primeiro lote → Detalhe.
- Consulta 1440/360 px: suporte sem escritas, navegação móvel pelo nome, falha 503 distinta de vazio, recuperação e persistência da rede.
- Layout: sem sessão, oito rotas novas/antigas aceitam exclusivamente GET `/v1/hq/me` e mostram login, nunca dados/comandos. Com sessão, três URLs antigas redirecionam às telas reais, sem escritas.
- Relógio de teste fixo; nenhum sleep para pareamento, nenhum endpoint desconhecido ignorado/encaminhado à central.
- `pnpm --dir web test:e2e` completo, projeto Chromium, 24 arquivos:

```text
49 passed (2.1m)
```

- Também verdes: lint, typecheck, checagem TypeScript adicional dos E2E alterados, Vitest (40 arquivos/258 testes) e build. Aviso conhecido de chunk Dash >500 kB mantido.
- Primeira tentativa concorrente de Vitest teve timeout de inicialização de worker; execução isolada completa passou, sem mudar timeouts/configuração para encobrir a falha.
- Logs/capturas locais: `.tools/e2e-full.log`, `.tools/web-*.log` e `web/test-results/` na worktree.
- `AGENTS.md` aponta para a validação; `docs/runbooks/local-development.md` registra `test:e2e` completo como obrigatório em qualquer mudança QG/Dash. Sem push/deploy nem acesso a dados reais.
