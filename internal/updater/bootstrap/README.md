# Bootstrap independente do updater

Implementação **do lado do updater** para a nova jornada de instalação. Não promove
um instalador operacional e não migra instalações existentes. O modo serviço
autônomo permanece separado dos comandos explícitos do worker privilegiado.

## Limite de integração

O pareamento e a prova de vínculo usam os contratos existentes de identidade de
device. O heartbeat abaixo possui cliente e implementação central em fonte,
com integração HTTPS/PostgreSQL exercitada em fixture descartável. O suporte
central foi publicado separadamente, com autorização, em01/12/2026: control34,
`DEVICE_INSTALLER_V1=1` e três rotas explícitas. Isso **não comprova o instalador
operacional nem o serviço Windows sob a conta real**; veja
[`docs/implementation/installer-central-protocol.md`](../../../docs/implementation/installer-central-protocol.md).
Sem resposta válida desse contrato, o updater preserva a tentativa, informa
`central_contract_unavailable` e **não confirma heartbeat nem readiness**.
Nunca faz fallback para o heartbeat de agente.

## Executores explícitos do instalador — fonte em integração

Há adoção original in-process, fence de despacho único, teste RO de banco por
pipe, registro/início SCM fechados e observação de readiness por token/PID/stamp
mais confirmação protegida de startup. Não são ações autônomas do serviço.
Admissão de editor continua obrigatória para comandos de escrita SCM; pin vazio
recusa antes do claim. Não existe backend operacional WPF→worker integrado nem
aceite sob as contas reais. [Fonte, validação e limites](../../../docs/implementation/installer-native-controller.md).

## Responsabilidades do modo serviço de bootstrap

- Cria identidade Ed25519 antes de qualquer configuração de MariaDB.
- Guarda a chave com DPAPI de máquina, UUID da instalação e separador de domínio.
- Consome o código uma única vez, verificando o vínculo contra o destino esperado.
- Recupera pareamento incerto por prova da chave original, sem novo código/chave.
- Persiste etapas, interrupção, retomada, intenção de heartbeat e recibos inicial/final.
- Envia somente presença do **updater**, versão, progresso e inventário permitido.
- Não consulta ERP, cria usuários/grants, coleta vendas, abre portas ou controla
  serviços do agente durante o bootstrap, inclusive depois da etapa `complete`.

A adoção formal já existe em fonte em `AdoptAgent`/`managed.AdoptOriginal`, com
resealing, UUID/chave originais e raiz nova; a integração ao instalador ainda
está pendente. Não há exportação de chave/token/senha pela CLI nem cópia informal
de credenciais entre serviços. Filial/timezone/intervalo exigem a cópia original
do destino central em `Profile.destination`; perfil legado sem ela não inventa
esses dados.

## Planos da jornada e retomada da interface

`JourneyPlans` (`installer-plans/v1`) persiste somente os planos públicos originais
no mesmo journal. `BindUpdaterPlan` ocorre antes da primeira intenção;
`BindAgentPlan` e `BindAgentServicePlan` seguem os gates de presença/banco. Depois
disso `save/load` recusam efeito apontado a outro perfil, raiz, hash ou versão.
Vínculo idêntico é idempotente e legado iniciado não é promovido tacitamente.
A inspeção inclui planos e cópia do destino central, sem segredo nem autoridade
de replay/readiness. A integração concreta da UI ao worker continua pendente.

## Estado e retomada

O instalador fornece uma raiz **nova**, absoluta e exclusiva do updater. Nunca a
raiz do agente/spool, nem um descendente gravável pelo agente. A política atual é
System/Administrators, sem conceder acesso ao `CRMFAgent`.

Arquivos: `bootstrap.json` (destino/chave pública/hash do ciphertext),
`secrets.bin` (somente identidade protegida), `bootstrap.db` e `lease.lock`.
O SQLite usa journal DELETE e synchronous FULL. Não recria banco/arquivos ausentes,
não adota diretório existente e não apaga uma inicialização parcial.

Estado de vínculo: `initialized → pair_attempted → paired`. Após `pair_attempted`,
qualquer resultado inconclusivo exige prova de vínculo; nunca outro POST de
pareamento. Resposta com device/tenant/store diferente mantém a incerteza.

Etapas, após o vínculo:

`awaiting_database → database_verified → agent_registered → complete`

A primeira transição exige o primeiro heartbeat confirmado. As etapas seguintes
são **afirmações do instalador privilegiado**, que deverá executar os respectivos
testes reais antes de registrá-las. Não representam verificação de MariaDB/SCM
pelo updater nem autorização para atualizar/reiniciar o agente. Etapas não podem
ser puladas ou regredidas; uma transição já confirmada é idempotente.
`interrupted` bloqueia avanço, mas permite reportar a interrupção. Retomar só
remove esse bloqueio local: não repete efeitos externos.

Cada observação tem UUID, sequência e digest próprios. Há publicação durável antes
do único POST. Uma observação já tentada é apenas consultada. Confirmação positiva
encerra a pendência; ausência comprovada encerra aquela tentativa, permitindo uma
**nova** observação em chamada posterior. Timeout/404 genérico não autoriza replay.
O primeiro e o último recibos ficam persistidos e visíveis na inspeção; a primeira
confirmação também gera um evento durável. Eventos da instalação são
limitados a 4096; heartbeat não acrescenta eventos indefinidamente.

A lease é exclusiva durante cada operação. O serviço a libera entre ciclos para
o instalador registrar progresso. A CLI retorna código 3 somente na disputa de
lease, antes de efeito. O serviço só repete essa aquisição, de forma limitada por
contexto; não repete escritas de rede ou controles SCM incertos.

## Superfície do instalador

Em `cmd/updater/bootstrap.go`:

| Operação | Finalidade |
| --- | --- |
| `bootstrap-capabilities` | Consulta sem estado ou segredos |
| `bootstrap-prevalidate` | Código por `pipe-v1`, destino não consumido, sem criar raiz/chave |
| `bootstrap-service-observe` | Consulta nativa query-only com UUID original/plano público; sem abrir estado ou resolver journal |
| `bootstrap-init` | Nova raiz/identidade com perfil interno do instalador |
| `bootstrap-status` | Inspeção sem autenticação de rede |
| `bootstrap-pair` | Pareamento único, entrada secreta `pipe-v1` |
| `bootstrap-recover-pair` | Prova do vínculo original |
| `bootstrap-heartbeat` | Uma observação ou reconciliação da pendência |
| `bootstrap-advance` | Registra uma transição esperada/seguinte |
| `bootstrap-effect-intent` | Persiste uma intenção nativa de catálogo fechado, sem executá-la |
| `bootstrap-effect-resolve` | Reconcilia o UUID original com evidência independente |
| `bootstrap-interrupt` / `bootstrap-resume` | Registra pausa/retomada local |

Isso é protocolo **interno** para a futura UI do instalador, não uma jornada de
JSON/terminal para o usuário final. O perfil contém somente `origin`, `device_id`,
`tenant_id`, `store_id`, na serialização canônica declarada por `Profile` (espaços
permitidos). A origem HTTPS confiável vem do instalador; nunca do código. O device
esperado deve ser o reservado pelo QG, obtido pela pré-validação central quando
o contrato estiver publicado.
Códigos legados sem identidade previamente reservada não são adotados aqui.

`bootstrap-prevalidate --origin <origem-confiável> --input pipe-v1` não recebe
`--state`, código por argumento, arquivo ou variável. Retorna apenas o destino
não secreto; não cria identidade nem estende/consome o código. A validação não
substitui o pareamento e pode deixar de valer antes dele.

`bootstrap-pair` aceita exclusivamente um frame `setupinput.PairCode` em stdin
herdado do tipo pipe, com `--input pipe-v1`. O chamador entrega um frame completo
e fecha o escritor (EOF); não há argumento/variável/perfil/console alternativo.
Não guarda o código no progresso. Mensagens de erro são classificações fixas.

## Journal dos efeitos do instalador

O novo worker poderá usar `BeginEffect`/`ResolveEffect`, também disponíveis pela
CLI interna, antes de registrar/iniciar updater, proteger a configuração de banco
e registrar/iniciar agente. Isso não executa SCM, não concede elevação e não
substitui assinatura, verificação de editor ou testes reais dos adaptadores.

Cada intenção contém UUID, tipo de catálogo fechado e SHA-256 do plano público.
A conclusão exige o UUID original e digest da observação independente. Código,
senha, chave, ciphertext de credencial, saída arbitrária e hash de segredo não
pertencem a esse contrato. Os adaptadores devem construir observações tipadas,
sem dados secretos; um digest sozinho não prova saúde ou ausência.

Uma intenção pendente sobrevive ao fechamento/reabertura e bloqueia nova intenção,
pareamento inicial e avanço de etapa. Retomar não a apaga. O worker deve consultar
o efeito original: timeout/exit/falha não são prova de que nada ocorreu. Somente
`confirmed` ou `not_applied` com evidência positiva encerram a pendência. Uma nova
tentativa explícita após ausência positiva recebe outro UUID, mantém o mesmo
plano e conserva o histórico anterior. Até32 tentativas, sem pruning/reset.

Depois de optar pelo journal, avanço exige configuração de banco protegida,
registro e início do agente confirmados nas respectivas etapas. O primeiro
recibo central do updater continua obrigatório antes de prosseguir para banco.
São afirmações do worker privilegiado: adaptadores nativos e readiness positiva
sob conta real ainda precisam ser implementados/integrados antes da aceitação.

Registros antigos sem `native_effects` continuam legíveis pelo código novo, sem
reescrita automática. Binários antigos não reconhecem registros com esse campo;
não fazer downgrade/replay para contornar a recusa. Nenhuma instalação existente
foi convertida por esses testes. O serviço não passa a controlar o agente.

A falta de certificado Windows **não bloqueia desenvolvimento nem fixtures**.
Ela continua bloqueando distribuição/execução operacional aprovada. Nenhum
certificado LAB, import de confiança ou bypass de editor foi introduzido.

## Observação nativa sem efeitos

`internal/installer/serviceproof` implementa a observação tipada e a nova CLI
interna stateless. Ela confere configuração/estado SCM e hash do binário público
planejado, sem ler segredos, abrir esta raiz ou controlar serviços. Evidência
vincula UUID da tentativa e digest do plano; o controlador deve conferir também o
alvo da intenção durável. Nenhum resultado resolve o journal automaticamente.

`absent_now` não prova que o ator original encerrou ou que uma escrita incerta não
possa terminar depois; sozinho não autoriza `not_applied`/repetição. Running/PID e
conta configurada não provam acesso sob token real, banco ou readiness. Assinatura,
guardas do worker, adoção formal da identidade e UI operacional seguem pendentes.
Detalhes/limites e testes nativos query-only em Windows amd64/386 estão no
[README do observador](../../installer/serviceproof/README.md).

## Serviço Windows

`service` recebe **ou** `--bootstrap-state` **ou** o `--state` antigo, nunca ambos.
O serviço `CRMFUpdater` no modo bootstrap:

1. Valida a raiz/vínculo antes de criar logs ou acessar HTTPS.
2. Autentica com a identidade original, sem depender do agente/MariaDB.
3. Reconcilia eventual observação anterior sem replay e publica uma nova amostra.
4. Só anuncia SCM Running/readiness depois de recibo válido e fechamento do estado.
5. Observa novamente a cada 60 segundos; falhas interrompem o worker sem controle
   do agente, alteração de conta/ACL ou recuperação destrutiva.
6. Trata Stop/Shutdown com cancelamento e espera o worker encerrar.

O orçamento inicial é de 25 segundos, compartilhado pela validação e primeira
observação; não são dois períodos somados. Logs reutilizam JSONL privado,
rotacionado e limitado de `runlog`, com eventos fixos e sem erros HTTP crus.

**Conta mantida: LocalSystem**, como no executor atual. Não foi implementada
migração para conta dedicada: ela exige outro desenho de privilégios/custódia e
alterações do instalador. Não existe substituição de conta em runtime.

O modo antigo `service --state` continua sendo o executor de atualizações
explicitamente preparadas. O instalador futuro não deve habilitá-lo para uma
instalação incompleta. Não há promoção automática entre os modos, OTA inventada
ou relaxamento da admissão existente de releases.

## Contrato central: updater-heartbeat/v1

Cliente em `central.go`; DTOs compartilhados em `installprotocol`, contrato em
`api/ingest.openapi.yaml` e implementação central explicitamente opt-in:

- `POST /v1/devices/updater/heartbeats`: corpo `Heartbeat`; uma única tentativa.
- `GET /v1/devices/updater/heartbeats/{observation_id}`: somente consulta.
- Autenticação usa challenge/assinatura/token existentes do device. A configuração
  existente é lida apenas para conferir o vínculo e obter TTL relativo ao servidor;
  nenhum heartbeat de agente é enviado. Token fica só em memória, com prazo local
  monotônico conservador, sem confiança no relógio Windows para autoridade central.
- Resposta de sucesso: HTTP 200, `Receipt` com IDs, sequência, SHA-256 do JSON exato
  da amostra original e `server_time` UTC. A implementação central persiste a observação
  **antes** de emitir esse recibo, distinguindo updater de saúde do agente.
- Ausência: somente no GET, HTTP 404 com `absentReceipt` (`protocol`, `component`,
  `observation_id`, `device_id`, `tenant_id`, `store_id`, `absent: true`), emitido
  depois da consulta autenticada no escopo daquele device. Não é um 404 do roteador.
- Toda resposta reconhecida exige `X-CRMF-Updater-Protocol: 1`,
  `Cache-Control: no-store`, `Content-Type: application/json`, sem cookies ou
  content encoding. Objetos completos, sem campos extras/duplicados/aliases;
  ordem dos campos de resposta não importa. Limite de resposta: 4096 bytes.
- Cliente HTTPS com certificados verificados, origem/rotas fixas, sem proxy de
  ambiente, redirecionamentos, cookies, retry HTTP, conexões reutilizadas ou fallback
  de confiança. POST até 8192 bytes, headers até 8192 e deadline de 12 segundos.

A pré-validação não consumidora existe em fonte. A UI de acompanhamento da
central e a integração operacional completa do instalador/agente seguem pendentes.
A publicação central tem evidência separada; não foi deduzida apenas desses testes.

## Validação desta alteração

Foram adicionados testes de protocolo/TLS, segregação de heartbeat, vínculo de
recibo, journal/lease, pareamento incerto e retomada sem replay. As fixtures usam
identidades sintéticas. O vault portável é privado dos testes; os construtores
públicos não têm fallback de DPAPI.

Os testes unitários do pacote foram executados em Windows e, incluindo fixtures
de journal/lease, em Linux descartável sem rede externa. A integração do novo
handler com HTTPS/PostgreSQL e clientes reais também foi executada em fixture.
A suíte ampla de autenticação apresentou falhas em cenários de recepção raw;
isso não é uma aprovação da suíte completa. Consulte o documento do contrato.

Compilação, testes com vault sintético e integração descartável **não** constituem
aceitação de DPAPI/ACL/SCM/conta real Windows. A instalação existente e a central
em uso não são exercitadas por esses testes.
