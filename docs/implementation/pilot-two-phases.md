# Plano ativo — Protótipo funcional ponta a ponta

> **02/12/2026 — instalador simplificado:** o instalador/updater antigos foram removidos do `main` (preservados na branch `archive/installer-v1`). O agente agora é instalado por um MSI padrão com `agent setup`: [simple-installer.md](simple-installer.md), [ADR0044](../adr/0044-simple-msi-installer.md). Links antigos para documentos do instalador removidos ficam sem destino.

## Direção vigente — quatro tarefas, sem frentes adicionais

Por solicitação expressa do usuário, o objetivo imediato é demonstrar somente:

**Base local → conector → central → PostgreSQL → Dash e QG.**

1. [x] Fazer o conector acessar a base local e coletar os dados com os mapas existentes — executado no recorte confirmado, com lote real local conferido pelo agente.
2. [x] Entregar à central o lote do conector identificando a loja — envio assistido pelo SSH original, com recibo e hash conferidos; não é ativação do protocolo HTTPS do agente.
   **Isso encerra a etapa do conector neste protótipo.**
3. [x] Fazer a central processar os dados recebidos com os mapas existentes e gravar no PostgreSQL, na loja correspondente — execução real assistida, com consulta SQL independente após a gravação.
4. [ ] Conferir os dados nos indicadores existentes do Dash e na tabela nativa de lotes do QG — correção implementada/publicada após rejeição do quadro adicional; confirmação final pendente.

**Aceite:** executar esse caminho com dados reais da base local e vê-los no Dash e no QG.

Não abrir frentes de segurança, performance, instalador, serviços Windows,
updater/OTA, assinatura, monitoramento, backup, cobrança ou homologação prolongada
como requisitos desta etapa. Reutilizar o que já existe, sem remover mecanismos
existentes nem inventar informações que os mapas não fornecem.

**Qualquer recomendação, requisito ou trabalho fora dessas quatro tarefas exige aprovação prévia do usuário.**

O fechamento completo do item 7 e do piloto anterior não é condição para este
protótipo. O histórico abaixo permanece registrado, mas não rege a fila atual.

- [Plano simples com explicações](mvp-remaining-work.md).
- [Versão HTML](mvp-remaining-work.html).

**Execução:** após autorização do usuário, a cópia restaurada foi iniciada e o
acesso de leitura ficou restrito à máquina local, sem publicar porta do MariaDB.
O código nativo do conector coletou um lote real do recorte confirmado, validado
por `agent spool-inspect`. O mesmo arquivo foi entregue pelo SSH original, sem
reextração, com vínculo da loja resolvido no registro central e recibo/hash.
Na VPS, o processador existente decodificou esse arquivo e gravou itens e
agregados usando a credencial restrita original do tenant. Foi aplicada somente
a migração tenant 00003; não houve migração control, troca de chaves/credenciais
ou substituição da API/edge. A consulta SQL independente confirmou a carga;
linhas fora do recorte vendido continuam preservadas, sem cobertura completa.
**Tarefa 4 corrigida/publicada:** o usuário confirmou o recebimento e a exibição,
mas rejeitou o quadro adicional. Os dados agora entram nos cards e gráfico
existentes do Dash, em visão explicitamente de loja, com filtros de período.
O quadro adicional foi removido; no QG é usada a tabela existente de lotes.
Cálculos, filtros, isolamento e navegador desktop/mobile passaram nos testes.
**Falta confirmar a correção dos indicadores na sessão original do usuário.**
Não houve novo envio, carga/migração, troca de credenciais ou reinício do PG
nesta publicação. Indicadores pessoais, metas e CMV não foram inventados.
O envio foi assistido por SSH, não por POST/PUT HTTPS nem pelo fluxo de device
do agente. Essa integração não está sendo declarada pronta por este ensaio.
Registros privados: `.tools/prototype-source-current.txt` e
`.tools/prototype-pipeline-checkpoint.json`.
[Detalhes do incremento e validação](prototype-sales-ingestion.md).

<details>
<summary>Histórico do plano anterior — não rege esta etapa do protótipo</summary>

## Histórico — Dash primeiro, coleta depois

Decisão: [ADR0020](../adr/0020-dash-before-erp-pipeline.md).
Este é o plano vigente do piloto de três lojas no plano **Essencial**; substitui a ordem P1–P6,
não os controles de segurança nem os critérios de correção dos dados.

## Fase 1 — PostgreSQL, API e Dash

1. [x] Estudar os protótipos disponíveis e definir o modelo v1 das duas telas atuais.
2. [x] Criar a migração PostgreSQL v2 e validá-la em tenants descartáveis locais.
3. [x] Implementar e testar localmente o backend pessoal das duas telas.
4. [x] Conectar e testar localmente o Dash/API, preservando a demonstração separada.
5. [x] Publicar o recorte na VPS com HTTPS, acesso seguro, custódia e backups básicos protegidos.

## Direção vigente — desenvolver fluxos e conferir números em paralelo

Por decisão do operador em28/11/2026, o fechamento integral do item6 **não é
mais pré-requisito para todo desenvolvimento**. Priorizar incrementos utilizáveis
nas telas e a integração ponta a ponta do subconjunto confirmado; voltar aos
números completos pelas telas disponíveis. Regras/indicadores pendentes continuam
indisponíveis, não zero ou cálculo presumido. Não é aprovação do mapper completo.

- Avançar navegação, consulta/gestão autorizada e integração, reutilizando o design
  existente. Identificar recortes funcionais sem confundi-los com homologação de
  todos os layouts ou com o QG/Dash completos.
- O item6 continua aberto, com regras funcionais/CMV e homologação operacional
  pendentes. Evitar novas rodadas numéricas repetitivas sem necessidade concreta
  do incremento funcional; a verificação final continua item9.
- Itens7–8 podem avançar em paralelo nos recortes seguros, sem marcar implantação,
  ingestão ou carga concluídas por haver bibliotecas/testes. Qualquer estado fora
  do perfil continua preservado e erro, nunca descartado silenciosamente.
- Dados sintéticos só em DEV/testes isolados, sem fallback no caminho real ou
  seed em produção. Histórico real exige resolver o lookback antes da admissão.
- Segurança, identidades/permissões, custódia e preservação não são adiadas.
  Migração/deploy/ativação precisam seus próprios guards; recuperação10 por último.

Primeiro incremento dessa direção: [consulta de usuários da rede no Dash](network-users.md#consulta-no-dash--recorte-funcional-somente-leitura),
independente de dados de vendas; sem criar convites, alterar grants ou inferir
vendedor ERP. Publicado no piloto em28/11/2026 somente com novo Dash/edge;
QG/API/PG/custódia preservados. HTTPS/assets e exigência de login conferidos;
operador confirmou listagem/atualização autenticada em28/11/2026. Aceite só
desse recorte, não gestão completa de usuários, números ERP ou itens6–10.

## Fase 2 — Dados MariaDB, conferência e recuperação completa

6. [ ] Concluir o mapeamento dos dados MariaDB para o contrato definido —
   [homologação em execução](linxbig-mapping-homologation.md), sem aprovação implícita de regras pendentes.
7. [ ] Desenvolver a extração necessária para preencher o PostgreSQL.
   Em execução: [diagnóstico local do agente Windows](agent-source-diagnostic.md),
   com senha interativa, sessão RO/RR e validação restrita de privilégios/catalogo.
   Novo incremento: [captura bruta local limitada + Parquet/SQLite](agent-local-capture.md),
   com CLI assistida, EOF/fechamento confirmado, inspeção/abandono explícitos sem
   apagar bruto/reiniciar sequência e nova captura em snapshot separado. Formato
   local experimental; `capture-local` permanece sem envio/coleta de produção.
   [Transferência durável e primitiva DPAPI](agent-durable-transfer.md) agora têm
   [integração assistida de configuração/pareamento/CLI](agent-managed-state.md):
   chave original selada antes do pareamento, vínculo conferido, token em memória,
   captura→selagem→preparação/envio e reconciliação explícita. Serviço SCM parcial
   somente para fila preparada, testes nativos e MSI de laboratório amd64/386;
   [journal de atualização, aplicação/rollback e saúde local](agent-update-journal.md)
   disponíveis com staging protegido, download autenticado em biblioteca e CLI
   assistida vinculada à instalação original. Handler SCM LocalSystem aplica planos
   previamente preparados e faz rollback somente após falha positiva de saúde;
   adaptador ainda não exercido em serviço real. Sem instalação validada, scheduler
   completo, integração de sessão/descoberta do alvo ao download/serviço ou OTA completa.
   [Logs JSONL rotacionados](agent-operational-logs.md) integrados aos dois handlers,
   sem texto livre/segredos, até14datas e50MB agregados; layout sidecar temporário
   preserva compatibilidade dos inventários v1 no rollback. Logs não são heartbeat.
   [Canal observacional autenticado v1](agent-observation-channel.md): GET de
   configuração/clock PostgreSQL, heartbeat mínimo e CLI original assistida;
   sessão em memória compartilhada entre presença/fila preparada no handler SCM,
   heartbeat inicial confirmado antes de Running e Stop com quiescência.
   Não é aceite instalado: testes usam canais SCM simulados e TLS sintético.
   [Telemetria de recursos v2](agent-resource-telemetry.md): Windows/disco/spool,
   null para não observado e snapshot atual fonte migration31; sem aplicação em
   banco existente. API v2 precisa estar pronta antes de instalar o build novo.
   [Relógio MariaDB assistido](agent-source-clock.md): preflight RO/RR, NOW/UTC
   na mesma instrução, concordância pinada e rollback positivo; sem fonte real
   acessada, serviço/scheduler ou seleção automática de janela.
   [Verificação do conector candidato assinado](agent-signed-connector.md):
   envelope fechado, raiz Ed25519 do consumidor, seleção/pins/compatibilidade e
   bytes exatos perfil/SQL; biblioteca inerte, sem discovery/highwater/ativação.
   Captura/conector/comandos permanecem desabilitados; clock PostgreSQL não substitui ERP.
   Assinatura aprovada é gate da distribuição, não de programação/testes.
8. [ ] Implementar recepção, tratamento e carga idempotente no PostgreSQL.
   Em execução: [receptor bruto autenticado e isolado](raw-receiver.md), com
   reserva durável, tentativa única, consulta/reconciliação após falha e ensaio
   spool do agente → TLS → PostgreSQL/arquivo sintético. Não publicado; sem
   wire homologado, serviço completo, tratamento ou carga analítica. Transferência
   tem ensaio TLS/PG e CLI/DPAPI nativa com perdas de confirmação; recibo bruto
   nunca habilita carga/exclusão. Distribuição Windows exige assinatura aprovada;
   sua ausência não impede desenvolver os recortes independentes restantes.
9. [ ] Conferir os dados nas telas, reconciliando as três lojas.
10. [ ] Backup e recuperação coordenada de bancos + chaves + credenciais.

**Reordenação solicitada pelo operador:** o trabalho coordenado completo foi
retirado do item 5 e movido para o último item da Fase 2, após a conferência das
três lojas. Permanece pendente: inclui consistência do conjunto, cópia externa e
restauração isolada demonstrada. Na Fase 1 permanecem proteção/preservação das
chaves, projeções restritas e backups básicos criptografados; não adiar esses
cuidados nem tratar a mudança de ordem como prova de recuperação ou aceite dos
riscos de perda do host/RPO/RTO. A numeração é a deste plano, não a dos 500 IDs
do backlog geral, que permanecem inalterados.

## Estado da execução

**Itens 1–2 comprovados localmente para Meu desempenho e Minhas metas.** Foram
lidos seus HTMLs, a especificação Dash e o React existente. A
[matriz tela → schema](../design/dash-data-model.md) registra campos, grãos,
ausência e reutilização de controle. A migração tenant `00002_dash_read_model.sql`
cria 12 tabelas vazias, sem seed. Foi validada primeiro em schemas descartáveis
locais; em 27/11/2026 foi aplicada ao primeiro tenant real da VPS, também vazio.

Os testes cobrem atualização 1 → 2 sem perda de fixture, idempotência, login
restrito, isolamento entre redes, FKs por loja, custos ausentes, vendas negativas,
NULLs nas chaves agregadas e rejeição de metas inválidas/NaN. Apenas as expectativas
de versão dos testes antigos mudaram de 1 para 2; permissões e timeouts não foram
aumentados. Go unitário e as três suítes de integração executadas separadamente
passaram. Uma execução agrupada anterior terminou por timeout em auth, sem causa
reproduzida na execução diagnóstica; sua evidência foi preservada.

**Primeiro tenant novo da VPS em v2**, preparado por fila auditada, sem upgrade
silencioso de tenants persistentes DEV/parceiros. Control 00024/plataforma 00001;
[estado atual, projeção e API pilot-dash](pilot-dash-first-tenant.md).

**Item 3 comprovado localmente:** o [backend pessoal](dash-read-api.md) fornece
indicadores, série mensal e metas com escopo da sessão, decimais exatos e estados
reais de cobertura/validação. SQLC, cliente gerado, isolamento PostgreSQL, HTTPS,
Go unitário e lint passaram. O leitor explícito de credenciais projetadas não é
um fallback de desenvolvimento nem a conclusão da custódia/deploy de produção.
**Item 4 comprovado localmente:** o [workspace Dash/API](dash-web.md) usa a
sessão real e o cliente gerado, sem valores demo no caminho real. São 147 testes
Vitest e 35 Playwright/Chrome passando, além de typecheck, lint, build e auditorias.
A build de produção foi verificada sem o conteúdo demo. O navegador usou API
interceptada sintética; a integração Go exerceu HTTPS → autenticação → manager →
PostgreSQL real restrito, inclusive falha de leitura real retornando 503. Nenhuma
dessas provas representa acesso público autenticado ou conferência ERP.

**Item 5 concluído no recorte de publicação — 27/11/2026, 13:48 UTC.**
O operador confirmou login e abertura de Meu desempenho/Minhas metas em resposta
à solicitação dessas duas verificações. Conferência somente leitura encontrou
um evento auth.login e uma sessão tenant válida do cliente legitimamente ativado.
Um grant network_admin separado do QG, quota 1/15, três lojas ativas, sem outra
rede/papel de plataforma/vendedor. Emissão/consumo auditados; não houve sessão
fabricada ou leitura de credenciais. [Aceite e limites](first-network-admin.md).

API/edge/PG saudáveis, mesmas imagens/instância, custódia/pins/credenciais/projeções
originais preservados. Novas cópias básicas individuais control/analytics em
database-backup-first-admin-login-v1, criptografadas no mesmo host e sem apagar
anteriores. Oito checks públicos HTTPS passaram novamente sem credenciais.
A política comercial/MFA vigente permaneceu inalterada; MFA obrigatório da
plataforma preservado. CNPJ por loja, America/Sao_Paulo e Essencial/90 minutos
mantidos. Não foi habilitada fila DEV, cobrança ou coleta por configuração.

**Fase 1 do piloto concluída; itens 6–10 pendentes.** O aceite é de acesso e
navegação autenticada com ausência verdadeira de vínculo/dados, não de indicadores
ou reconciliação ERP. Administrador não é vendedor; nenhuma associação foi inferida.
As 12 tabelas analíticas seguem sem carga e não há dispositivos ativos. Não é
conclusão do produto inteiro/500 IDs. Recuperação coordenada/offsite/restauração
demonstrada continuam exclusivamente no último item, 10.

### Histórico técnico — subpassos anteriores ao aceite de 13:48 UTC

**Preflight histórico, anterior à instalação.** O [preflight da VPS](pilot-vps-release.md)
passou em 27/11/2026, 00:04 UTC: só havia a entrada web conhecida, sem containers API/PG,
com aproximadamente 41 GB de disco e 1505 MiB de memória disponíveis no instante
observado. A inspeção foi somente leitura, com host pinado e sem forwarding;
não houve deploy, alteração de acesso ou importação de custódia local.

**Decisão do operador registrada:** custódia nativa VPS aprovada e backups
criptografados inicialmente em pasta privada na própria VPS, conforme
[ADR0022](../adr/0022-native-vps-custody-and-local-backup-staging.md). A
[tela de download no app — BKPDL-01](backup-download.md) é demanda registrada,
ainda não implementada. Pasta local não comprova cópia externa; download manual,
retenção e restauração ainda precisam de execução/evidência. Os adapters e o
perfil de runtime/readiness passaram localmente; PostgreSQL e a inicialização
real de custódia já foram aplicados. API pilot-dash, Essencial/rede e três lojas
estavam na VPS; naquele checkpoint primeiro acesso e aceite do cliente ainda
pendiam. O acesso/navegação foram aceitos às 13:48 UTC, conforme estado acima.
Sem dados ERP carregados ou fallback sintético.

**Subpasso concluído localmente:** o [leitor de chave VPS](vps-custody.md) exige
projeção privada, propósito, versão e digest fixados, sem criação/fallback; testes
Linux e regressões Vault/DEV passaram. O adapter do provisioner com namespace
exclusivo e o perfil pilot-dash sem ingestão/Blob também passaram nos testes;
o gerador MFA exclusivo e os comandos de inicialização agora também passaram
em PostgreSQL descartável, com [pin imutável](production-key-initialization.md);
as [projeções assistidas](runtime-projections.md) passaram em fixtures com banco
e mount read-only real. PG/chave original/namespace/projeção auth já foram
aplicados na VPS; recuperação completa e mounts/API ainda pendem; [lista dos subpassos](pilot-vps-release.md#progresso-dos-subpassos-do-item-5).

**Novo subpasso local do item 5:** [Compose e PostgreSQL privado](pilot-private-postgres.md)
com redes internas, operadores efêmeros, limites de memória/pools e projeções por
arquivo. O ensaio real descartável comprovou SCRAM, proibição de superusuário TCP,
restart preservado e recusa de namespace/estado incompleto. A imagem-base recebeu
correções antes do scan. Depois foram executados preparador real, instalação PG,
migrações, inicialização da chave MFA/namespace, projeção auth e cópias age básicas;
[estado real e lista pendente](pilot-vps-installation.md). Nenhum usuário, tenant,
API ou novo edge foi publicado; o bootstrap administrativo exige o operador.

Para avançar sem presumir layouts, o primeiro incremento usa as duas telas com
HTML disponível. As demais necessidades estão inventariadas, mas seus HTMLs
`Dash-*.html` não foram encontrados nas referências extraídas: obter as fontes
antes da implementação visual correspondente. Não declarar todo o catálogo Dash
concluído por causa deste recorte.

**Backup, incremento local:** chave pública real conferida e [captura criptografada](encrypted-backups.md)
implementada/testada; pg_dump → age → pg_restore preservou decimais/NULL/zero em
PostgreSQL descartável Linux sem rede. A privada real permanece fora do agente;
o operador concluiu a decriptação do probe e seu registro público foi conferido
contra o artefato, sem acesso à identidade privada pelo agente. Backup/restauração
do conjunto de produção e cópia externa não foram realizados. Existem agora
cópias básicas criptografadas de credenciais/chave MFA/namespace no mesmo host.

## Avanço offline da Fase 2

Com MariaDB temporariamente indisponível, foi autorizada execução contínua dos
trabalhos independentes da base. [Preparação offline](offline-sales-ingestion.md),
ADR0030: contrato estrito de anúncio v1, materialização canônica exata por chunk e
conservação imutável/integridade do bruto Linux, testados só com dados inventados.
O incremento seguinte, [autenticação isolada](device-authentication.md)/ADR0031,
implementa consumidor, desafio/token, revogação revalidada e subrouter HTTP opt-in,
com cliente OpenAPI/TLS/PostgreSQL reais descartáveis. A [gestão QG de dispositivos](device-administration.md)
acrescenta consulta/UI/revogação autorizada, mantendo auditoria/locks mesmo com
suspensão. A [custódia de assinatura](device-signing-custody.md)/ADR0033 acrescenta
original/cópia cifrada, pin/projeção e configuração fechada, só em fixtures.
O [ingresso isolado](device-ingress.md) acrescenta limites pré-parse, concorrência,
conexões e deadlines reais, também somente em fonte/fixtures, sem ativação.
A [limpeza agendada](device-maintenance.md) acrescenta passe atômico limitado,
relógio DB/skip-locked e observação agregada, somente em fonte/fixtures.
A [confirmação positiva da chave original](device-pair-state.md)/ADR0034 acrescenta
consulta assinada e cliente sem rematrícula, propósito imutável de desafio 00029.
O [transporte HTTPS restrito](device-client-transport.md)/ADR0035 fecha origem,
TLS/limites e recusa redirects/proxy/cookies/replay de POST, somente em fixtures.
Migrations 00025–00029 somente no fonte/fixture, nunca aplicadas ao piloto.
**Não conclui itens 6–8**: faltam custódia real/wiring operacional de device auth,
operação/alertas da limpeza e integração da confirmação incerta no agente/UI,
agente, recepção pública/fila, Parquet/mapeador e
transação/reagregação analítica. Sem SQL ERP aprovado, seed, mudança de permissão/
custódia ou deploy reais; control24/tenant2 publicados permanecem preservados.

O complemento do passo6 confirmou cancelamentos que atingem originais fora da
janela recente, inclusive além de30dias, e lookup indexado por referência reversa.
Isso elimina janela fria fixa como garantia de correção, mas não implementa CDC,
cancelamento parcial ou substituição autoritativa de janela. Ver
[limites e consequências](linxbig-mapping-homologation.md#31-cancelamentos-tardios-janela-fixa-é-insuficiente).
O horário local da loja está confirmado; não é nova pergunta pendente.
A investigação de [CMV](linxbig-mapping-homologation.md#32-custo-históricocmv-candidatos-lacunas-e-conflitos)
completou o dia de amostra nas três lojas e encontrou custos ausentes/conflitantes,
sem agregado nativo de referência naquele dia. Não aprova valuation, cobertura
mensal ou fallback. Falta identificar o relatório/método oficial de custeio;
CMV permanece indisponível e o item6 aberto.
Os [ensaios de mutação/consistência](linxbig-source-consistency.md) já reproduzem
perda, duplicação e contagem correta com chaves erradas sob paginação mutável.
Snapshot numa mesma transação passou nos cenários sintéticos, mas não escolhe
isolamento/retomada/geração para produção nem implementa o worker. O item6 segue
parcial; a referência funcional de CMV permanece pendente em paralelo.
A [proposta de gerações](read-generations.md)/ADR0036 separa integridade das partes
de autoridade de aplicação. Um inspetor puro está implementado/testado, mas não
há sequência/registry duráveis, snapshot, novo wire ou loader ativados. Não marca
os itens6–8 concluídos. O [ledger em laboratório](read-generation-ledger-experiment.md)
agora testa ordem/replay/atomicidade e perda de ACK real de COMMIT no PostgreSQL
scratch; não registra gerações ou efeitos no piloto e não é migração de produção.
O [preflight físico Parquet](parquet-envelope.md)/ADR0037 verifica bytes e envelope
do bruto conservado, não linhas/schema ou completude. Nenhum desses módulos
ativa recepção ou fecha os itens6–8.
O [decoder físico experimental](../../experiments/parquetdecode/README.md) acrescenta
contagem realmente decodificada e validação de schema primitivo em worker scratch
limitado; não é schema/mapeamento ERP, supervisão de produção ou ObservedPart.
O [DECIMAL físico exato](../../experiments/parquetdecode/DECIMAL.md) desse módulo
valida também P/S/storage e magnitude assinada de cada valor, não rescale/aritmética
de destino, CMV ou schema real aprovado.
[storetime](../../internal/storetime/README.md)/ADR0038 implementa a resolução
pura do DATETIME(0) local aprovado, com data civil, UTC e recusa de gap/fold/datas
inválidas. Falta integração de driver/mapper/quarentena; não fecha o passo6.
[salesbatch.DeriveAmounts](../../internal/salesbatch/README.md) já deriva valores
exatos/escala4 sem rounding, com composição sintética horário→valores→resumo e
correção da borda ano civil/UTC; não é mapper/schema/CMV nem pipeline real.
O [kernel soldcore candidato](../../internal/linxbig/soldcore/README.md) agora liga
metadata fonte conferida/filial esperada/chaves/hora/valores sob o predicado sold
estrito. Rejeita demais estados, não os classifica ou descarta; não gera Item
completo/schema/SQL/driver/registry/autoridade e mantém o passo6 parcial.
Construtor agora exige CheckMetadata→CheckedShape para declaração exata de
11colunas/tipos/NULL/PK sem extras; Candidate carrega fingerprint. Guard puro não
atesta catálogo vivo/freshness/conexão nem substitui adapter/range/presença/drift.
ProjectValues já integra valores fonte nomeados/NULL/ranges antes de casts com o
kernel e foi conferido nas páginas ERP REAIS privadas conservadas das três lojas,
contra agregados SQL independentes guardados. Não é snapshot atual, Item completo
ou carga. Homologação live adicional parou antes do SQL por indisponibilidade do
acesso Windows ao volume/configuração original ([71](https://github.com/tomfonseca/crmf2026/issues/71)); sem restart/remount/reimport.
Fechamento funcional depende das decisões/evidências [70](https://github.com/tomfonseca/crmf2026/issues/70) e CMV57. Na retomada, arquivo host voltou, mas2SELECTs de metadata e sondagens readonly
mostraram árvore divergente no daemon/container; naquela tentativa, gate SQL
fechado/71 aberta, sem repair/restart/remount. Posteriormente, recuperação
específica autorizada preservou as duas árvores, corrigiu mounts e reabriu a
instância original;71 foi encerrada. Acesso é estado runtime privado: consultas
novas ainda exigem gate vivo, não reuso da autorização de reparo ou disponibilidade
permanente presumida. ResolveWindow agora fecha os limites temporais inclusivos/
semiabertos do item6, com recusa DST nos dois endpoints e sem presumir24h/dia;
continua sem captura live, calendário de metas ou autoridade de cobertura.
Operador solicitou execução contínua, sem issues por incremento: registrar impedimentos e só abrir issue de conclusão quando TODO o item6 estiver completo.

## Regras das duas fases

- O schema nasce do contrato das telas, não de cópia das 2.383 tabelas do ERP.
- Usar a investigação existente na fase 2; não recomeçar do zero nem considerar
  custo, metas, completude/cursor ou outras hipóteses já homologadas quando não foram.
- A Fase 1 sem carga retorna `not_received`/indisponibilidade verdadeira, não
  venda zero, usuário fictício, alerta de loja offline inventado ou dado demo.
- Fixtures sintéticas apenas em testes isolados; nada de seed analítico manual
  em ambientes reais para aparentar a conclusão do pipeline.
- Concluir a Fase 1 não significa que dados ERP ou o piloto foram aceitos.
- Autenticação, MFA vigente, escopo de lojas, schemas/roles, custódia e proteção
  básica dos backups continuam obrigatórios para a publicação; preservar operador,
  passkey, chaves e volumes. O ensaio coordenado completo fica no item 10.
- Sem cobrança ou obrigação de terminar QG completo, OTA/MSI e módulo comercial.
- Referências privadas e a identificação dos parceiros não entram no Git.
- O histórico do Essencial é lookback a partir de hoje, não apenas tamanho do
  filtro. Em novembro/2026, os seis meses salvos não incluem janeiro–abril/2026.
  Antes da conferência histórica na Fase 2, tratar esse conflito por decisão e
  operação auditada autorizadas; não ampliar plano/override por SQL ou mudar o
  relógio para fazer o aceite passar. Não foi aplicada exceção neste checkpoint.
- A cópia ERP mantém autorização somente leitura e recorte janeiro–abril/2026,
  sem maio; coleta em campo requer o procedimento autorizado por loja.
- Mudanças de schema são forward-only; nenhuma migração aplicada é reescrita.

</details>

10/12/2026: trabalho extra aprovado pelo usuário, "Só consulta e API, sem agente": [`GET /v1/dash/today`](../data/dash-hoje.md).
