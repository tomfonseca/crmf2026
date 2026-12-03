# Primeiro tenant preparado e API pilot-dash — item 5

Primeiro checkpoint em **27/11/2026, 11:11 UTC**, atualizado às **11:20 UTC**
com três lojas cadastradas e conferidas. Substitui como estado corrente o
[checkpoint pilot-control](pilot-control-public-access.md), preservado como histórico.
O [item 5](pilot-two-phases.md) foi concluído no recorte de publicação em
**27/11/2026, 13:48 UTC**: confirmação humana de login/abertura das duas telas,
mais um auth.login e uma sessão tenant válida conferidos somente por metadata.
Grant network_admin único, três lojas, quota 1/15, sem vendedor/outra rede/platform.
Custódia/instância/imagens preservadas, oito checks públicos HTTPS verdes e cópias
básicas criptografadas renovadas em database-backup-first-admin-login-v1.
[Aceite e limites](first-network-admin.md): navegação com ausência verdadeira,
não números ERP, carga/reconciliação ou recuperação coordenada. Fase 2 pendente.
Os checkpoints abaixo preservam a sequência histórica anterior a esse aceite.

## Publicação funcional posterior — usuários da rede

Em28/11/2026, o [recorte somente leitura de usuários](network-users.md#consulta-no-dash--recorte-funcional-somente-leitura)
foi publicado em https://dash.crmfarma.app.br/usuarios. Só edge/Dash foram
atualizados, com QG, API, PostgreSQL, identidades/custódia/configurações e volumes
ACME preservados e rollback preparado. HTTPS/assets e acesso sem sessão→login/
401 passaram; o operador confirmou depois a listagem/atualização autenticada
com a conta existente. Aceite limitado à consulta/refresh, não gestão completa.
Não houve migração, convite, mudança de permissão, carga ou novo aceite ERP.
Não invalida o aceite anterior das duas telas ou conclui itens6–10.

## Atualização — três lojas confirmadas

O operador cadastrou as três lojas no QG. Conferência somente leitura encontrou
três registros ativos/v1 na rede, fuso America/Sao_Paulo, ERP esperado e códigos
compatíveis com a cópia autorizada; cada criação tem audit com ator autenticado.
Três documentos presentes, canônicos e distintos; **validação apenas sintática**,
não certificação cadastral/fiscal. Nenhum CNPJ, nome/endereço ou contato real foi
capturado nos receipts. Quota de lojas 3/3, sem isenção para inativas.
API pilot-dash saudável e originais MFA/tenant/credenciais/pins inalterados.
Novas cópias individuais criptografadas em database-backup-stores-v1 preservam
os cadastros, sem apagar anteriores. Quatro verificações públicas HTTPS passaram
sem credenciais (incluindo report 401), não aceite autenticado de cliente.
A ação #36 foi conferida e encerrada.

**Atualização de 27/11/2026, 12:56 UTC:** cadastro/aceite da prova do primeiro
administrador cliente foram conferidos. Agora são dois usuários e um grant de
cliente, único network_admin, separado da conta QG; quota 1/15, três lojas ativas,
sem vendedor ou outra rede. Prova consumida e emissão/aceite auditados. Não havia
sessão tenant válida nem evento auth.login do cliente na conferência. Falta o
login e o aceite autenticado das duas telas, não repetir criação/convite.
Originais/instância PG preservados; cópias básicas database-backup-first-admin-accepted-v1
renovadas. Zero dispositivos ativos. Loja configurada não é agente instalado.
Detalhes no [checkpoint de admissão](first-network-admin.md#cadastro-e-aceite-conferidos--27112026-1256-utc).

No checkpoint anterior, o cliente ainda não tinha conta ativa no Dash. Os convites gerais existentes continuam
DEV-only e não foram habilitados por flag. O operador escolheu **administrador
da rede**, abrangendo suas três lojas, separado da conta QG e sem vínculo
automático de vendedor. A [issue #37](https://github.com/tomfonseca/crmf2026/issues/37)
foi encerrada por essa decisão, não por criação de acesso.

**Atualização de 27/11/2026, 12:27 UTC:** a
[admissão assistida do primeiro administrador](first-network-admin.md) foi
implementada/testada/publicada com control 00024. QG autenticado/MFA recente,
quota/política ao vivo, prova hash-only/72h de uso único, auditoria e senha
definida pelo titular; login/MFA normais, sem conta/grant por SQL. Oito checks
públicos e Chrome 1440/320px passaram sem credenciais; não são aceite de cliente.
Os dois permalinks do Dash agora servem o shell real, sem demo e com API protegida.
Falta a [ação humana #38](https://github.com/tomfonseca/crmf2026/issues/38) no
formulário QG e o aceite autenticado. Ainda zero admissões
emitidas/grants de cliente no checkpoint. Não solicitar nome/e-mail/prova em chat.


## Cadastro e preparação reais

O operador criou plano/rede no QG autenticado e confirmou a ação. Conferência
somente leitura encontrou Essencial vinculado à única rede, documento da rede
ausente e America/Sao_Paulo. O pedido preserva ator QG, geração e job imutáveis.
O catálogo efetivamente salvo contém R$99,90, 3 lojas, 15 usuários, 6 meses e
módulos core/export. **Intervalo salvo: 5400s (90 minutos)**, preservado em vez de
sobrescrever pela referência anterior de 10800s. Não é coleta implementada nem
promessa de atualização nesse intervalo. Histórico consultável não é retenção.
Rede/assinatura permanecem trial/trialing; não há plano gratuito/cobrança automática.

Um único provisioner privilegiado foi executado explicitamente, root/CHOWN apenas,
com imagem já revisada e namespace nativo original. Consumiu o único job autorizado,
criou role/schema/credencial nativa e aplicou tenant **00002**. Estado ready,
versão 2 e job completed confirmados; audit de sucesso mantém ator QG original.
O operador foi encerrado com exit 0. Não houve SQL de cadastro, principal/sessão
artificial, novo usuário/grant ou importação/seed analítico.

No checkpoint de preparação, control **00023**; após a admissão assistida, **00024**. Plataforma **00001**. As 12 tabelas analíticas reais
foram conferidas vazias, sem fabricar coverage/venda zero. Role tenant sem elevação,
membership, CONNECT ao controle, TEMP/CREATE ou leitura do histórico Goose;
schema pertence ao migrador. O próprio provisioner executou seu probe de login
antes de publicar readiness. Grants de catálogo não são aceite autenticado de
isolamento entre clientes/lojas — isso ainda depende dos acessos reais.

## Projeção e promoção explícitas

`custody project-tenants` selecionou somente o UUID real autorizado. Fonte
original/pin preservados, sem nova inicialização, adoção, rotação ou fallback DEV.
Arquivo publicado: `/etc/crmf/pilot/custody/tenants-runtime-v1/tenant-credentials.json`,
0400/65532:65532, pai privado do operador. Bytes das credenciais originais e
namespace foram conferidos antes/depois; conteúdo secreto não foi impresso.

A API foi recriada explicitamente com **somente compose.yaml**, sem overlay
control, e metadados `/opt/crmf/pilot/dash.env`. O checker passou **sem --control**.
Startup/readiness e inspeção confirmaram `RUNTIME_PROFILE=pilot-dash`, produção,
projeção carregada e três arquivos individualmente read-only: pgpass API,
projeção MFA e projeção tenant. Sem custódia global, credenciais migratórias,
variáveis TENANT_VPS_/PROVISION_, portas públicas ou capabilities extras na API.

No checkpoint de promoção inicial, a imagem era `fiscal-runtime-1eea2f98bec95bac`, ID
`sha256:fe0a790b9513ee41bb33995ec166177fbe53e969fcc2954ae80c576425eb4215`;
nenhum novo build foi necessário naquela alteração de perfil. A publicação posterior
[first-admin](first-network-admin.md) substituiu API/edge; PostgreSQL não foi recriado.
No checkpoint inicial, PG/Caddy não foram recriados; DNS, SSH, ACME e seus volumes permanecem inalterados.
`control.env`/overlay control foram preservados para retorno assistido ao
controle, sem apagar recursos/credenciais ou reverter migrações.

## Proteção e evidência

Cópias control/analytics via pg_dump custom → age antes/depois da preparação e
depois da projeção/promoção, incluindo `database-backup-pilot-dash-v1`. Um novo
`custody-backup-tenant-v1/originals.age` protege MFA/namespace/credencial tenant e
originais DB. Artefato **privilegiado**, não elegível ao BKPDL-01. Arquivos privados
root/0400, pipeline/limites/fsync/checksums; cópias anteriores preservadas.
São capturas básicas individuais no mesmo host, não conjunto consistente,
cópia externa, decriptação de produção ou restauração coordenada. **Item 10
permanece último da Fase 2.** Não repetir a prova humana da identidade age sem causa.

Três verificações públicas HTTPS anteriores e Chrome 1440/360px passaram após
promoção, sem credenciais e sem interceptação. Novo teste opt-in
`CRMF_PILOT_DASH_HTTPS_ACCEPTANCE=1 python -m unittest tests.test_pilot_dash_public -v`
confirma report real sem sessão → 401/no-store/CORS Dash exato. Bundle fiscal
público também conferido. Isso não é sessão de cliente ou aceite das duas telas.
Receipts privados em `.tools/pilot-tenant-*`, `.tools/pilot-dash-*`,
`.tools/vps-pilot-dash-state.json` e `/opt/crmf/pilot/releases/tenant-20261127`.

## Ação de lojas — histórico concluído

Existiam 1 administrador/passkey, 1 plano e 1 rede; **zero lojas e zero grants de
cliente** no checkpoint anterior de 11:11 UTC. Cadastrar as três lojas pelo QG legítimo, com CNPJ próprio
e America/Sao_Paulo; documentos reais somente no formulário autenticado, nunca
em issue pública. Código ERP não é o rótulo comercial da loja; usar as evidências
privadas e revalidar na instalação em campo. Não emitir pareamento/instalar agente
nem presumir coleta só porque o cadastro está pronto.
A [ação #36](https://github.com/tomfonseca/crmf2026/issues/36) registra o cadastro
das lojas com crmf-progess/acao-antonio, sem documentos/nomes dos estabelecimentos. Após a confirmação,
conferir auditoria/revisões/quota e tratar acesso do cliente,
isolamento/ausência real e aceite das telas. A conferência de lojas já ocorreu;
o acesso de cliente continua pendente. Sem alterar o administrador existente
ou contornar MFA para automatizar esse cadastro.
