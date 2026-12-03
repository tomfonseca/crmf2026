# Usuários da rede

**Estado de produção do piloto, 27/11/2026, 12:27 UTC:** rede/tenant e três lojas
preparados; **administrador da rede** foi o perfil autorizado pelo operador.
A [admissão assistida do primeiro administrador](first-network-admin.md) já está
publicada com control 00024, em rotas próprias do QG/aceite, sem provedor de e-mail,
adoção de conta ou reuso do bootstrap platform. **Às 12:56 UTC**, após confirmação
humana, cadastro/ativação foram conferidos: um grant network_admin, quota 1/15,
três lojas, prova consumida e emissão/aceite auditados. **Às 13:48 UTC**, o operador
confirmou login/abertura das duas telas e a conferência encontrou um auth.login e
uma sessão tenant válida. Item 5 aceito para acesso/navegação com ausência verdadeira,
não para dados ERP. Nome/e-mail/prova somente nos canais privados apropriados.
A sessão platform não é sessão de cliente; network_admin não é vendedor ERP.
A criação de convites gerais descrita **abaixo permanece DEV-only**, sem entrega/
consumidor de uso geral. Não ativar DEV/Mailpit em produção nem usar SQL para
cadastrar identidades/grants. [Estado atual](pilot-dash-first-tenant.md).

## Unidade 52 — Listagem autorizada

`GET /v1/users?after=<uuid>` lista até 100 identidades da rede do administrador
atualmente autenticado. O tenant vem exclusivamente do dono do cookie do realm
`tenant`; a rota não aceita seletor de rede. A listagem inclui identidades
convidadas, ativas e desativadas com seus grants da rede, ordenadas por UUID
crescente, e usa `next_cursor` quando há outra página.

Somente `network_admin` pode enumerar a lista. `store_manager` e `employee` são
recusados. Cookies QG, inclusive se renomeados, não autorizam essa rota.
A identidade, a sessão, o estado da rede e o MFA exigido são revalidados na mesma
transação; revogação por mudança de grants tem efeito imediato.

A projeção contém ID, nome, e-mail, status, criação e grants. Não contém hash de
senha, sessões, tokens, passkeys, códigos de recuperação ou dados de bloqueio.
A resposta é `no-store`, com origens exatas. Query duplicada/desconhecida,
cursor vazio/nulo/não canônico, bearer, corpo GET e compressão são recusados.
Auth desabilitada ou backend sem esse módulo preservam 404.

## Evidência local

- Testes Go dos módulos auth e HTTP.
- `TestNetworkUsersHTTPSIsolationAndLiveAuthorization`: Postgres real e HTTPS,
  duas redes, 102 identidades, páginas 100+2, múltiplos grants sem duplicação,
  campos privados ausentes, contratos inválidos e revogação ao vivo.
- `TestNetworkUsersSuspensionAndPlatformRealm`: rede suspensa e ambos os papéis
  QG com passkey virtual real, incluindo tentativa de renomear cookie de realm.
- `TestNetworkUsersOptionalBackendAndExactOrigin`: 404 opt-in, CORS e no-store.
- Contratos Go/TypeScript regenerados; typecheck e golangci-lint locais aprovados.

Não é entrega da tela de usuários (item 238), da aba QG (252), da admissão
global por assinatura/plano ou de aceite público. Os testes usam exclusivamente
identidades sintéticas descartáveis. O operador existente, sua custódia e o ERP
restaurado não são fixtures.

## Consulta no Dash — recorte funcional somente leitura

Direção produto-primeiro do [plano ativo](pilot-two-phases.md): `/usuarios` no
workspace autenticado do Dash liga o cliente gerado a `GET /v1/users`. Menu e
busca aparecem apenas ao network_admin tenant; URL direta sem papel recebe
mensagem de acesso negado e não consulta usuários nem dados analíticos. O backend
continua sendo a autoridade/revalidando sessão, rede e grants a cada página.

Recorte: nome/e-mail/situação e permissões cadastradas, até100usuários por página,
próxima/primeira página e atualização explícita. A lista não depende de vendas,
CMV, metas, conexão ERP ou vínculo de vendedor; mostra ID técnico da loja quando
o contrato não fornece nome, sem inventar rótulo ou consultar relatório pessoal.
Administrador não vira vendedor. Reutiliza shell/cards/temas existentes; não é
homologação do layout final/todos os requisitos de gestão do item238.

Cliente valida formato/ordem/limite/cursor e projeção de resposta antes de expor,
com cookies/no-store/deadline12s, cancelamento e sem tenant selector/bearer/retry
automático. Resposta503/404/403/402/malformada não vira lista vazia; refresh/página
falha não exibe usuários anteriores.401 retorna à revalidação de identidade.
As identidades ficam somente na memória; trocar página/unmount cancela leitura,
e ocultar/sair do workspace remove conteúdo e limpa cache conforme política Dash.
Não há exportação, persistência em URL/storage, edição, criação de convite,
ativação de entrega ou associação automática à origem.

Testes públicos só com identidades sintéticas: cliente/projeção/cursor/erros,
componente/negação/paginação/expiração/ocultação e navegador interceptado desktop
mais320/360px/temas. Regressão das duas telas de indicadores permanece coberta.
Os testes anteriores PostgreSQL/HTTPS comprovam o backend real e isolamento,
mas o navegador interceptado NÃO equivale a novo aceite integrado em produção.
A allowlist fonte do Caddy pilot-dash inclui agora exatamente `/usuarios` junto
das duas telas existentes; paths desconhecidos continuam503 e caminhos privados404.
Configuração validada no Caddy fixado local, sem rede. Perfil pilot-control não
foi alterado.

**Publicação em28/11/2026:** somente o edge foi substituído na VPS para servir o
novo Dash e a rota `/usuarios`. QG e binário Caddy permaneceram byte a byte iguais;
API/PostgreSQL mantiveram imagem/processo/start epoch, com originais de custódia,
configurações, redes/IPs e volumes ACME preservados. Versão/overlay anteriores
foram conservados para rollback. Scan da imagem com base local de advisories não
encontrou HIGH/CRITICAL corrigíveis; não é certificação de segurança/capacidade.
Sem migração, nova conta, alteração de senha/grants, chave, carga ou acesso ERP.

HTTPS real confirmou os três permalinks e assets idênticos à release, rotas
privadas/unknown fechadas e GET users/report sem sessão retornando401/no-store.
Chrome real em1440/320/360px exigiu login em `/usuarios`, sem cookies, submissão de
credenciais ou erros JS nessa verificação anônima. A issue72 de desbloqueio SSH
foi resolvida. **O operador confirmou a listagem/atualização autenticada** na
conta existente em28/11/2026. Aceite restrito à consulta/refresh de usuários em
https://dash.crmfarma.app.br/usuarios; nenhuma credencial foi fornecida ao agente.
Não conclui edição/convites/gestão completa nem é aceite dos indicadores ERP.

## Unidade 53 — Criação de convite local

`POST /v1/users` exige cookie tenant válido, origem exata e `X-CRMF-Request: 1`.
O body contém `email`, `name` e `grants`; não recebe tenant, quota, senha ou token.
Somente o administrador da própria rede pode criar, sem papéis de plataforma,
loja de outra rede ou grants ambíguos. O contrato rejeita campos desconhecidos,
duplicatas inclusive aninhadas, variações de caixa nos campos e valores null.

A operação cria atomicamente usuário `invited` sem senha, grants, hash SHA-256
da prova aleatória de 32 bytes/72 horas, envelope AEAD de entrega e auditoria.
Retorna 201 somente após commit, com `user_id`, `expires_at` e
`delivery_status: pending`; nunca retorna segredo, sessão ou confirmação de envio.
Duplicata gera conflito, sem adotar ou alterar identidade existente. Resultado
incerto não pode ser repetido automaticamente; conferir primeiro a listagem.

A criação é opt-in de desenvolvimento junto da configuração local de captura;
aceita exclusivamente UUID canônico não zero em `@example.invalid` antes de
persistir. `NewLocalInvitations` recusa configuração de produção. A fila tem
custódia isolada, AAD de ID/realm, payload imutável e transições terminais;
vence em 15 minutos e a manutenção remove o ciphertext, sem requeue. A prova do
convite dura 72 horas. O guard de chave ausente cobre ciphertext e namespace da
nova fila: preservar a chave original mesmo após finalizar entregas.

**Entrega ainda não implementada:** Mailpit existente é captura e transporte
básico; o processo `auth-mail` atual consome somente recuperação de senha, não
esta fila. Pendência não equivale a envio. Provedor público, aceite da prova,
formulário e alterações gerais de grants/status continuam unidades seguintes.
O primeiro administrador recebeu depois um fluxo assistido específico (link no
início deste documento), sem habilitar esta fila DEV em produção.

## Unidade 54 — Quota transacional

Convidados, ativos e desativados contam uma única vez por identidade, mesmo
quando possuem múltiplos grants. Criação e reserva são a mesma transação:
nenhum lugar é consumido sem identidade/grants/prova/fila/auditoria confirmados.
O limite vem do plano e dos overrides atuais, nunca do request; somente `null`
é ilimitado e política malformada falha fechada. O mesmo cálculo de limites
existente é reutilizado por uma projeção SQL estreita, sem leitura direta das
tabelas de planos/assinaturas ou referências de cobrança pelo role auth.

`TestNetworkInvitationConcurrentQuota` usa dois administradores e dois engines
com pools independentes: quatro criações concorrentes com uma vaga restante
resultam em um 201 e três 409, sem exceder a quota. Desativar o convidado não
libera vaga; override null admite as identidades restantes e o total é conferido.
O isolamento comercial e de imports de identidade continua coberto pelos testes
originais, sem relaxar suas asserções.

## Ponto de parada anterior — Unidade 55

Na estratégia Azure anterior, a entrega real de convites exigia ACS. Não há provedor ACS
aprovado/configurado nem caminho de identidade gerenciada/custódia de produção
validado; o Terraform atual provisiona somente a fundação/resource group.
Mailpit é captura local opt-in de identidades descartáveis e não será publicado
ou usado como substituto de envio real. O processo existente só entrega recuperação.

As unidades 52–54 ficam concluídas na implementação/teste local. A unidade 55
permanece aberta e 56–63 não foram iniciadas nesta sequência. Para concluir a
entrega real, é necessária decisão do usuário sobre provedor transacional,
orçamento, domínio remetente e custódia de produção; não
solicitar segredos em chat nem criar recursos pagos antes dessa autorização.
CI remoto, publicação/deploy e aceite do provedor ainda não foram realizados
para este incremento; a CI verde anterior refere-se ao commit já documentado.

**Atualização de planejamento — ADR0018:** a versão inicial será VPS HostGator,
sem obrigatoriedade de ACS/Azure. O bloqueio de fornecedor específico foi retirado;
55–63 podem ser implementados/testados localmente com identidades descartáveis.
Envio real continua dependendo de provedor transacional, domínio e custódia
aprovados, sem transformar Mailpit em serviço público. Isto atualiza o plano,
não implementa o consumidor da fila ou os itens restantes.

## Evidência adicional

- `TestNetworkInvitationCreationIsAtomicAndSecretFree`: Postgres/HTTPS, campos
  projetados, nenhum cookie de sessão, identidade sem senha, prova hash-only/TTL,
  envelope sem e-mail em claro, auditoria e rejeição de duplicata/login prematuro.
- `TestNetworkInvitationRejectsEscalationAndRollsBack`: papéis, lojas estrangeiras,
  múltiplos grants inválidos, destinatário não descartável e ausência de identidade parcial.
- `TestInvitationJSONRejectsAmbiguousGrants`: contrato JSON estrito inclusive nos grants.
- `TestInvitationInputShapeAndLocalOnlyConstructor`: formas permitidas e recusa em produção.
- O teste original `TestControlRoleIsolation` revelou leitura direta indevida
  de planos na primeira versão; 00021 revogou essas permissões e o teste passou
  **sem alteração de suas asserções**. Novos testes também negam escrita comercial
  e leitura de referências de cobrança pelo role auth.

Aplicar migrações de controle até **00021** antes de executar os novos binários.
Os testes de integração aplicaram somente migrações forward-only no Postgres
sintético e utilizaram identidades próprias, sem alterar operador ou credenciais.
Na evidência original das unidades 52–54, o código ainda não havia sido publicado
na VPS. O checkpoint posterior de admissão assistida está no início deste documento;
não converte criação/entrega/aceite gerais em funcionalidade de produção. Sem merge
ou CI remoto novo; testes reais de handler/DB não são aceite humano do piloto.
