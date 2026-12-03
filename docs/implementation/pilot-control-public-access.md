# Controle público antes do tenant — item 5 (histórico)

**Estado corrente posterior:** [primeiro tenant e pilot-dash](pilot-dash-first-tenant.md).
O operador cadastrou Essencial/rede, a fila concluiu tenant v2 e a API foi promovida
com projeção selecionada. Os checkpoints abaixo preservam o estado de cada etapa,
não instruem repetir cadastro/bootstrap ou voltar ao perfil control.

Estado real em **27/11/2026**. Decisão: [ADR0027](../adr/0027-control-before-tenant-projection.md).
O administrador foi criado pelo operador e confirmado por contagens técnicas:
1 usuário, 1 grant platform_admin, 0 passkeys, 0 sessões naquele instante; nenhum
nome/e-mail/hash/senha foi capturado pelo agente. Naquele instante ainda não
havia login/MFA aceito.

**Atualização posterior de 27/11/2026:** o operador confirmou cadastro da passkey
e login público. A conferência técnica encontrou 1 passkey platform, 1 usuário
com MFA habilitado e 1 sessão platform MFA válida/não revogada/não expirada
(incluindo o prazo ocioso); somente contagens/flags foram consultadas. A ação
[#30](https://github.com/tomfonseca/crmf2026/issues/30) foi encerrada; não repetir
bootstrap/enrollment, ler credenciais/cookies/códigos ou alterar o material local.
Isto aceita o primeiro acesso administrativo, não tenants/lojas/Dash.

## Capacidade explícita

`RUNTIME_PROFILE=pilot-control` permite autenticação/conta/catálogos existentes,
exige produção + auth nativa com pin original e **rejeita** projeção tenant,
Blob e worker. Mantém pools max 4/min 0 e probes reais control/analytics/auth.
Não cria tenant vazio/fictício, não relaxa pilot-dash/foundation, não entrega
credenciais de migração/custódia global à API e não é fallback de falha.

A API iniciou com os originais já existentes, o mesmo pin e apenas dois arquivos
0400/65532 montados individualmente read-only: pgpass API e projeção auth.
O overlay `deploy/vps/compose.control.yaml` usa `!override` para remover, não
apenas esconder, a montagem tenant. O checker exige opt-in `--control` e recusa
configuração cruzada entre os perfis. A fila jobs/River foi migrada pelo operador
isolado, com a concessão estreita existente ao core; nenhum provisioner fica
rodando nem há ingestão/worker neste recorte.

## Release fiscal atual — 27/11/2026

Control **00023** foi aplicado pelo migrador isolado. API atual:
**fiscal-runtime-1eea2f98bec95bac**, ID
`sha256:fe0a790b9513ee41bb33995ec166177fbe53e969fcc2954ae80c576425eb4215`.
Edge final: **fiscal-web-dbb510a6d1d99ca6**, ID
`sha256:7763896ddfb606d1cce5a6677a65f340f9e0729ba17ffa390c4ac555aa35175f`.
Ambas construídas/escaneadas fora da VPS; sem HIGH/CRITICAL **corrigíveis**
reportadas pela política Trivy vuln/secret, não prova universal de ausência de risco.

API/edge saudáveis e read-only, mesmos mounts restritos, redes/IPs e volumes ACME.
Originais PostgreSQL, chave MFA, projeção auth e namespace tenant conferidos por
checksum antes/depois; 1 administrador/1 passkey/1 usuário MFA preservados.
Não foram criados planos, redes, lojas, sessões ou credenciais de cliente.
A API continua em **pilot-control**, não em pilot-dash.

Metadados ativos: `/opt/crmf/pilot/control.env`, com somente o image ID atualizado.
Release em `/opt/crmf/pilot/releases/fiscal-20261127`; edge vigente:
`compose.edge-final.yaml`. Metadados anteriores e overlays intermediários
conservados. O rollback para manutenção 175198a continua disponível no release
control-20261127, sem remover volumes ou reverter migrações.

Cópias individuais criptografadas foram capturadas antes da migração e após a
release em `database-backup-fiscal-before-v1` e
`database-backup-fiscal-release-v1`; cópia intermediária após migração também
foi preservada. Mesmo host, sem decriptação/restauração de produção: item 10 pendente.

Uma consulta somente leitura inicial usou nome incorreto da flag MFA; corrigida
para mfa_enabled_at antes de migrar. Depois, o Docker Compose run consumiu o stdin
do script SSH: inspeção independente confirmou control 00023 e imagens ainda
antigas. Corrigido com stdin fechado no operador não interativo, regressão
sintética reproduzida/corrigida e retomada exclusiva da troca de imagens; sem
repetir migração/custódia. Não confundir retorno zero do executor com deploy.
O formulário final conserva os três cartões originais, com CNPJ em Identificação;
os testes de layout não foram relaxados para aceitar um quarto cartão.

Três testes públicos HTTPS e Chrome real em 1440/360px passaram novamente,
sem credenciais submetidas, identidade 401 e sem overflow. Localmente: Go/lint,
três suítes PostgreSQL/HTTPS e migração isolada, typecheck/lint/build/security,
147 Vitest e sete fluxos Chrome relacionados (API interceptada) passaram.
Isto não é login autenticado de cliente, cadastro Essencial realizado ou aceite
analítico/ERP. A operação humana seguinte é criar Essencial/rede via QG legítimo,
registrada na [ação #34](https://github.com/tomfonseca/crmf2026/issues/34), com tags
crmf-progess e acao-antonio, sem bloqueio de decisão. A conferência final às
05:47 UTC encontrou zero planos/redes/lojas; não afirmar Essencial já aplicado.
O fluxo existente reserva trial/trialing/fila, não ativa cobrança ou o worker.
Após o operador informar cadastro concluído, verificar estado/auditoria e rodar
isoladamente o provisioner, sem reiniciar bootstrap/MFA ou criar sessão artificial.

## Implantação inicial de controle — histórico

- API/operador: `control-b06a0688c533c0c3`, construída/escaneada fora da VPS.
- Edge final: `control-web-3b7250623503c94f`, ID
  `sha256:78d3a3223a4b612ee6ce9fff35c45b9056d941a532b578e8b0906d569e806730`.
- Nova imagem edge deriva da base revisada 175198a conferida por image ID,
  remove estáticos antigos e copia somente bundles locais novos + Caddyfile.
  O ID/digest final foi fixado no overlay; nenhum tag mutável é promovido.
- Ambos os scans Trivy vuln/secret passaram sem HIGH/CRITICAL corrigíveis
  reportadas; isso não significa ausência de toda vulnerabilidade/risco.
- API saudável UID65532/rootfs read-only, sem portas publicadas. PG permanece
  sem portas, inalterado em seus dados/chaves; nenhuma migração tenant ocorreu.
- Caddy saudável UID10001/rootfs read-only, ingress privado `10.224.58.2` para
  API `.3`; mantém também sua rede anterior para ACME. Confiança do backend
  limitada a esse proxy. Só `/v1/*` é proxied; health/readiness ficam privados.
- Nenhum DNS/SSH/ACME/credencial local foi alterado. Projeto e dois volumes Caddy
  preservados. Configuração pública anterior de sete campos não foi reescrita.
- Overlay real: `/opt/crmf/web/releases/control-20261127/compose.control.yaml`;
  rollback assistido para manutenção em `rollback.sh` no mesmo diretório,
  usando release 175198a e os mesmos volumes. Não executar down -v/reset/rekey.

**URL Vite é de build, não runtime.** Um candidato intermediário continha o
fallback localhost porque o build local não recebeu VITE_API_BASE_URL. O gate
reproduziu a recusa, os bundles foram reconstruídos com a origem HTTPS e uma
nova imagem foi identificada/escaneada; o candidato ruim nunca foi publicado.
O Dockerfile.control-web agora falha se faltar a origem pública ou restar o
fallback local. Registro resolvido: issue #29. Falhas técnicas autossolucionáveis
futuras não geram issues bloqueio, conforme orientação posterior do operador.

## Evidência e limites

Go completo/lint/auditorias, testes de configuração/Compose e web typecheck/lint/
build/147 Vitest passaram localmente. Um executor Vitest anterior ficou sem
listar testes e foi interrompido; teste isolado e suíte diagnóstica passaram,
sem causa reproduzida nem relaxamento de assertivas. Sem nova CI remota/commit.

Na VPS: pin/envelope original verificado no startup e readiness real passou.
Peer HTTP privado e HTTPS público rejeitam GET hq/me e hq/plans sem sessão com
401; CORS aceita a origem QG exata e no-store permanece. Health/ready públicos
retornam 404. QG e login Dash retornam 200 com cadeia TLS normal.
Chrome real sem interceptação, 1440px e 360px: consulta da identidade à API real
401, formulário visível, sem falha de transporte/runtime/overflow. Não foram
submetidos e-mail/senha e não foi simulado autenticador de produção.

Cópias individuais control/analytics foram renovadas depois do administrador/
fila, via pg_dump custom → age em `/etc/crmf/pilot/database-backup-admin-v1`,
com 0400/root, pipeline/timeout/fsync/checksums. São cópias básicas no mesmo host,
não conjunto coordenado nem restauração/cópia externa (item 10 segue pendente).
Após enrollment houve nova captura em
`/etc/crmf/pilot/database-backup-mfa-v1`, conservando as cópias anteriores;
produtores, tamanhos/mode/owner e checksums conferidos. Nenhum conteúdo plaintext
foi inspecionado. Atualizar novamente ao emitir credenciais tenant.

## Decisão recebida — identidade fiscal e Essencial

O operador definiu **CNPJ obrigatório por loja, não pela rede**, confirmou
**America/Sao_Paulo** para as três lojas e selecionou o plano **Essencial**, sem
criar plano gratuito. A proposta anterior de gratuidade/limites foi retirada.
[ADR0028](../adr/0028-store-fiscal-identity-and-essential-plan.md).
A [issue #31](https://github.com/tomfonseca/crmf2026/issues/31) foi encerrada por
decisão recebida; não é mais bloqueio de definição de fuso/plano/documento da rede.

Control **00023** foi preparado e validado localmente em cluster Linux isolado
desde 00022: documentos legados de rede e lojas incompletas são preservados,
redes podem não ter documento, novas gravações de loja exigem CNPJ canônico.
API/SQLC/OpenAPI/tipos/formulários atualizados; Go completo, três suítes
PostgreSQL/HTTPS, 147 Vitest e três Playwright/Chrome de redes/lojas passaram.
O primeiro executor de integração não tinha os diretórios fonte requeridos pela
verificação de imports; a montagem read-only restrita foi corrigida, sem ignorar
essa verificação. Mailpit e projeção nativa com fixture própria não foram
recomprovados por esse executor; ERP foi explicitamente excluído do fixture
sem rede. A migração e a release fiscal foram posteriormente aplicadas à VPS,
conforme o estado atual acima.

Login/passkey administrativos concluídos. A conferência anterior encontrou zero
planos e zero tenants na VPS. Não adotar automaticamente catálogo DEV. Há um
payload Essencial anteriormente reportado, coberto em teste de regressão:
Essencial, 9990 centavos, intervalo 10800s, histórico 6 meses,
3 lojas, 15 usuários, módulos core/export. O código atual é gerado pelo servidor;
não impor o p01 de um fixture legado. Isso não é cadastro/assinatura
criado nem autorização de cobrança automática. Intervalo não é pipeline pronto
e histórico consultável não define retenção física. Não ampliar limites para
acomodar recortes ERP sem regra autorizada.

A rede pode usar seu nome organizacional, sem eleger pessoa jurídica/CNPJ
representativo. Para as lojas, faltam os documentos reais autorizados; não
inferi-los por conveniência. Valores reais ficam em canal privado/cadastro
autenticado, não em issues públicas. Operações usam fluxo autenticado/auditado;
não forjar principal/sessão ou inserir cadastros de negócio por SQL para contornar MFA.

Com a release fiscal aplicada, prosseguir com Essencial/rede/lojas autorizados,
provisionamento isolado, cópias atualizadas e projeção tenant.
Promover então para **pilot-dash** removendo o overlay control e validando o
checker sem --control. O Dash de clientes permanece sem aceite neste incremento.

## Registro GitHub definido pelo operador

Cada checklist de progresso impresso gera uma nova issue com **crmf-progess**;
ação humana necessária usa **acao-antonio**; **bloqueio** é exclusivo de impedimento
que exige decisão do operador, não diagnóstico técnico solucionável pelo agente.
Uma issue pode ter mais de uma dessas tags se o mesmo checkpoint se enquadrar.
Sem segredos, dados ERP/PII ou reset/merge/proteção de branch implícitos.

Evidências privadas: `.tools/vps-control-*`; estado anterior:
[instalação parcial](pilot-vps-installation.md). Item 5 permanece em andamento.
