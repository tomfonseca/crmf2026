# CRMF

Fundação M0 do dashboard multitenant para redes de farmácias, com M1 iniciado
pela separação de identidade/controle e prévia visual mockada de **Meu
desempenho** e **Minhas metas**, solicitada antes do M1.
**Prioridade atual: [piloto em duas fases — Dash primeiro, coleta depois](docs/implementation/pilot-two-phases.md).**
Fase 1: protótipos → schema PostgreSQL → backend → Dash/API → VPS. Fase 2:
mapeamento MariaDB → extração → recepção/tratamento → conferência nas telas →
backup e recuperação coordenada de bancos + chaves + credenciais (item 10),
conforme [ADR0020](docs/adr/0020-dash-before-erp-pipeline.md). QG completo e cobrança
não bloqueiam esse recorte. O modelo inicial das duas telas com HTML disponível
já tem migração tenant v2, [backend pessoal](docs/implementation/dash-read-api.md)
e [Dash/API implementados localmente](docs/implementation/dash-web.md), com provas
em ambientes descartáveis e demonstração isolada. Os testes iniciais não eram
deploy; posteriormente o primeiro tenant novo foi preparado na VPS, sem upgrade
de tenants DEV. Ingestão e homologação ERP continuam na Fase 2.
Já foram aplicados [PostgreSQL/custódia parcialmente na VPS](docs/implementation/pilot-vps-installation.md),
com [primeiro tenant preparado e API pilot-dash pública](docs/implementation/pilot-dash-first-tenant.md).
Login/passkey administrativo, Essencial/rede, três lojas e projeção tenant
confirmados. A [admissão assistida do primeiro administrador da rede](docs/implementation/first-network-admin.md)
já está publicada (control 00024), e a criação/ativação do cliente foi conferida:
um grant network_admin, quota 1/15, escopo cadastrado nas três lojas, separado do QG.
Em 27/11/2026, 13:48 UTC, o operador confirmou login/abertura das duas telas;
auth.login e sessão tenant válida foram conferidos sem acessar credenciais.
**Item 5/Fase 1 do piloto concluídos para publicação/navegação autenticada** com
ausência verdadeira de vínculo/dados. As tabelas analíticas estão vazias.
O piloto usa **Essencial**, sem criar plano gratuito. CNPJ é obrigatório por loja,
não por rede; America/Sao_Paulo foi confirmado para as três lojas —
[ADR0028](docs/adr/0028-store-fiscal-identity-and-essential-plan.md).
A migração fiscal control 00023 foi validada e aplicada à VPS, com API/formulários
atualizados; Essencial/rede/três lojas e acesso inicial do cliente confirmados.
A especificação de fase 1 na raiz continua sendo a referência do produto completo.
A estratégia vigente é **produção inicial na VPS HostGator**, com avaliação de
AWS/GCP no marco de 200 usuários ou por necessidade medida, conforme
[ADR0018](docs/adr/0018-vps-first-production-strategy.md),
[planejamento VPS-first](docs/implementation/vps-first-plan.md) e
[lista granular da fase 1](docs/implementation/phase1-checklist.md).
PG privado, custódia básica e pilot-dash com projeção selecionada estão publicados.
Conta/passkey QG e originais preservados; cópias básicas criptografadas renovadas.
**Fase 2 pendente:** mapeamento, extração, recepção/carga e reconciliação; recuperação
coordenada permanece no último item, 10. Não é aceite de indicadores ERP, entrega
dos 500 IDs, cópia externa ou prova de restore.
A [preparação offline da ingestão](docs/implementation/offline-sales-ingestion.md)
já tem anúncio estrito, cálculo canônico exato e conservação privada do bruto,
sem exigir MariaDB para os testes. A [autenticação de dispositivo](docs/implementation/device-authentication.md)
acrescenta serviço/HTTP opt-in e cliente gerado, provados por TLS/PostgreSQL
isolados; ainda sem custódia/wiring de produção, agente, upload ou worker.
A [consulta/revogação no QG](docs/implementation/device-administration.md) também
está implementada/testada no fonte, com autorização MFA, alvo exato e auditoria
atômica independente da disponibilidade comercial. Nada disso foi publicado no
piloto nem aprova SQL ou regras ERP pendentes.
A [custódia de assinatura de dispositivos](docs/implementation/device-signing-custody.md)
acrescenta original próprio, preservação cifrada, pin público imutável/projeção,
leitor restrito e recusa de configuração nos perfis atuais. Migration 00027 e
operadores passaram somente em fixtures; não há chave real nova ou ativação.
O [ingresso isolado](docs/implementation/device-ingress.md) já tem limites pré-parse,
concorrência/conexões e deadlines reais testados, sem mudança do servidor publicado.
A [limpeza de estado expirado](docs/implementation/device-maintenance.md) já tem
lotes/tempo limitados, auditoria/rollback e agendamento explícito, sem ativação
ou aplicação persistente da migration 00028.
A [confirmação positiva de pareamento incerto](docs/implementation/device-pair-state.md)
usa prova nova da chave original e cliente de consulta sem rematrícula/retry;
propósito imutável de desafio 00029 só em fixture. O
[cliente HTTPS restrito](docs/implementation/device-client-transport.md)/ADR0035
já tem origem/TLS/limites fixos, sem proxy/redirects/cookies/replay de escrita,
provado também no protocolo TLS/PG. Agente/DPAPI/UI, persistência e wiring/operação
de produção seguem pendentes; não houve ativação.

Os [ensaios SQL sintéticos de consistência Linx Big](docs/implementation/linxbig-source-consistency.md)
reproduzem falhas de paginação sob mutações e limites de snapshot/retomada, sem
consulta ao ERP real, nova API ou carga. Não concluem o passo6 nem implementam
protocolo de completude/worker. A [proposta de gerações](docs/implementation/read-generations.md)
acrescenta um inspetor puro de descritores/partes e ADR0036, sem confundir digest
com autorização de substituição ou ativar ingestão. Um
[experimento PostgreSQL isolado](docs/implementation/read-generation-ledger-experiment.md)
exercita fence/replay/rollback e ACK de commit perdido com dados sintéticos, sem
registry/migration de produção ou conexão ao ERP.
O [preflight de envelope Parquet](docs/implementation/parquet-envelope.md)/ADR0037
agora confere bytes/hash/framing de arquivos conservados, com fixture Parquet
sintética genuína. Não decodifica linhas, gera ObservedPart ou autoriza carga.
O [decoder físico experimental](experiments/parquetdecode/README.md), em módulo
separado e worker descartável limitado, já decodifica colunas primitivas/counts de
fixtures sintéticas. Agora valida também [DECIMAL exato](experiments/parquetdecode/DECIMAL.md)
com precisão/escala/storage explícitos e inteiros assinados limitados, sem float.
Não é schema/mapeador ERP, rescale/CMV, ObservedPart ou worker de produção.
A biblioteca pura [storetime](internal/storetime/README.md) preserva DATETIME local,
data civil e UTC único no perfil do piloto, recusando gap/fold/invalidade com
regras IANA pinadas. Ainda não é integração com driver/mapper/quarentena/carga.
[salesbatch.DeriveAmounts](internal/salesbatch/README.md) acrescenta preço×quantidade
e bruto−líquido exatos, com saída numeric(14,4), sem arredondar e recusando
resíduo/overflow.
Composição sintética com horário/agregação não é pipeline ERP ou carga real.
O [núcleo candidato Linx soldcore](internal/linxbig/soldcore/README.md) agora liga
colunas do perfil privado conferido a filial esperada/chaves estáveis/horário e
valores, exigindo guard da declaração exata de metadata (sem extras/tipos/NULL/PK
divergentes) e carregando seu fingerprint. Não lê/verifica catálogo vivo ou
presença/range do decoder, nem é Item completo, schema/SQL aprovado, classificação de outros
estados, mapper/driver de produção ou autorização de carga.
ProjectValues já valida presença/NULL/ranges das células fonte nomeadas antes dos
casts e foi confrontado com páginas ERP reais privadas conservadas e seus
agregados SQL independentes; não é snapshot live/pipeline. Fechamento do item6
aguarda [decisões funcionais70](https://github.com/tomfonseca/crmf2026/issues/70) e CMV57, sem ocultar pendências por indisponível→zero.
O [incidente de acesso71](https://github.com/tomfonseca/crmf2026/issues/71) registra
vistas divergentes e recuperação controlada. Disponibilidade é estado runtime:
o gate privado e a checagem live de processo/âncoras precedem consultas, sem
presumir SQL-ready pelo histórico, health, mount string ou visibilidade Windows.
O builder storetime.ResolveWindow também já calcula limites semiabertos para
1..31datas civis inclusivas, recusando DST nos endpoints e sem assumir24h/dia.

O [mapeador parcial soldmap](internal/linxbig/soldmap/README.md) já estende o
perfil declarado para12colunas, preserva a referência de produto da origem e
gera Item canônico sold com vendedor/grupo desconhecidos. Replay privado das
páginas conservadas passou por MapValues→Summarize reais e conferiu contagens,
cupons/valores exatos contra SQL salvo nas três lojas. Não resolve catálogo,
autoria/CMV/outros estados, Parquet/carga ou todo o item6.
Uma homologação privada nova de um dia já ligou driver/catálogo reais ao mapper e
ao Summarize, com páginas/referências na mesma transação somente leitura por loja.
O [perfil/SQL candidato versionado](connectors/linxbig/sold-subset/v1/README.md)
fixa o recorte ensaiado, não aprova conector completo, concorrência/MVCC/janelas
longas, grants mínimos, cobertura/deleção ou política comercial de lookback.

A [ponte Parquet→mapper de laboratório](experiments/parquetdecode/SOLD-MAP.md)
já compõe decode físico, células nomeadas/NULLs, soldmap e resumo canônico, com
até5000linhas e saída integral ou erro+zero. É evidência sintética em worker
isolado: não aprova wire ERP, outros estados, supervisor/IPC/quarentena ou carga.

**Direção funcional vigente:** desenvolvimento de telas/integração em paralelo
à conferência completa dos números; item6 continua aberto, sem bloquear todo o
produto. A [consulta de usuários da rede](docs/implementation/network-users.md#consulta-no-dash--recorte-funcional-somente-leitura)
está publicada no piloto em `/usuarios` para network_admin desde28/11/2026,
sem convites ou alterações de acesso. HTTPS/login obrigatório conferidos;
operador confirmou a listagem/atualização autenticada desse recorte, sem
aprovação implícita de gestão completa de usuários ou números ERP.

## Requisitos

- Go 1.27.4 (ou toolchain compatível com go.mod), Node 22.12+ ou 24, pnpm 10.29.3.
- Python 3.12+, GNU Make, Docker com Compose v2+, Terraform 1.14+.
- Windows: execute pelo Git Bash com as ferramentas no PATH. O Go portátil
  em `.tools/go/bin`, quando presente, é detectado pelo executor de tarefas.
- Opcional: `python scripts/bootstrap_tools.py` baixa sqlc e golangci-lint
  oficiais para `.tools/bin`, verificando SHA-256; sem eles, os alvos usam `go run`.

```sh
pnpm --dir web install --frozen-lockfile
make dev
```

O comando constrói a API e as duas SPAs, aplica as migrações de controle e
plataforma e sobe Postgres 16, MariaDB 10.6 sintético, Azurite e Keycloak.
Aguarda os endpoints responderem antes de indicar sucesso.

| Serviço | Endereço |
| --- | --- |
| API / liveness / readiness | http://localhost:8080/healthz e /readyz |
| QG | http://localhost:5173 |
| Dash | http://localhost:5174 |
| Keycloak legado, não usado pela autenticação | http://localhost:18080/realms/crmf |
| Postgres | localhost:55432 |
| MariaDB sintético | localhost:53306 |
| Azurite Blob | localhost:51000 |

Credenciais **exclusivas de desenvolvimento** estão em `.env.example` e nos
scripts de inicialização locais. Keycloak: `admin` / `crmf_local_admin_only`.
Não há usuários finais pré-cadastrados. O QG e `/login` do Dash têm telas
M1 de login/MFA; habilite a API com `python scripts/tasks.py auth-dev`.
Veja [fluxos e limites da autenticação web](docs/implementation/authentication-web.md)
e [novo layout de autenticação](docs/implementation/authentication-layout.md): login,
passkey, recuperação e Minha conta. A [segurança da própria conta](docs/implementation/account-security.md)
já permite trocar a senha com prova da senha atual e consultar/encerrar suas
sessões, preservando passkeys. Recuperação por e-mail e convites continuam previstos.
A [base de e-mail local](docs/implementation/local-auth-mail.md), com Mailpit e
modelos pt-BR, já permite testar a captura sem emitir tokens ou alterar contas:
`python scripts/tasks.py mail-dev` (http://localhost:18025). O [núcleo interno de
recuperação](docs/implementation/password-reset-kernel.md) já valida e consome
provas de uso único, sem expor emissor/rota pública; pedido e telas ainda pendem. No QG de
**desenvolvimento**, `/__auth-design` permite conferir as 94 variações visuais.
O [novo layout do QG](docs/implementation/hq-layout.md) preserva Planos/Redes
reais e monta as demais telas operacionais como **Previsto**, sem dados fictícios
na sessão real. As [telas de Lojas](docs/implementation/hq-stores.md) têm lista,
formulário e detalhe integrados ao cadastro real, com edição/inativação,
revisão, auditoria e limite de lojas transacional. A [emissão de códigos de
pareamento](docs/implementation/store-pairing-codes.md) por loja já é real, com
exibição única, validade de 72 horas, revogação e auditoria. Consumo pelo agente,
instalador e telemetria continuam previstos, sem simular agente instalado. O [cadastro comercial de Redes](docs/implementation/network-profiles.md)
persiste razão social, cidade/UF, contatos, fuso e referência de cobrança, com edição
versionada e sugestões automáticas ao informar o CNPJ (sem obrigar a consulta).
`/__qg-design`, somente em desenvolvimento, reúne as 125 pranchetas.

## Publicação automática na VPS

O [runbook de CI/CD](docs/runbooks/vps-continuous-deployment.md) define publicação
após merge em `main`, somente com os dois jobs de CI verdes: build externo,
scans, SSH com host pinado, readiness/HTTPS e rollback de imagens. A habilitação
única exige chave exclusiva de CD, secrets do ambiente `vps-production` e
inventário autorizado dos serviços/Compose existentes. Mudanças de schema e
infraestrutura continuam exigindo preparação operacional explícita.

## Homologação web na VPS

O [runbook da entrada web](docs/runbooks/vps-web-homologation.md) descreve a imagem
production de QG/login com Caddy, ensaio em loopback e HTTPS após validação do DNS.
A API fica explicitamente em **503** até a implantação segura de identidade e
custódia; isto não publica o dashboard sintético como negócio nem conclui M1.
O destino de produção passa a ser a VPS, conforme ADR0018; a entrada publicada
continua sendo homologação web até os aceites de custódia, dados e backend.
O [Compose/PG privado do piloto](docs/implementation/pilot-private-postgres.md)
passou na validação local e foi parcialmente aplicado: PG/roles/migrações,
chave MFA/namespace/projeção auth e cópias básicas privadas existem na VPS.
Administrador/passkey confirmados e API pilot-control pública; rede/lojas,
projeção tenant, promoção pilot-dash e aceite do cliente continuam pendentes.

## Prévia do dashboard (sem backend)

```sh
VITE_DASH_DEMO=true pnpm --dir web --filter @crmf/dash dev
```

Abra http://localhost:5174/meu-desempenho ou http://localhost:5174/minhas-metas.
Não é necessário iniciar Docker, API, Keycloak ou ERP. Se o Dash do Compose
já estiver ocupando 5174, pare somente esse serviço ou use `dev --port 5176`.
Esse opt-in só funciona em desenvolvimento; sem ele, o Dash abre a autenticação
e consulta a API real. A build de produção não inclui a demonstração.
O seletor **Cenário** da prévia permite avaliar dados fictícios, ausência de vendas/base,
carregamento e erro. Veja [escopo, referências e testes da prévia](docs/design/dashboard-demo.md).

## Comandos

```sh
make gen          # sqlc, oapi-codegen, clientes TypeScript
make test         # Go, Python e Vitest
make integration  # bancos locais, migrações idempotentes e leitor ERP sem escrita
make lint         # Go, oxlint, Prettier, TypeScript, privacidade e Terraform fmt
make build        # binários Go e SPAs
make agent        # agent Windows amd64 e 386 (instalador: scripts/build_simple_installer.py)
make security     # govulncheck e pnpm audit
make stop         # para apenas o projeto crmf-dev, sem apagar volumes
```

O CI roda `lint`, `test`, `build` e `security` separados em `-backend` e `-web`
(por exemplo `make lint-web`), em jobs paralelos.

Todos os alvos têm equivalente `python scripts/tasks.py <alvo>` para Windows
sem Make. Após alterar fontes, `make dev` reconstrói as imagens; para front-end
com HMR no host, use `pnpm --dir web dev`. A prévia mockada do Dash não depende
dos serviços Docker; estes só são necessários para testar a fundação da API.
Isso evita misturar dependências nativas Windows e Linux nos containers.

## Limites desta entrega

- Implementado: monorepo, processos buildáveis, contratos e clientes gerados,
  health/readiness reais, migrações base independentes, ambiente Docker local,
  shell autenticado do QG com Planos e Redes, leitura pessoal Dash/API local para duas telas e prévia mockada isolada, tokens/componentes visuais iniciais,
  verificações locais e workflows de CI/Terraform.
- M1 parcial: schemas `auth`/`core`, cadastros-base, roles restritos, auditoria
  append-only para os roles de aplicação; motor interno de login, MFA por passkeys/WebAuthn (sem TOTP),
  recuperação de uso único, bloqueios e limite de tentativas por IP no Postgres,
  além de sessões opacas, grants e revogação. Rotas HTTP de autenticação e
  identidade locais são opt-in com `python scripts/tasks.py auth-dev`. Produção exige
  fonte exclusiva/pin: Vault versionado/identidade gerenciada ou custódia nativa VPS
  já aprovada/testada/publicada, sem fallback. O primeiro administrador **platform**
  é criado uma única vez por `crmfctl user create-admin`; esse bootstrap já foi
  encerrado no piloto e não cria clientes. O primeiro administrador **da rede**
  usa [admissão assistida autenticada](docs/implementation/first-network-admin.md),
  com senha definida pelo titular, sem alterar a conta QG;
  o QG autenticado já tem [gestão real de planos](docs/implementation/hq-plans.md),
  com limites, módulos, revisões e auditoria; convites e
  envio público pelo provedor transacional a selecionar ainda pendem. O [pedido de recuperação local opt-in](docs/implementation/recovery-request.md)
  já usa fila protegida e processo de entrega separado, somente para identidades descartáveis. O [consumo de link e formulário de nova senha](docs/implementation/password-reset-web.md)
  já redefine a senha sem remover fatores ou criar sessão; o emissor permanece privado. O [núcleo de provisionamento](docs/implementation/tenant-provisioning.md)
  já cria schema/role por rede via CLI de operador, aplica migrações e oferece
  pools por contexto autenticado. O [QG Redes](docs/implementation/hq-networks.md)
  já cadastra redes e acompanha fila, preparação, prontidão e nova tentativa,
  com processo privilegiado separado da API.
  O motor interno
  de [limites efetivos](docs/implementation/effective-limits.md) já resolve plano
  e overrides pelo contexto autenticado, ainda sem integração nas futuras rotas
  de negócio. Veja [estado e próximos incrementos](docs/implementation/m1-control.md).
- Ainda não implementado: fluxos complementares de autenticação, consumo de códigos pelo agente/instalador
  e aceite completo de provisionamento/isolamento por tenant (M1),
  conector real (M2), coleta/ingestão/MSI (M3), jobs de ingestão River e agregados (M4),
  interfaces finais, design system completo e permissões integradas (M5/M6),
  OTA (M7), produção e piloto (M8). A prévia visual não conclui M1 nem M5.
- `worker` M0 verifica dependências e aguarda encerramento; não consome lotes.
- A API sem configuração de autenticação não expõe cadastros; com opt-in, os
  serviços M1 acima são reais. Não há rotas de indicadores reais no dashboard.
- Terraform M0 prepara bootstrap do estado e resource group de hml; nenhum
  recurso de nuvem é criado pelos comandos locais.
- Verificações locais não substituem o aceite remoto: acompanhe as execuções
  em [GitHub Actions](https://github.com/tomfonseca/crmf2026/actions).

## Base Linx Big restaurada

A instância em `E:\\crmf\\db` é independente: nenhum comando deste projeto a
monta, reinicia ou modifica. Não copie seus registros para código, fixtures,
logs ou CI. A inspeção para o conector será somente leitura no M2. Relações
inferidas no schema extraído não são chaves estrangeiras comprovadas.
Dumps, relatórios de conferência, metadata extraída e referências locais de
HTML ficam fora deste repositório público. Consulte os limites de acesso em
[docs/data/README.md](docs/data/README.md).

## Documentação de referência

- [Plano VPS-first](docs/implementation/vps-first-plan.md): arquitetura alvo, dependências, limites de segurança e estratégia de migração futura.
- [Lista granular da fase 1](docs/implementation/phase1-checklist.md): IDs preservados, tarefas replanejadas e novas unidades para produção VPS.
- [Avaliação e aceite M0](docs/implementation/m0-acceptance.md): M0 encerrado por aceite explícito do usuário, com evidências técnicas e ressalvas documentadas.
- [Lista de execução M1](docs/implementation/m1-checklist.md): itens numerados e estado local de cada rotina.
- [Usuários da rede](docs/implementation/network-users.md): listagem autorizada por sessão e isolamento da projeção de identidade.
- [Fechamento de autenticação/autorização](docs/implementation/authentication-completion.md): critérios e lacunas de login, passkeys, recuperação e planos.
- [M1 — controle e identidade](docs/implementation/m1-control.md): incrementos entregues, verificações e próximos passos.
- [Spec de implementação — fase 1](<CRMF — Spec de implementação (fase 1).md>): arquitetura, escopo e marcos.
- [Evidências ERP e limites de publicação](docs/data/README.md): artefatos privados necessários para trabalhos de mapeamento e análise.
- [Prévia mockada do dashboard](docs/design/dashboard-demo.md): referências HTML, limites e testes de navegador.
- [Desenvolvimento local](docs/runbooks/local-development.md), [Terraform](infra/README.md) e [decisões de arquitetura](docs/adr/).
