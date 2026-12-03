# Jornada WPF → worker: ponte nativa e orquestrador

## Estado

Fonte implementada e fixtures executadas; **não é um instalador operacional
entregue**. A prévia aprovada em Downloads permanece separada. Não houve MSI,
registro/start/stop de produto, pairing, consulta ERP, alteração central ou
acesso ao arquivo aposentado neste incremento.

`installer/application/JourneyWorkerBackend.cs` implementa `IJourneyBackend`;
`JourneyNativeWorker.cs` lança somente `bootstrap-journey-step --package <plano>`.
`JourneyWorkerCodec.cs` traduz o contrato público fechado. A biblioteca completa
compila para x64/x86. O incremento seguinte ligou a autoridade concreta e o host
WPF em [candidatos internos de pacote](installer-package-entry.md), não em uma
entrada pública qualificada. O loader não promoveu sua inspeção a instalação.

## Transporte e lifetime

- Reutiliza `SetupSecret`: SecureString → buffers temporários zerados → CRMFSEC1.
- Um frame público CRMFJNY1 com JSON canônico ≤8192B, seguido por um frame de
  código/senha + EOF, ou somente EOF. Sem segredo em JSON, argv, env ou journal.
- `setupinput.Read` continua exigindo propósito/limite/UTF8/EOF exatos. Catálogo
  de ações fechado; flags de senha/código/root/force/retry/shell recusadas.
- Só três handles explícitos são herdados. O novo caminho usa ambiente fechado
  Windows/PATH/SystemDrive/TEMP/TMP, sem proxy/COMPLUS/DOTNET herdados. SystemDrive
  vem da pasta Windows retornada pelo OS, não do ambiente do pai. Streams e wrapper são
  alocados antes de CreateProcess para evitar perder um filho após falha de I/O.
- stdout é limitado a32KiB e stderr descartado/zerado; nenhum erro/saída bruta é
  exibido/salvo. Excesso/JSON inválido/saída não zero não viram sucesso.
- Timeout aguarda/observa a MESMA tarefa. Sem kill/cancel/relaunch. Invocação,
  handle do processo e admissão ficam em retenção forte independente do await.
  Falha de wait/close conserva quarentena; tarefa concluída sozinha não mantém
  seus antigos locals vivos, portanto os recursos também ficam em campos.
- Quiescência exige **handle atual encerrado + prova do executor original**.
  Um inspector encerrado pode ter encontrado uma sessão antiga ainda ativa.
  Falha/ausência de resposta não libera novas escritas nem fecha a janela como
  se aquela sessão tivesse terminado; uma inspeção posterior pode reconciliá-la.

A view/controller continuam sem shell, timers de progresso ou autoridade de
execução baseada em campos editáveis. A espera por timeout só observa um filho;
não avança a etapa nem repete um efeito.

## Executor original independente

`internal/installer/worklease` cria namespace novo privado e marker durável.
A lock nativa exclusiva permanece durante a ação inteira, inclusive intervalos
em que a lease do bootstrap é liberada para diagnóstico de banco. Reabertura
positiva da lock, não ausência de raiz/serviço/PID, demonstra que o titular
anterior não continua executando sob esse protocolo.

O hash é somente da configuração PÚBLICA canônica do pacote. É fixado na criação;
outro release/caminho/artefato não retargeteia a instalação interrompida. Intents
públicos de cada invocação e resultado de quiescência são CreateNew+flush, sem
pruning/reset. Uma chamada de Inspect não cria intent nem altera o journal.
Uma lacuna de resultado não concede replay no journal de efeitos do bootstrap.

As funções são síncronas: nenhum chamador pode liberar a lock antes de todo
escritor relevante terminar. O executor de MSI não usa CommandContext (não mata
Windows Installer por cancelamento). Falha nativa da própria espera conserva o
worker e suas guardas; exit não zero/3010 não é conclusão positiva.

## Orquestração nativa

`internal/installer/journey` + `cmd/updater/bootstrap_journey.go`:

1. Ingresso exige editor original/pin e token elevado; metadados ficam no staging
   privado original, com owner/ACEs somente Admin/SYSTEM. Não aceitar a política
   de fixture pessoal de `privatefs` como prova de custódia pré-UAC.
2. Roots resolvidas por Known Folder e catálogo fixo. Inventário novo usa somente
   connect/query-status SCM e leitura de MSI/roots; dúvida/instalação incompleta
   nunca vira instalação nova. Nada lê/restaura `CRMF-Retired-*`.
3. Prevalidação não consome código. Destino volta read-only e é conservado em
   bytes canônicos; metadados do banco vêm da reserva original, não da filial UI.
4. Prepare grava admissão do ator antes do MSI **files-only**, confirma hashes,
   cria bootstrap e vincula o plano original. Tentativa parcial sem bootstrap
   nunca faz novo MSI automaticamente. Não é uma solução homologada de rollback.
5. Registro updater → único Pair → StartUpdater. Claims são internos aos efeitos.
   ObserveUpdater precisa do Running/configuração/imagem originais **e** recibo.
6. Diagnóstico RO fecha somente a lease do bootstrap, não a do ator. Após sucesso,
   reabre/revalida perfil original, fixa plano público. Proteger repete diagnóstico
   com a mesma senha e faz adoção formal sem exportar chave/segundo pairing.
7. Registro do agente, avanço e StartAgent seguem intents/planos/trial originais.
8. Verify cruza imagem assinada, SCM, token/processo/PID/stamp reais, diagnóstico
   RO de startup e resposta de presença. Só conclui com recibo do updater para
   estágio complete. O installer não fabrica heartbeat substituto.
9. Reabrir journal complete não prova saúde atual: exige novo Verify. Observação
   pode reconsultar efeito já confirmado; despacho continua exigindo pending e
   fence original não consumido. Teste cobre que isso não concede outra escrita.

Pause precoce preserva namespace/intents mesmo antes de Pair. Resume reconcilia
originais e lacunas entre confirmação/avanço, sem usar ausência para repetir
CreateService/Start/adoção. Intenção consumida cujo resultado não é demonstrável
continua bloqueada para intervenção, não há rollback/repair/reset silencioso.

## MSI e entrada ainda pendentes

`installer/journey-files.wxs` instala **somente dois binários**, sem ServiceInstall,
ServiceControl, custom action ou componente ProgramData/credencial. Enquanto há
serviço CRMF, bloqueia instalação/reparo/remoção dos arquivos. Remoção operacional
precisa de procedimento específico; o pacote não deve apagar código de serviço
vivo. O incremento original só verificou o source estruturalmente. Depois, os candidatos
x64/x86 foram compilados/decompilados e suas tabelas/ACLs consultadas read-only;
**não assinados, instalados ou homologados**. Ver [pacote/host](installer-package-entry.md).

Autoridade concreta/pacote/entrypoint WPF agora estão ligados em candidatos
internos. Depois, a [entrada nativa separada](installer-native-entry.md) ligou o
caminho de staging e recuperação exclusiva pré-handoff. Agora há
[UAC/custódia e continuação no guardião vivo](installer-uac-resume.md) integrados em
fonte; assinatura/UAC/aceite real seguem sem homologação. O loader de
inspeção e helpers consumidos não são promovidos/reexecutados. O novo
`JourneyPublisher.cs` compara leaf DER do primário do mesmo provider WinTrust,
sem fallback de cadeia/PKCS#7; só foi compilado e exercitado negativamente com
pin ausente/inválido, **não** é aceite da autoridade de release nem integração
concluída. TD-WIN-001 segue adiada, sem remover gates/criar confiança LAB.

## Correção específica para PC limpo

`LookupSID(NT SERVICE\\CRMFAgent)` falha antes de registrar o serviço; a versão
anterior omitia seu ACE ao criar estado antes de SCM. Regressão nativa reproduziu
isso sem registrar serviços. `privatefs` agora usa o SERVICE SID determinístico
fixo do catálogo desde a criação; ACL permanece privada, sem grant genérico.

O SID é derivado do nome público do serviço, não de usuário/device/arquivo
aposentado. Teste compara com **RtlCreateServiceSid nativo**, em amd64 e386, e
confere o ACE no descritor. Não instala conta, aplica ACL em root ativa, muda
permissões existentes nem constitui aceite sob a conta real.

## Validação/evidências privadas

`.tools/installer-operational-v1/validated-02/receipt.json`:27 verificações exit0.
Nove pacotes Windows + vet; builds agent/updater amd64/386; suites386 de privatefs,
worklease, journey e cmd/updater executadas; bootstrap/journey/wire Linux em
containers não root/network-none/read-only;14 casos ponte WPF/Go nativa x64/x86;
4 casos controller WPF e regressões Python de canal secreto/build/prévia.

A ponte usa autoridade sintética explícita e um Go fixture que **não importa o
executor/bootstrap/SCM**. Não confundir pipes/processo real com efeitos de produto.
MSI recebeu só verificação estrutural. `validated-01` preserva WinError740 ao
iniciar test binary chamado updater: nenhum UAC aceito/processo iniciado. A
execução386 final usa nome cli-fixture, sem enfraquecer manifesto operacional.

A checagem original de SSH retornou255 por autenticação, sem fallback. Após
desbloqueio local da chave pelo operador, uma nova consulta somente leitura
confirmou em2026-12-02 control34, dispositivo antigo ativo, zero reservas/códigos
utilizáveis para a mesma loja e zero sessões/observações/recepções/presença updater.
Os runtimes consultados estavam saudáveis; isso não é revogação/substituição ou
aceite operacional. Evidência privada `installer-package-v1/central-readonly.json`.
A autorização posterior de limpar/substituir o teste anterior não foi executada
antecipadamente; não abrange dados de negócio/ERP nem destruição de evidências.
