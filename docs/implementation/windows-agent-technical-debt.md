# Débitos técnicos Windows — adiados para avançar o teste manual do agente

## Decisão do operador

Solicitação: **“registe essas duas etapas como debito tecnico, e vamos para a etapa
de instalar e testar o agente. darei as permissoes necessarias manualmente”**.

Ficam registrados os dois débitos abaixo. A prioridade passa ao teste manual,
assistido e limitado do agente no PC escolhido pelo operador. Adiar não é encerrar,
nem converter teste LAB em aceite de produção. O agente de desenvolvimento não se
eleva nem presume autorização para iniciar serviço, substituir binários, criar
identidade, contatar ERP/central ou reiniciar a máquina sem uma ação exata definida.

## Decisão atual — assinatura adiada para avançar outras demandas

Solicitação do operador: **“deixe isso como debito tecnico e vamos para a proxima
demanda”**. O operador reafirmou o adiamento por custo e pediu os próximos
passos do instalador. Não manter aquisição de assinatura como ação humana
pendente para planejar/desenvolver a homologação. Uma eventual edição LAB
separada exige escopo próprio; este adiamento não altera o gate de produção
nem autoriza por si só executar pacote unsigned ou instalar confiança local.

Posteriormente, **“execute1 e2”** autorizou implementar a edição LAB separada e
montar o pacote integrado. [Estado/limites](installer-lab.md): candidato0.1.8
x64/x86 vinculado ao PC, sem publisher autenticado, com raízes/serviços/MSI
isolados. Não houve autorização/executação dos passos de instalação neste
incremento. Fonte/gate de produção permanece intacto; TD-WIN-001 não foi encerrado.

- A aquisição/configuração de certificado Authenticode fica registrada no
  **TD-WIN-001 existente**, aberto e adiado; não criar débito duplicado.
- Não solicitar compra de certificado, contratação de assinatura em nuvem ou
  acesso a token como pré-requisito para continuar desenvolvimento, fixtures e
  outras demandas. Retomar o assunto ao preparar uma distribuição operacional
  ou por nova solicitação do operador.
- O adiamento não encerra o débito nem libera distribuição operacional sem o
  editor aprovado. Não modifica pins, WinTrust, confiança Windows, elevação,
  instalação existente ou gates do bootstrap/updater; não autoriza certificado
  LAB substituto ou bypass.
- A fonte agora inclui [custódia/UAC/retomada e montagem assinada](installer-uac-resume.md),
  inclusive fixtures isoladas com elevação nativa real x64/x86. Isso não configura
  certificado nem acessa chave; o pin segue vazio. Montagem operacional exige
  posteriormente meio Authenticode aprovado; a dívida continua a mesma/aberta.
- Esta decisão é de prioridade de trabalho, não aceite de DPAPI/ACL/SCM, adoção
  de identidade ou conclusão do instalador. Autorizações operacionais históricas
  continuam com seus próprios escopos e não devem ser repetidas por inferência.

## Decisão posterior — instalação limpa LAB 0.1.4

O operador determinou: **“item 1: vira debito tecnico nesse momento, pois ainda
estamos testando em laboratorio. registre. item 2: exclua totalmente a versao
0.1.0 e faca uma instalação limpa da 0.1.4”**.

- **TD-WIN-001 permanece aberto e adiado**, agora explicitamente também para a
  instalação LAB 0.1.4. Assinatura/editor/canal de distribuição não serão exigidos
  como entrega de produção para esta operação manual delimitada de laboratório.
- A operação autorizada é desinstalar o produto MSI original 0.1.0 e instalar o
  MSI amd64 0.1.4 conferido, pelo Windows Installer, com elevação UAC normal. Não
  executar o bootstrap WPF bloqueado, remover pins ou alterar políticas Windows.
- O operador esclareceu depois: **“remova absolutamente tudo da 0.1.0 e vamos
  fazer uma instalacao limpa. nao perca tempo com nada da versao 0.1.0”**.
  Essa orientação substitui a proposta de backup/preservação do journal antigo:
  remover produto, serviço/binários antigos e `%ProgramData%\CRMF-InstallTest`,
  **sem criar backup da 0.1.0**. Não apagar dados ERP, bancos ou lotes.
- Exigir ausência real de estado protegido antes da remoção. Se aparecerem
  identidade, configuração, segredo ou spool, interromper, não apagar para obter
  artificialmente uma instalação limpa.
- O escopo administrativo específico deste PC está autorizado para essa troca;
  **TD-WIN-002 continua aberto** para homologação ampla/adversarial de lifecycle.
  Não há autorização para reboot, crash, reparo de disco ou alteração ERP/Docker.
- Instalação nova termina **Manual/Parada**, sem configuração, identidade,
  pareamento ou captura. Suítes de testes continuam adiadas; leitura de admissão e
  conferência do resultado MSI não equivalem a testes funcionais ou aceite E2E.
- Resultado incerto para a operação: preservar a tentativa, sem repetir MSI,
  forçar exclusão de serviço ou restaurar automaticamente.

### Resultado posterior — snapshot de 2026-11-30

Instalação limpa LAB **0.1.4 amd64 concluída**, com retorno MSI 0 tanto na
remoção quanto na instalação. Consulta independente confirmou produto antigo
ausente, diretório `versions\0.1.0` e journal antigo removidos, produto 0.1.4
registrado, hashes corretos de agente/updater e serviço **Manual/Parado** na mesma
conta virtual. Não foi criado backup da 0.1.0. `%ProgramData%\CRMF` continua ausente.

Não houve configuração, pareamento, início de serviço/coleta, reboot, mudanças
ERP/central ou suítes de testes. Este é aceite da instalação LAB delimitada,
**não homologação de WPF, publisher, DPAPI/ACL efetiva, lifecycle amplo ou E2E**.
O procedimento administrativo MSI não executou o bootstrap bloqueado e não
modificou seus gates. Evidências privadas: `.tools/windows-clean-0.1.4-v3/`.
A consulta de resultado não foi uma nova execução de MSI ou do agente.
Evidências operacionais privadas não vão para Git/CI.

## Bloqueio operacional posterior — configuração ainda não concluída

Na tentativa LAB de 2026-11-30, `setup-init` 0.1.4 retornou 1, sem criar o
estado protegido; o comando `pair` não chegou a ser executado. Consulta
independente confirmou serviço Manual/Parado, ponte encerrada, leitor bloqueado
e zero sessões. A reserva/perfil originais devem ser mantidos, sem recriação.

A inspeção identificou um bloqueio determinístico adicional:
`privatefs.trustedParentsMode` rejeita o ACE padrão Users com máscara `0x116` em
`C:\ProgramData`, porque inclui `FILE_WRITE_DATA/FILE_ADD_FILE (0x2)`. Assim,
a admissão do diretório impede `managed.Create` nesse caminho. O retorno genérico
do CLI **não prova que a primeira falha chegou a essa etapa**, nem comprova
sucesso da validação RO anterior; falta discriminar a etapa com sinal seguro.

Este bloqueio precisa de correção do agente, **não foi adiado como assinatura**.
Não alterar ACL global do Windows, descartar proteção de ancestral/reparse ou
repetir setup para contorná-lo. Uma correção precisa preservar essas propriedades,
ter versão/recibos coerentes e uma próxima tentativa delimitada. O erro 1396 do
cliente MariaDB em alterações de lock também permanece para diagnóstico, embora
o estado final de bloqueio tenha sido observado e confirmado sem repetir SQL.
Evidências privadas: `.tools/agent-setup-0.1.4-v1/`.

Foi implementado e compilado o [candidato 0.1.5](agent-0.1.5-state-candidate.md),
com guarda nativa de ancestrais/filho existente e etapas de erro sem segredos.
**O build não encerrava o bloqueio operacional.** Os testes continuam adiados. O operador autorizou depois a troca LAB e a nova
sessão do mesmo dispositivo. A remoção foi tentada uma vez e bloqueada pelo
Windows Installer ocupado (**1618**, mutex sem aquisição); consulta confirmou a
0.1.4 intacta, Manual/Parada e sem estado protegido. A instalação 0.1.5 não foi
iniciada. Não houve nova sessão de fonte, configuração ou pareamento. Aguardar o
término normal do instalador concorrente; não matar processos, reiniciar serviços
ou repetir os helpers. Evidências privadas: `.tools/windows-replace-0.1.5-v1/`.

**Resultado posterior:** após o término informado pelo operador e readmissão do
mutex/instalação, uma continuação específica concluiu a troca LAB para **0.1.5**,
confirmada independentemente, sem replay do staging ou dos helpers antigos.
A nova sessão de configuração retornou 0 e criou o estado protegido original.
O comando de pareamento retornou 1; consulta local confirmou **`initialized`**,
configuração/cifra intactas, sem intenção nativa `pair_attempted`. Não repetir
init, apagar estado ou criar outro dispositivo. A primeira falha da 0.1.4 não foi
retroativamente determinada. Serviço Manual/Parado, sem coleta; fonte fechada,
leitor bloqueado e zero sessões confirmados independentemente. Próxima análise
somente do pareamento, sem precisar reabrir ERP. Evidências privadas:
`.tools/windows-replace-0.1.5-continuation-v1/` e `.tools/agent-setup-0.1.5-v1/`.
Isso não encerra TD-WIN-001/002, DPAPI/ACL da conta virtual ou aceite E2E.

## TD-WIN-001 — Editor e assinatura confiável da distribuição

**Estado:** aberto, adiado por solicitação do operador; adiamento reafirmado para
avançar outras demandas, sem contratação como gate de desenvolvimento.
**Bloqueia:** liberação/distribuição de produção e o caminho operacional do
bootstrap nativo/WPF que exige editor autorizado.

Falta:
- [ ] Definir editor/certificado ou serviço de assinatura autorizado.
- [ ] Configurar por mudança revisada o pin público do certificado leaf.
- [ ] Assinar os componentes e verificar assinaturas reais/mesmo editor.
- [ ] Homologar revogação/cache, timestamp, múltiplas assinaturas e rotação.
- [ ] Validar políticas Windows e antirrollback, sem ignorar bloqueios.

O pin continua vazio e os gates continuam recusando. Não criar certificado LAB
substituto, importar raiz, remover MOTW ou desativar SmartScreen/AV/WDAC/AppLocker.
Um diagnóstico ou teste manual de laboratório explicitamente identificado não é
atalho para liberar o bootstrap bloqueado ou o updater.

## TD-WIN-002 — Ambiente Windows descartável para lifecycle elevado

**Estado:** aberto, adiado por solicitação do operador para o teste manual LAB.
**Bloqueia:** aceite de ciclo de vida elevado/destrutivo, falha/crash/reboot,
upgrade/desinstalação e alegações de isolamento/custódia integral.

Falta:
- [ ] Disponibilizar e autorizar VM/PC descartável, com baseline recuperável.
- [ ] Homologar elevação e staging/CLR/WPF antes de executar efeitos instalados.
- [ ] Exercitar ACL/DPAPI da conta virtual e cenários adversariais.
- [ ] Exercitar concorrência, crash, energia/reboot, offline e retomada.
- [ ] Homologar atualização/desinstalação preservando identidade e dados.

Permissões administrativas dadas manualmente **neste PC** não o tornam descartável.
Ensaios que arrisquem a instalação original, ERP, Docker/WSL ou armazenamento ficam
fora do teste manual até haver alvo/escopo específico autorizado. Não usar reboot,
limpeza de journal, mudança de ACL ou reinstalação para satisfazer preflight.

## Caminho de trabalho imediato

Ver [teste manual do agente](../runbooks/windows-agent-manual-test.md): verificar
estado instalado atual, preservar a versão original, definir a operação compatível
e só então solicitar ao operador a elevação exata necessária. Instalação existente
não é host limpo. Binários de versões diferentes não podem ser misturados.

Configurar ERP, parear, ativar e coletar são passos distintos. Ainda dependem dos
pré-requisitos técnicos/centrais e de autorização específica; o lote real anterior
não será reutilizado para validar o ciclo automático. Estes débitos não ocultam
as demais lacunas listadas em [instalação](device-installation.md).

Referências: [admissão do editor](windows-publisher-admission.md),
[staging](windows-protected-staging.md), [revisão de segurança](windows-installer-security-review.md).
