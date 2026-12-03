# Compose e PostgreSQL privado — piloto

Subpasso do item 5 do [plano ativo](pilot-two-phases.md), conforme
[ADR0026](../adr/0026-private-postgres-pilot-runtime.md). Após os testes locais,
PG/credenciais foram aplicados na VPS em 27/11/2026; a entrada web não mudou.
Estado corrente posterior: [primeiro tenant/API pilot-dash](pilot-dash-first-tenant.md).
As observações de bridges/edge ainda não conectados abaixo são do preflight
histórico, não do estado atual; PG permanece privado e sem portas publicadas.

## Topologia e limites

`deploy/vps/compose.pilot.yaml` usa o projeto separado `crmf-pilot`:

| Processo | Identidade | Memória máxima | Acesso |
| --- | --- | --- | --- |
| PostgreSQL | 999:999 | 512 MiB | PGROOT privado e dois arquivos exclusivos de bootstrap |
| API pilot-dash | 65532:65532 | 384 MiB | pgpass limitado e duas projeções, arquivos individualmente read-only |
| migrate | 65532:65532 | 256 MiB | credenciais migrator, execução explícita/efêmera |
| operator-root | 0:0, CHOWN apenas | 256 MiB | credenciais migrator e custódia global gravável, execução explícita/efêmera |
| admin | 65532:65532 | 192 MiB | credencial auth exclusiva, terminal para bootstrap humano |

Todos têm rootfs read-only, `cap_drop: ALL`, `no-new-privileges`, até 96 PIDs e
0,75 CPU; somente o escritor privilegiado recebe CHOWN. Logs Docker têm 3 × 5 MB.
Operadores estão no profile `operator`, sem restart automático e com comandos
neutros (`version`/`help`); migrações só por invocação explícita. Executar **um
por vez**, com coordenação operacional, não há trava global implementada aqui.
O teto PostgreSQL + API é 896 MiB; somados os 192 MiB do edge existente, são
1088 MiB, sem contar SO/cache e um operador. Isso é orçamento/limitação, **não
benchmark, reserva garantida de memória ou aceite de capacidade**.

Não há portas publicadas nem worker/Blob/serviços DEV. PostgreSQL só participa
da bridge interna `10.224.57.0/28`; API usa `.3`, banco `.2`. A bridge interna
`10.224.58.0/28` reserva `.2` ao futuro edge e `.3` à API; só esse `/32` é proxy
confiável. O edge atual **não foi conectado**, seu Caddyfile/ACME não mudaram.
A inspeção SSH pinada somente leitura encontrou apenas as redes Docker
172.17/16 e 172.18/16 na VPS; verificar também rotas/VPNs e ocupação novamente
antes de criar bridges. O primeiro CIDR local escolhido colidiu com outra rede
de testes; foi substituído sem remover/reconfigurar essa rede.

O tráfego PostgreSQL fica confinado à bridge no mesmo host, sem TLS de banco
neste recorte; o acesso web público continua exigindo HTTPS real no edge.
`pg_hba.conf` exige SCRAM nas duas bases, rejeita o superusuário pela rede e
permite administração Unix somente por peer do usuário postgres. Grants de
schema/role continuam obrigatórios; HBA não substitui isolamento de tenants.

API: pools control/analytics limitados a quatro conexões cada no perfil
pilot-dash, além de auth (quatro) e tenant (quatro por tenant). Para **uma rede**,
são até 16 conexões desses pools; o PostgreSQL limita o total a 32. Foundation
mantém seu contrato de pools. Não generalizar esse orçamento para 100 tenants.
O comando `/server check-ready` consulta somente `127.0.0.1:8080/readyz`, sem
credenciais, proxy, redirects ou retry; erros não exibem diagnósticos privados.
A inicialização verifica o pin imutável de custódia; a readiness continua
executando as probes reais das dependências.

## Bootstrap privado: contrato, não execução de produção

A imagem de `deploy/vps/postgres/` usa base PostgreSQL 16 por digest revisto.
Seu entrypoint próprio não usa o helper upstream que expande senha em ambiente.
`initdb --pwfile` lê o arquivo privado diretamente; nenhuma senha entra em argv
ou ambiente. O cluster nasce UTF-8/C.UTF-8, timestamps UTC, SCRAM, fsync,
full-page-writes e synchronous-commit habilitados. Não há migração automática.

**Preparador implementado/testado e executado na VPS:** `crmfctl postgres prepare`
exige produção, Linux/root e pai privado root-owned; gera originais/age antes das
views, sem conexão ao banco. Não copiar SQL/senhas/volumes de fixture para a VPS.
O preparador recusa destinos existentes e publica/preserva exclusivamente:

- `CRMF_DB_NAMESPACE`: UUID canônico não zero, identificador técnico público;
- `CRMF_PGROOT`: diretório **novo**, 0700/999:999, montado em
  `/var/lib/postgresql/data` com `create_host_path: false`;
- `.crmf-prepared`: arquivo 0400/999:999 com
  `crmf-pilot-postgres-v1:<namespace>\n`, sem subdiretório `cluster` existente;
- `CRMF_PG_ADMIN_FILE`: senha postgres exclusiva, 0400/999:999;
- `CRMF_PG_INIT_FILE`: SQL privado até 32 KiB, 0400/999:999, primeira linha
  `-- crmf-pilot-bootstrap-v1:<namespace>`, sem dados/usuários finais;
- SQL deve criar as duas bases e roles segregadas compatíveis com
  `deploy/postgres/10-app-roles.sql`, mas com senhas **novas de produção**,
  sem SUPERUSER/BYPASSRLS nos roles de aplicação; somente migrator tem CREATEROLE.
  Revogar privilégios PUBLIC e preservar ownership/permissões das migrações;
- pgpass API: apenas core/auth/platform_reader; operador: migrator nas duas
  bases; admin: auth apenas. Arquivos 0400, UID 65532, montados individualmente;
  a cópia do operador root deve ser root-owned/0400. Nenhum pgpass global na API;
- originais de credenciais, chave MFA e namespace tenant sob custódia restrita,
  com **proteção básica/cópias criptografadas antes da publicação**. O conjunto
  coordenado completo/restauração segue no item 10, não é antecipado aqui.

O entrypoint mantém lock exclusivo durante o bootstrap, inicia servidor **sem
TCP**, executa SQL sem eco/statement sensível nos logs, encerra normalmente e
só então publica `.crmf-ready` privado/sincronizado. Um diretório `cluster`
existente exige PG_VERSION=16 e marker de conclusão/namespace correspondente;
ausência/erro/estado incerto recusa o início, sem apagar/recriar ou repetir SQL.
Sem `cluster`, qualquer marker de conclusão/log/arquivo estranho também recusa
inicialização: perder o cluster não autoriza substituí-lo por um banco vazio.
O healthcheck PG exige o marker **antes** do pg_isready; não considera o servidor
temporário de bootstrap pronto. Marker não é backup nem atestado criptográfico.

O bind coincide com o VOLUME herdado da imagem oficial; o cluster fica em seu
subdiretório `cluster`. Isso evita volume anônimo sobreposto ao PGDATA e mantém
a recusa de diretório vazio/incompleto preexistente. A publicação de `.crmf-ready`
não substitui o ensaio de perda de energia/recuperação coordenada.

## Verificação estrutural e ensaio descartável

Com arquivo de configuração **somente metadados/caminhos**, nunca senhas:

```sh
docker compose --env-file <metadados-privados> -f deploy/vps/compose.pilot.yaml \
  --profile operator config --no-path-resolution --format json \
  | python scripts/check_pilot_compose.py --runtime
```

O checker rejeita imagens sem digest, portas públicas, identidades/capabilities
incorretas, mounts globais/graváveis indevidos, URLs com senha/role privilegiado
na API, operadores automáticos, orçamento aberto e proxy amplo. Sem `--runtime`,
permite pins MFA ainda vazios na preparação; isso **não autoriza iniciar API**.
Ele não verifica conteúdo/ACL/symlink dos arquivos host, proveniência de imagens,
projeções reais, disponibilidade, DNS/TLS ou capacidade. Não imprimir o JSON de
configuração real em logs; encaminhar direto ao checker.

Ensaio opt-in, só em Docker local, sem tocar qualquer base/volume existente:

```sh
# Contexto contém só código/configuração pública, nenhuma custódia ou dump.
docker build --build-arg POSTGRES_BASE=<base-postgres16@sha256:revisado> \
  -t crmf-pilot-pg-fixture:16 deploy/vps/postgres
CRMF_PILOT_PG_TEST_IMAGE=crmf-pilot-pg-fixture:16 \
  bash tests/integration/pilot-postgres.sh
python -m unittest tests.test_pilot_compose -v
```

Fixtures têm credenciais deliberadamente sintéticas, jamais utilizáveis em
produção. Rede interna/volume/container são novos, com nonce/label; cleanup só
remove recursos próprios identificados. O ensaio verifica login SCRAM real por
outro container UID 65532 com pgpass read-only individual, proibição de CREATE
ROLE/superusuário TCP, UTF-8, restart preservado sem reexecutar CREATE DATABASE,
recusa de namespace estrangeiro/estado incompleto, sem portas, rootfs read-only,
UID 999/caps zeradas e ausência dos helpers upstream não utilizados.

## Evidência e pendências

Em 27/11/2026: Compose resolvido/checker com mutações negativas, Go unitário,
lint (0 issues), 38 testes Python (14 opt-ins públicos/edge não executados) e
auditorias Go/pnpm passaram. O ensaio PG descartável real passou. A primeira
imagem herdava PAM vulnerável e gosu desnecessário: PAM fixado em
`1.5.2-6+deb12u3`, gosu/helper upstream removidos, sem ignorar CVEs; a candidata
corrigida passou no Trivy 0.76.2 com zero HIGH/CRITICAL **corrigíveis** reportadas
(`--ignore-unfixed`). Revalidar digest/scan na release final. A primeira tentativa
de scan falhou por tmpfs de cache insuficiente; foi substituído por volume de
cache descartável, sem alterar limites da aplicação. O kernel Docker local
avisou ausência de controle de swap: não foi comprovado limite de swap na VPS.
Uma execução Go agrupada atingiu o timeout do executor sem causa reproduzida;
suíte isolada do servidor e execução completa separada passaram, sem relaxar guards.
Logs privados: `.tools/vps-compose-{go,lint,python,security,pg-integration,pg-trivy}.log`,
com evidências vermelhas preservadas. Isso não substitui nova CI remota.

Atualização real: preparador, PostgreSQL privado, controle 00022/plataforma 00001,
chave MFA original/pin, namespace tenant, projeção auth e proteção criptografada
básica foram aplicados na VPS. Não houve alteração de tenants persistentes/DEV.
Pendentes: administrador humano, plano/rede/lojas, projeção tenant, release final
SPAs/API, conexão do edge e aceite HTTPS/Dash; ver [instalação](pilot-vps-installation.md). `max_wal_size` é alvo de checkpoint, **não quota rígida de disco**.
BKPDL-01 e recuperação coordenada continuam pendentes, esta última no item 10.
