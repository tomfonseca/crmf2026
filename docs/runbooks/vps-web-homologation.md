# VPS de homologação — somente entrada web

> Estratégia futura atualizada pelo [ADR0018](../adr/0018-vps-first-production-strategy.md):
> a primeira produção será VPS HostGator; veja o [plano VPS-first](../implementation/vps-first-plan.md).
> Este runbook registra a entrada web já implantada, não um backend de produção.
> As exigências Azure abaixo descrevem o código/planejamento anteriores: novos
> adapters aprovados ainda precisam ser implementados e validados. Não remover
> guards, copiar chaves locais ou mudar a manutenção pública por causa do plano.

O operador forneceu uma VPS e os domínios qg.crmfarma.app.br,
dash.crmfarma.app.br e api.crmfarma.app.br. Veja [ADR 0012](../adr/0012-vps-homologation-web-edge-only.md).
Isto **não** implanta a API autenticada nem conclui M1/M8 ou a infraestrutura Azure.

## O que esta imagem faz

- Compila React/TypeScript em modo production no CI/workstation; runtime contém
  somente Caddy e os arquivos dist, nunca Node, pnpm, Vite ou código Go.
- Caddy v2.11.9 é recompilado com o módulo isolado proxy/go.mod/go.sum e x/net
  v0.62.0 para corrigir CVE-2026-78661 da imagem upstream. Não há exceção no
  scanner ou redução de severidade. A imagem final continua sendo escaneada.
- Imagens base fixadas por digest; COPY restrito a fontes web e configuração de
  entrada. Não copia repositório inteiro, .tools, dumps, arquivos .env, chaves,
  referências privadas ou resultados de navegador para a imagem final.
- QG serve a SPA e deep links; não autoriza acesso quando a API está ausente.
- Dash redireciona / para /login; só publica login/subrotas e assets.
  /meu-desempenho e /minhas-metas retornam indisponível neste host. O dashboard
  sintético local continua separado e inalterado, não vira fallback de negócio.
- API retorna **503 deployment_pending** em todos os caminhos/métodos, inclusive
  healthz/readyz e tentativas de autenticação. Não cria cookie, usuário ou registro.
  CORS somente para as duas origens HTTPS exatas, sem wildcard.
- Cabeçalhos no-store no HTML/API, CSP, proteção contra frames e HSTS de um dia
  sem includeSubDomains/preload. Assets com hash têm cache imutável.
- Bloqueia .env/.git, previews DEV, fontes, node_modules e endpoints Vite;
  hosts desconhecidos não recebem a SPA. Sem directory browsing.
- Processo 10001:10001, filesystem somente leitura, sem docker socket, sem
  segredos/DB, limites de 192 MiB/0.75 CPU/100 processos. Única capability
  NET_BIND_SERVICE. Certificados/estado Caddy ficam em volumes exclusivos.
- Healthcheck interno só confirma **web_edge_only**, não prontidão do backend.
  Porta 2015 é loopback dentro do container; nenhuma API administrativa Caddy.

## Build e ensaio local

Execute na raiz, fora da VPS de 1 vCPU / 2 GB:

```sh
docker build -f deploy/vps/Dockerfile.web -t crmf-web-edge:hml-<commit> .
```

Use tag de release única/digest. A política atual permite publicar automaticamente
`main` **somente após CI verde**, conforme o [runbook de CI/CD](vps-continuous-deployment.md).
Este ensaio histórico da entrada em manutenção não é o mecanismo de CD e não
deve substituir o roteamento real. Não contorne revisão ou gates de segurança.

Para ensaio, defina as variáveis públicas:

```sh
export CRMF_EDGE_IMAGE=crmf-web-edge:hml-<commit>
export QG_SITE=http://qg.crmfarma.app.br
export DASH_SITE=http://dash.crmfarma.app.br
export API_SITE=http://api.crmfarma.app.br
docker compose -p crmf-web-edge-test -f deploy/vps/compose.web.yaml up -d --wait --wait-timeout 30
CRMF_WEB_EDGE_URL=http://127.0.0.1:18081 python -m unittest discover -s tests -p test_web_edge.py -v
docker compose -p crmf-web-edge-test -f deploy/vps/compose.web.yaml down
```

Os defaults de bind são **127.0.0.1:18081/18443**. Não use o Compose de
desenvolvimento, portas 5173/5174 ou AUTH_KEY_FILE nesta VPS.
Os testes exigem loopback HTTP e cobrem a imagem real, cache, assets, deep
links, bloqueio DEV/hosts/demos, 503 em todos os métodos e CORS exato.
CI também constrói e escaneia a imagem (HIGH/CRITICAL com correção disponível).

## Preparar na VPS enquanto o DNS propaga

Transfira somente a imagem compilada e deploy/vps/compose.web.yaml, nunca o
checkout ou a árvore .tools. Autenticação SSH é por chave criptografada do
operador, com host key pinada e sem agent forwarding; a chave privada não sai
da workstation. A senha/SSH do host não é alterada por este deploy.

Carregue a imagem via docker save/load e coloque os arquivos operacionais sob
/opt/crmf/web/releases/<commit>, root:root 0700. O arquivo .env desse diretório
contém somente variáveis públicas de imagem/bind/sites. Teste o container com
os sites HTTP e bind loopback acima, usando Host: qg.crmfarma.app.br etc.
Nenhuma porta pública web é necessária para esse ensaio. Não remova volumes
Caddy ao atualizar ou reverter; não reinicialize bancos ou custódia existente.

## Publicação HTTPS (etapa separada)

1. Rode na VPS `bash check-public-dns.sh`: ambos os resolvers devem devolver
   somente A=108.174.144.89 para os três hosts e nenhum AAAA enquanto IPv6 não
   estiver configurado. Cada consulta exige status DNS `NOERROR`: `SERVFAIL`,
   `REFUSED`, `NXDOMAIN`, falha de transporte ou resposta sem cabeçalho bloqueiam
   publicação. Um AAAA vazio sem sucesso confirmado não comprova ausência de IPv6.
   CNAME, IPv4 adicional ou ausente também bloqueiam. Sem retry/sleep cego.
2. Confira CAA caso exista restrição de CA, liberação TCP 80/443 no provedor,
   e ausência de outro serviço nessas portas. Não mude nameservers/e-mail.
3. Altere somente variáveis públicas:
   EDGE_BIND_ADDRESS=0.0.0.0, EDGE_HTTP_PORT=80, EDGE_HTTPS_PORT=443;
   QG_SITE=https://qg.crmfarma.app.br, DASH_SITE=https://dash.crmfarma.app.br,
   API_SITE=https://api.crmfarma.app.br.
4. Recrie o mesmo projeto Compose e mantenha os volumes. Caddy obtém/renova
   certificados públicos automaticamente. Valide TLS/cadeia/hostname por acesso
   externo normal, **sem -k**. HTTP deve redirecionar para HTTPS.
5. Confira novamente 503 de API/readiness, login em indisponibilidade, bloqueio de
   demos/previews/fontes e ausência de serviços DB públicos. Certificado válido
   e container saudável não significam backend ou autenticação prontos.

Se falhar a emissão, preserve o volume e diagnostique DNS/CAA/conectividade;
não reinstale para provocar novas solicitações repetidas e rate limit da CA.
Rollback é repor a tag/configuração anterior e executar up, sem apagar volumes.

## Diagnóstico de registros ainda ausentes

O domínio existir/delegar DNS não comprova que os registros A foram publicados.
Consulte os servidores da zona, além dos resolvers recursivos:

```sh
dig @1.1.1.1 crmfarma.app.br NS +time=3 +tries=1 +short
# Para cada servidor retornado (substitua <servidor-autoritativo>):
dig @<servidor-autoritativo> qg.crmfarma.app.br A +norecurse +noall +comments +answer +authority
# Repita para dash.crmfarma.app.br e api.crmfarma.app.br.
```

`NXDOMAIN` com flag `aa` nos servidores autoritativos significa que o nome ainda
não está publicado na origem, não apenas que um resolver mantém cache antigo.
Não solicite certificados nem troque nameservers para tentar contornar isso.

Se a zona for do Registro.br, confira no painel os registros abaixo e salve:

| Tipo | Nome relativo | Valor |
| --- | --- | --- |
| A | qg | 108.174.144.89 |
| A | dash | 108.174.144.89 |
| A | api | 108.174.144.89 |

Não duplique o sufixo do domínio se o painel já o preencher. Se houver transição
de modo DNS ou atualização pendente indicada pelo painel, aguarde sua conclusão
e então revalide a origem e os dois resolvers. Preserve MX/TXT/CAA/NS e demais
registros; não crie AAAA sem configurar IPv6. Nenhuma senha do painel é necessária
no chat ou no servidor.

## Lista de entrega e gates restantes

- [x] Receita da imagem web de produção, sem Vite, segredos ou fallback sintético.
- [x] Configuração de staging loopback e teste black-box da imagem.
- [x] Scanner HIGH/CRITICAL e correção checksum-locked do Caddy.
- [x] Preflight DNS com erro distinto de ausência e testes offline de regressão.
- [x] Registros A corretos publicados na origem e aceitos nos dois resolvers.
- [x] Revisão CAA/conectividade e HTTPS externo com cadeia/hostname válidos.
- [ ] Identidade/custódia aprovadas para a VPS; bancos, Blob e roles separados.
- [ ] Migrações e API/provisioner reais, sem importar custódia local ou refazer bootstrap.
- [ ] Aceite funcional de login/passkey e operações autorizadas.
- [ ] Backup/restauração, observabilidade, hardening e aceite operacional.

Esta lista descreve o escopo, não certifica o estado atual da VPS; obtenha o
estado de execução pelo SSH autorizado. PR/CI e staging não substituem revisão,
merge ou aceite de milestone.

## Evidência da publicação de homologação — 26/11/2026

A release **175198a** foi publicada em 80/443, preservando o projeto
crmf-hml-web e os volumes caddy_data/caddy_config. Nenhuma imagem nova foi
construída na VPS; a chave SSH, o sshd e a porta 22022 não foram alterados.
Chaves/certificados TLS gerados pelo Caddy permanecem em seus volumes; nenhuma
custódia local de autenticação/tenants foi importada.

- A origem atual (a.sec.dns.br/c.sec.dns.br) publicou os três A; ambos os
  resolvers passaram no gate com A exato, sem AAAA e sem erro DNS.
- CAA dos três hosts e ancestrais consultados em ambos os resolvers: NOERROR,
  sem restrição de CA. Let’s Encrypt emitiu certificados, verificados externamente
  com cadeia/hostname normais, TLS 1.3 e validade até 24/02/2027.
- HTTP retorna 308 para HTTPS. QG / retorna 200; Dash / redireciona para /login.
  A API continua em 503 deployment_pending, inclusive health/readiness.
- Oito testes públicos confirmaram compilados/cache, bloqueio DEV/fontes/demos,
  CORS exato, ausência de cookies, redirecionamentos/certificados e rejeição de
  Host HTTP/SNI desconhecidos.
- Chrome real, sem interceptação de transporte ou ignorar erros TLS: ambos os
  realms exibem **“Não foi possível verificar sua sessão”**, com nova tentativa,
  temas e largura 320 px. Sem erro JS não tratado, cookie, sessão persistida ou
  requisição mutante observada. Isto **não é login funcional** nem aceite MFA.

Reproduza somente contra esta entrada de homologação ainda em manutenção:

```sh
CRMF_PUBLIC_HTTPS_TEST=1 python -m unittest discover -s tests -p test_web_https.py -v
```

O opt-in é explícito; descoberta normal permanece offline. Os destinos são fixos
e não há credenciais/cookies ou bypass de TLS. Não usar esta suíte para certificar
backend implantado: ela exige 503 e inclui métodos sem autenticação na API.

Rollback operacional: restaurar a configuração de bind/sites HTTP loopback,
mantendo a mesma imagem revisada e os volumes. Não apagar estado ACME, reinstalar
para repetir solicitações nem voltar à release vulnerável ea4a6a3.

## Backend real ainda bloqueado

A VPS não possui identidade Azure implícita. A API/provisioner exigem projeto de
identidade gerenciada e Key Vault versionado, bancos e Blob com acesso autorizado,
roles separados e custódia exclusiva do provisioner. Não copiar a chave local
mfa.key, credenciais de tenants, usuários, sessões, passkeys ou ERP para servir de
atalho; não habilitar APP_ENV=development publicamente. Eventuais recursos Azure
pagos e mudanças na arquitetura exigem configuração/decisão própria, não esta
imagem web. Bootstrap/recovery do administrador existente continua proibido.
