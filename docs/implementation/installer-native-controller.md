# Instalador: controlador, adoção e executores nativos

## Estado e limites

Incremento de **fonte e fixtures**, não entrega de instalador operacional.
A prévia v4 aprovada permanece uma aplicação independente, simulada, sem
adapters administrativos. A entrega em Downloads não foi substituída.

| Passo solicitado | Implementado neste incremento | Ainda necessário |
|---|---|---|
| Controlador/UI e retomada | Controller/window e agora `JourneyWorkerBackend`, `JourneyNativeWorker`, `JourneyWorkerCodec`; transporte nativo fechado, ator original retido e journal/planos | Autoridade/host ligados em candidatos internos; falta entrada pública/elevação e retomada do staging original do loader |
| Updater antes do agente | Registro/início nativos e CLI fechada, protegidos por admissão de editor e despacho único | Orquestrador em fonte e MSI files-only compilado; integrar loader/staging e ensaiar em destino limpo |
| Identidade original | Adoção formal in-process, mesmo UUID/device/tenant/store/chave, novo ciphertext e namespace de agente | Integração ao backend/pacote e aceite sob as contas dos serviços |
| Senha e teste real | PasswordBox → SecureString → frame binário/EOF por handles herdados; worker fechado chama diagnóstico real e repete antes da adoção | Vinculação na entrada operacional empacotada e teste autorizado com credencial real |
| Confirmação final | Fonte para prova do processo/conta/imagem, diagnóstico de startup e resposta de presença autenticada, sem confundir Running com readiness | Execução sob contas reais e confirmação local/central ponta a ponta |

Não afirmar que os cinco passos estão concluídos. `IJourneyBackend` agora tem
adapter concreto em fonte e biblioteca compilada. Os testes novos passam por
processos/stdio reais, mas com autoridade explicitamente sintética e worker Go
de framing sem efeitos. O incremento de [pacote/host](installer-package-entry.md)
ligou autoridade concreta e EXEs internos; não homologou a distribuição ou o
ingresso público. O loader continua de inspeção, sem promoção operacional.
Ver [ponte e orquestrador](installer-worker-bridge.md) e o incremento posterior de
[entrada nativa/recuperação pré-handoff](installer-native-entry.md).

## Identidade e origem dos dados

`managed.AdoptOriginal` cria somente um namespace novo e protegido. Recebe a
chave original em memória dentro do worker privilegiado; nunca importa chave via
CLI/arquivo/ambiente, copia ciphertext, adota raiz existente ou faz novo pairing.
`VerifyOriginal` reconcilia UUID, identidade, perfil e chave pública no destino.

`bootstrap.Profile.destination` guarda a cópia privilegiada da resposta de
prevalidação HTTPS validada: filial numérica, timezone, intervalo e identidade.
Não é uma assinatura central nem um grant renovável. Perfis antigos sem esse
campo continuam legíveis, mas **não podem inventar esses dados na adoção**.
Filial/timezone/intervalo do agente devem coincidir com esse destino, não com
campos editáveis. Alteração posterior da política central não é autorizada pela
cópia histórica; pairing/contratos centrais continuam obrigatórios.

## Planos públicos duráveis para retomada

`JourneyPlans`/`installer-plans/v1` mantém no journal o plano original do updater,
o perfil público do agente e seu plano de serviço/versão. Os comandos internos
`bootstrap-plan-bind-updater`, `bootstrap-plan-bind-agent` e
`bootstrap-plan-bind-agent-service` gravam cada vínculo uma única vez, nas etapas
permitidas, antes do respectivo efeito. Chamadas idênticas não alteram revisão;
mudança de raiz, perfil, hash, versão ou trial é recusada.

Uma instalação nova opta nesse vínculo **antes da primeira intenção**. Journal
legado já iniciado permanece legível, mas não ganha planos por upgrade tácito.
Depois de vincular, toda intenção deve corresponder ao digest do plano original;
`save/load` também recusam contradições. Inspeção devolve os planos e cópia do
destino central para a UI recompor dados públicos, sem reler/pedir segredo.
O record continua limitado, agora a 32 KiB para incluir esses dados tipados.

Planos/inspeção não demonstram quiescência do ator original nem readiness. A
CLI com fixtures nativas prova persistência/reabertura, **não** que o backend
WPF→worker/pacote esteja pronto ou que uma tentativa incerta possa ser repetida.

## Despacho e efeitos

Novas intenções registram `dispatch_version:1`. `ClaimEffect` grava `attempted`
antes da chamada nativa. Uma intenção já consumida, inclusive após reabertura,
interrupção/retomada ou resposta perdida, não pode despachar novamente. Intenções
históricas sem essa versão não ganham permissão de execução por upgrade.

Os comandos `bootstrap-service-register` e `bootstrap-service-start` consomem o
claim **internamente**: o controlador não deve pré-consumi-lo e então repetir a
chamada. O mesmo vale para `bootstrap-agent-adopt`. Resultados nunca resolvem
implicitamente a intenção nem avançam a etapa. `ResolveEffect` continua sendo
registro de evidência do chamador privilegiado, não verificador dessa evidência.

Registro usa somente CRMFUpdater/CRMFAgent, own-process, demand-start, contas
fixas e SID de serviço previsto. Não substitui nem apaga serviço existente,
configura recuperação, concede grants ou faz Start como efeito do registro.
Início emite um Start, sem Stop/restart/kill/retry. Reconciliação é separada.
Arquivos devem estar previamente preparados pelo pacote confiável; a
orquestração durável está implementada em fonte, mas a entrada pública/
staging/elevação ainda não a libera operacionalmente.

Admissão preserva o WinTrust/pin original e mantém o arquivo admitido aberto.
Pin ausente recusa antes do claim e antes de abrir SCM. TD-WIN-001 continua
adiada; desenvolvimento/fixtures não exigem compra, e execução/distribuição
operacional não recebe bypass, certificado LAB ou confiança substituta.

## Segredos e prova de startup

No modo operacional de `JourneyView`, código e senha não entram em `draft`,
`JourneySnapshot`, journal, planos ou hashes. O código é copiado como
SecureString; a senha usa PasswordBox nativo e SecureString. A view/controller não lançam comandos, serializam segredos ou simulam progresso
por timer. O backend nativo separado lança somente o worker admitido com comando
fechado e frame secreto binário; não usa shell.

`bootstrap-database-test` recebe apenas senha pelo frame Password/pipe-v1 e
fecha a lease do updater antes do diagnóstico limitado. Teste administrativo
não afirma acesso sob a conta real. O comando de adoção repete o diagnóstico
com a mesma senha em memória antes de consumir o efeito e protegê-la.

O agente iniciado com `--update-trial` conserva o diagnóstico RO existente e,
após a primeira resposta de heartbeat autenticado, grava `startup_confirmation`
antes de anunciar Running. O registro contém somente identidade, versão,
trial, PID/stamp, versão da configuração e horário do servidor; nenhum token,
senha, chave ou amostra de configuração. Não é recibo central assinado.

A leitura de readiness cruza o StartAgent original, plano/hash, editor,
configuração SCM, imagem e token **reais** do processo, PID/criação e essa
confirmação protegida. Confere novamente SCM/processo. Não inicia serviço,
desencripta segredo, consulta ERP, envia heartbeat ou arma captura. Observações
passivas de `serviceproof` continuam com flags de autoridade falsas.

O controlador não libera a janela/guardas por uma exceção ou timeout: exige
quiescência positiva do ator original. Ausência de serviço/raiz não prova essa
quiescência. O backend concreto retém o processo/guardas após timeout e observa a mesma
invocação. Para uma sessão anterior também exige a prova da lease independente
do executor nativo; saída do inspector isoladamente não basta. Integração da
entrada/autoridade do pacote e homologação de crash/staging continuam pendentes.

## Parada lógica: corrida reproduzida e corrigida

A validação ampliada encontrou uma corrida real na fixture do serviço: Stop
podia cancelar `spool.Open` depois da validação do estado pareado. Esse erro
indistinto ativava a proteção de custódia incerta e o fechamento retornava falha,
mesmo sem captura, envio ou corrupção. Probes temporários confirmaram falha de
fechamento do Store, não de log; foram removidos após o diagnóstico.

O teste determinístico cancela exatamente antes do Open real do spool existente.
A correção conclui **somente essa verificação local** sob contexto independente
com orçamento de 5 s. Depois reconsulta o cancelamento original, fecha o spool e
não inicia autenticação/envio. Inspeção/transferências continuam com o contexto
original. Erro real/desconhecido de storage/close ainda conserva o fence; não foi
reclassificado como sucesso/cancelamento. Não é hard timeout de syscall Win32.

Regressão red→green executada e 80 repetições da parada lógica passaram depois
da correção. São canais SCM simulados, TLS sintético e custódia/SQLite nativos em
raízes próprias, **não** controle de serviços deste PC. Evidências privadas em
`.tools/installer-backend-v1/`, com validação final em `validated-01/receipt.json`:
testes/vet dos cinco pacotes, builds agent/updater amd64/386, suites bootstrap e
cmd/agent 386 **executadas**, bootstrap Linux isolado e regressão WPF passaram.

## Validação executada e pendências humanas

Evidência local privada: `.tools/installer-adoption-v1/validated-03/`.

- Testes Windows amd64 e vet: managed, bootstrap, serviceproof, cmd/agent, cmd/updater.
- Builds agent/updater amd64 e 386; **não instalados nem executados operacionalmente**.
- Bootstrap 386: binário de teste compilado **e executado**.
- Bootstrap Linux: suite executada em container sem rede, read-only, não root,
  sem capabilities, apenas binário próprio montado e tmpfs para fixtures.
- WPF: quatro casos executados de entrada protegida/controlador com backend
  sintético; host operacional compilado, sem aceite visual/native-hit-test novo.
- Seis testes Python da prévia e `git diff --check` passaram.

O primeiro fixture Linux usava Interrupt em fase initialized, que corretamente
recusa a operação. O teste foi corrigido: recusa no caso não pareado e caso
pareado sintético separado para demonstrar que resume não reseta o fence.
A política real não foi enfraquecida. Falhas anteriores foram preservadas.

Não houve instalação/start/stop de serviços CRMF, acesso à identidade protegida
instalada, novo código real, teste ERP real, captura ou publicação central neste
incremento. Testes nativos usaram DPAPI/ACL em raízes temporárias próprias,
EventLog/nome aleatório ausente e token/imagem do próprio processo de teste.
Isso **não** aceita acesso sob NT SERVICE\\CRMFAgent ou LocalSystem.

Antes do ensaio real é necessário destino Windows localmente limpo: os nomes
SCM são globais. Isso pode exigir outra máquina/VM ou uma limpeza local com
**autorização separada**, preservação protegida e confirmação independente.
O estado atual do destino é runtime; consultar as evidências locais, sem
reutilizar helpers de instalação/limpeza já consumidos. Credenciais reais,
quando necessárias, devem ser fornecidas localmente no canal protegido,
nunca em chat/argumentos/ambiente. Limpeza Windows não revoga automaticamente
vínculo central nem autoriza grants, source-clock, piloto ou captura.
