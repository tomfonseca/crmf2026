# Primeiro administrador da rede — admissão assistida

## Acesso e navegação aceitos — 27/11/2026, 13:48 UTC

O operador respondeu **“funcionou”** ao pedido explícito de login no Dash e
abertura de Meu desempenho/Minhas metas. Conferência somente leitura confirmou
um evento auth.login e uma sessão tenant válida, sem recuperar cookie, senha,
prova ou dados pessoais. Um único network_admin, separado do QG e sem outra
rede/plataforma/vendedor; quota 1/15 e três lojas ativas. Emissão/aceite auditados.
A conta/passkey QG, as imagens, a instância PG e os originais permaneceram intactos.

Isso conclui o **item 5/Fase 1 do piloto**, somente para publicação e navegação
autenticada com ausência verdadeira de vínculo/dados. Não é aceite dos números
ERP, carga, reconciliação, todo o produto ou recuperação coordenada. Não atribuir
vendedor ao administrador para remover o estado de ausência. Política MFA
vigente preservada; não foi exigida/reiniciada passkey de cliente por fora dela.

Oito checks públicos HTTPS passaram novamente; esses checks não usam a sessão
do cliente e não substituem sua confirmação humana. Receipt privado adicional:
.tools/vps-first-admin-login-confirmation.json. Cópias individuais criptografadas
control/analytics renovadas em database-backup-first-admin-login-v1; anteriores
mantidas. Mesmo host, não offsite/conjunto coordenado/restore. Nenhum novo
build/deploy, commit, CI remoto ou merge neste checkpoint. Próximo item: 6.
Progresso: [issue #40](https://github.com/tomfonseca/crmf2026/issues/40);
ações #38/#39 atendidas pelo acesso confirmado, não por simulação.

## Histórico — estado publicado em 27/11/2026, 12:27 UTC

A decisão do operador foi **administrador da rede**, abrangendo suas três lojas,
separado da identidade de plataforma. A issue #37 foi encerrada por essa decisão,
não por criação de acesso. O fluxo abaixo foi implementado, testado e publicado.
No checkpoint de **12:27 UTC**, ainda havia **zero grants de cliente e zero
admissões emitidas**. A execução humana e o aceite autenticado permanecem no
item 5 do [plano do piloto](pilot-two-phases.md).

Control **00024**, plataforma 00001, tenant 00002; API production/pilot-dash.
API `sha256:e3764d7835d3569e585797b82a57b56145eb56ee07f5950bd9a2ed48247f47c8`;
edge final `sha256:86187657e1d9023b00278f0ce32d9f8809e92e3a178bfb5b271479d354bcb04d`.
Imagens construídas e escaneadas fora da VPS: nenhum HIGH/CRITICAL corrigível
reportado no escopo Trivy vulnerabilidades/segredos com ignore-unfixed. Isso não
é ausência universal de risco. PostgreSQL não foi recriado; originais de chave,
pins, credenciais, namespace e projeções foram conferidos por checksum e
readiness. A API mantém somente seus três arquivos individuais read-only.

## Cadastro e aceite conferidos — 27/11/2026, 12:56 UTC

Após a confirmação do operador, inspeção **somente leitura**, limitada a flags e
contagens, encontrou uma identidade cliente ativa com senha presente, uma prova
consumida, uma emissão e um aceite auditados. Grant único network_admin, separado
do administrador QG, sem papel platform, outra rede ou vendedor ERP. Três lojas
ativas; usuários 1/15 e lojas 3/3. Política comercial/MFA existente não foi alterada.
O valor/hash da senha, prova, cookies, dados pessoais e material de recuperação
não foram recuperados pela inspeção.

Não havia sessão tenant válida nem evento auth.login do cliente na conferência;
**ativação da conta não equivale a login/aceite autenticado das telas**. A rede não
exige MFA atualmente e o cliente ainda não tem passkey; isso foi somente verificado,
sem mudar a política nem reduzir o MFA obrigatório da plataforma. O próximo passo
humano está na [issue #39](https://github.com/tomfonseca/crmf2026/issues/39):
entrar no Dash e abrir Meu desempenho/Minhas metas. A ausência de vínculo
de vendedor é esperada nesse perfil; não atribuir vendedor por suposição.

API/edge/PostgreSQL seguem saudáveis, mesmos IDs de imagem e mesma instância PG;
checksums dos originais preservados. Renovadas cópias individuais control/analytics
em database-backup-first-admin-accepted-v1, criptografadas/root0400, anteriores
mantidas. Não é conjunto coordenado/offsite/restore; item 10 continua último.
Oito checks públicos HTTPS passaram novamente sem credenciais. Receipt privado:
.tools/vps-first-admin-human-confirmation.json; não houve novo build/deploy ou commit.

## Ação humana no QG — histórico da criação, agora conferida

Acompanhamento: [issue #38](https://github.com/tomfonseca/crmf2026/issues/38),
com crmf-progess/acao-antonio, sem bloqueio de decisão.

1. Recarregar `https://qg.crmfarma.app.br`. Para emitir, sair e entrar novamente
   com a **passkey atual**, se a sessão MFA tiver mais de 15 minutos. Não criar
   outro administrador platform, recadastrar passkey ou repetir bootstrap.
2. Redes → rede autorizada → **Usuários → Primeiro administrador da rede**.
   Informar nome e e-mail reais somente nesse formulário autenticado. O e-mail
   deve pertencer a uma identidade de cliente nova, diferente da conta QG.
3. Conferir cuidadosamente o destinatário e confirmar a autorização. Emitir o
   primeiro acesso e transferir o link somente por canal privado ao titular.
   Quem possuir a prova poderá definir a senha. Não colocar link, senha,
   passkeys, códigos ou dados pessoais no chat, logs ou issues.
4. O link é visível por até 60 segundos, descartado ao ocultar/sair da página e
   utilizável uma única vez em até 72 horas. Nenhum e-mail é enviado. O titular
   abre o link, define sua própria senha e depois faz login normalmente, com
   MFA/passkey quando exigido pela política vigente. O aceite não cria sessão.
5. Confirmar o acesso sem compartilhar credenciais ou o link. Só então conferir
   flags/auditoria/quota/escopo e as duas telas com o cliente autenticado.

Resultado incerto não é repetido automaticamente. **Conferir estado** faz somente
leitura, sem revelar prova/nome/e-mail. Uma reemissão pendente exige revisão atual,
confirmação explícita e exatamente o mesmo nome/e-mail; substitui a prova anterior.
Não troca o titular nem adota conta existente. Correção/cancelamento de destinatário
não faz parte deste recorte; não contornar por SQL, bootstrap ou alteração da conta
platform. Após aceite, este fluxo nunca emite outra prova para a rede.

O grant é fixo `network_admin`, sem loja/vendedor no request. As lojas ativas são
resolvidas pela política existente; **não é identidade pessoal de vendedor**.
As telas pessoais devem informar honestamente ausência de vínculo/dados, sem
atribuir vendedor ERP ao administrador ou fabricar números. Gestão completa de
clientes/usuários e convites gerais continuam unidades próprias do backlog.

## Núcleo e transporte

- `GET/POST /v1/hq/tenants/{id}/first-admin`: somente platform_admin, com cookie
  QG real, origem exata, no-store e header mutante. Emissão exige sessão criada
  após MFA há no máximo 15 minutos; last_seen_at não representa MFA recente.
- `POST /v1/auth/first-admin/accept`: origem Dash e JSON estrito token/new_password,
  rate limit por IP, prova canônica aleatória de 32 bytes. Nenhum seletor de
  rede/schema/role/vendedor é aceito. Provas DEV e de reset não são consumidas.
- `auth.first_network_admin_admissions` preserva vínculo imutável rede/identidade,
  hash SHA-256 único, revisão, emissão, validade e consumo. Não armazena a prova
  em claro; ela só sai na resposta autenticada da emissão, após commit.
- Rede pronta/pin publicado e plano/assinatura/quota atuais são revalidados.
  Lock de admissão tenant/plano precede identidade/sessão/prova. Convidados,
  ativos e desativados contam; reserva/cadastro/grant/prova/audit são atômicos.
  A primeira emissão exige zero usuários da rede e recusa e-mail já existente.
- Aceite usa a mesma ordem/política, fixa senha Argon2id do titular e status
  active numa transação. Validade é rechecada após o hash; só um aceite vence.
  Login/MFA normais seguem intactos. Auditoria auth.first_admin_issued/accepted
  não contém nome/e-mail/senha/prova; não há principal ou sessão artificial.
- Novos módulos: auth/first_admin.go, httpapi/first_admin.go, migração 00024,
  QG FirstAdmin.tsx e consumidor de senha compartilhado com propósito explícito.
  Realm/propósito diferentes descartam a prova capturada; nenhuma persistência
  de credenciais no navegador, reenvio automático ou fallback DEV.

## Edge, publicação e evidência

`Caddyfile.pilot` libera exatamente `/meu-desempenho` e `/minhas-metas` para o
shell React real, permitindo reload/link direto. A API continua exigindo sessão;
anônimo recebe login, não indicadores. `/login/*` permanece disponível. Raiz Dash
continua redirecionando a /login; caminhos desconhecidos continuam 503, fontes e
rotas DEV continuam 404, health/readiness continuam privados. O controle histórico
`Caddyfile.control` e a manutenção original foram preservados sem relaxar testes.
O build de produção exclui demo e exige API HTTPS e VITE_DASH_BASE_URL explícito
para os links; o servidor não recebe esse valor como fonte de autorização.

A publicação usou operador migratório isolado, `-T` e stdin fechado, antes da troca
da API. Base compose/dash.env apenas; edge ativo em
`/opt/crmf/pilot/releases/first-admin-20261127/compose.edge-final.yaml`.
Metadados/imagens anteriores e checkpoints intermediários foram preservados.
Cópias individuais pg_dump→age em database-backup-first-admin-before-v1 e
database-backup-first-admin-after-v1, sem apagar anteriores. São cópias básicas
no mesmo host, não conjunto consistente/offsite/restore. Item 10 permanece último.

Evidências locais: Go completo, golangci-lint, govulncheck/audit, Python,
typecheck/lint/build, **154 Vitest e seis Chrome**. Três suítes descartáveis
PostgreSQL/auth/HTTP passaram: emissão e renovação, hash-only/TTL, propósito,
política ao vivo, MFA recente, corrida de consumo, replay, auditoria e login
com passkey criptográfica real recebendo exatamente três lojas sem vendedor.
Mailpit e fixture nativa independente foram explicitamente pulados quando ausentes;
ERP não entrou no harness sem rede. Fixtures de navegador interceptam respostas
sintéticas e não são aceite público autenticado. Um defeito StrictMode na trava de
carregamento foi corrigido e protegido pelo teste de ciclo de vida/resposta tardia.

Oito checks públicos HTTPS passaram, incluindo report 401, QG protegido, prova
inválida recusada, origens e permalinks. Chrome público 1440/320px confirmou login,
convite sem prova indisponível, bundles reais e ausência de overflow, sem credenciais
ou interceptação. Isso **não confirma acesso de cliente ou reconciliação ERP**.
Receipts privados `.tools/vps-first-admin-final-state.json` e state-first-admin-final.json
no release da VPS; logs de tentativas técnicas falhas foram preservados.

[ADR0029](../adr/0029-assisted-first-network-administrator.md). Nenhum commit, CI remoto
ou merge foi realizado para este incremento. O administrador QG existente não foi
alterado para simular um cliente; nenhum cadastro/grant foi inserido por SQL.
