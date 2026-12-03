# Agente 0.1.5 — candidato de correção do estado Windows

**Estado: instalado em LAB; configuração protegida concluída; pareamento ainda
não confirmado.** Serviço Manual/Parado, sem captura. A publicação central não foi
alterada. Suítes continuam adiadas; não há homologação de produção, segurança ampla
ou E2E. Os registros de build e da primeira falha MSI abaixo são históricos.
A [renovação na mesma reserva](device-pairing-renewal.md) foi publicada depois
na API/QG0.1.6, sem mudar a instalação Windows0.1.5 ou emitir código. A correção
do alfabeto do cliente está compilada na candidata0.1.6, ainda não instalada.

## Motivo

O `setup-init` instalado 0.1.4 falhou sem criar o estado protegido e sem executar
`pair`. Foi identificado independentemente que a política de ancestrais rejeita
`FILE_ADD_FILE (0x2)` no ACE padrão Users (`0x116`) de ProgramData.
O operador confirmou que apareceu a solicitação nativa de senha. Isso não prova
que a leitura da senha terminou, que MariaDB a aceitou ou que o diagnóstico RO
foi concluído. A primeira etapa efetivamente falha continua indeterminada;
não repetir a tentativa antiga para descobri-la.

## Correção no código

- `privatefs.AcquireParents` mantém handles de diretórios durante toda a vida
  do `managed.Store`. Na criação, há também uma guarda externa até concluir a
  abertura do estado. Fechamentos incertos de spool/SQLite retêm essa guarda.
- A exceção para `FILE_ADD_FILE` se limita ao ProgramData padrão obtido pela API
  Known Folder do Windows, nunca por ambiente ou configuração do perfil. Só
  existe no processo enquanto uma guarda nativa completa permanece ativa.
- A guarda abre os ancestrais de cima para baixo, sem seguir reparse points,
  somente em NTFS local fixo; confere diretório e caminho final por handle.
  Handles permitem somente compartilhamento de leitura, não escrita/exclusão.
- Também mantém aberto, sem compartilhamento de exclusão, o diretório existente
  `ProgramData\Microsoft`, com dono SYSTEM, Administradores ou TrustedInstaller.
  Ele nunca é criado nem percorrido. Esse filho mantido aberto impede que
  ProgramData fique vazio. Isso é necessário além do share mode: a documentação
  de `FSCTL_SET_REPARSE_POINT` recusa diretório não vazio; compartilhar somente
  leitura não é tratado aqui como prova geral de bloqueio de qualquer FSCTL.
- Donos/DACLs continuam conferidos. DELETE, FILE_DELETE_CHILD, WRITE_DAC,
  WRITE_OWNER, GENERIC_WRITE e GENERIC_ALL de terceiros continuam recusados.
  Outros ancestrais continuam sujeitos à política estrita, inclusive ao bit 0x2.
- A exceção é retirada **antes** de fechar qualquer handle. Sem anchor, caminho
  canônico, propriedade ou compartilhamento compatível, a operação é recusada.
  Não há fallback, criação de sentinel ou mudança de ACL global/instalada.
- O incremento atende `managed.Create/Open` e seus consumidores com Store vivo.
  Não declara resolvidos todos os leitores independentes/updater, o bootstrap,
  recuperação de admissão ou lifecycle de distribuição.

## Evidência de falha sem segredos

`setup-init` e `setup-diagnose` imprimem em stderr somente o marcador fixo
`CRMF_SETUP_FAILURE_STEP=<etapa>`, além da orientação existente de preservação.
A saída positiva e as regras de não repetição permanecem iguais.

Etapas principais: `setup_profile`, `setup_secret_input`,
`setup_source_diagnosis`, `state_parents`, `state_create`, `state_seal`,
`state_persist`, `state_spool`, `state_database`, `state_verify`,
`setup_state_readback`, `setup_state_close` e `setup_receipt_output`.
Há ainda etapas fechadas para destino, geração de chave e fechamento da guarda.

Não se imprimem erros internos de SO/driver, parâmetros do perfil, senha, DSN ou
código de pareamento. O diagnóstico MariaDB é uma etapa composta; falha nela não
é sinônimo de senha incorreta. Um marcador posterior só confirma que as etapas
anteriores retornaram sucesso **nessa nova tentativa**, não retroativamente.
Marcador algum autoriza repetir escritas ou descartar estado parcial.

## Construção e limites

Candidato privado: `.tools/first-cycle-release-0.1.5-attempt2/`, com snapshot de
fonte e hashes/recibos próprios. A tentativa de build 1 foi preservada, mas
substituída pela 2 após endurecer a retenção das guardas em falhas de spool/estado
incerto; não usar nem misturar os artefatos da tentativa 1.
Compilados agente/updater/MSI amd64 e 386,
bootstrap WPF e binários Linux. Na construção nenhum programa produzido foi
iniciado; não houve instalação MSI, imagem Docker nova, publicação ou contato ERP/API.
A execução LAB posterior está registrada separadamente abaixo.
O WPF e o updater conservam seus gates de assinatura e continuam bloqueados.

Foram escritos casos de regressão de máscara/pin, vocabulário de erro e redação
de diagnóstico. **Não foram executados**. Compilação não comprova compartilhamento,
resistência a troca de ancestral/reparse, concorrência, acesso da conta virtual,
DPAPI ou configuração/pareamento reais. A homologação nativa dessas propriedades
permanece pendente; não executar ensaios adversariais no PC de trabalho.

## Histórico — primeira substituição bloqueada antes da remoção

O operador autorizou a troca LAB 0.1.4 → 0.1.5 e uma nova sessão temporária de
configuração/pareamento do mesmo dispositivo, sem iniciar serviço ou coletar.
Em 2026-11-30, uma única chamada de remoção retornou **1618**: o Windows Installer
não conseguiu obter o mutex de execução (`258`). Consulta independente confirmou
produto 0.1.4 instalado, hashes originais intactos, produto 0.1.5 ausente, serviço
Manual/Parado e estado protegido ausente. Não existe intenção de instalação nova:
o fluxo parou antes desse passo. O mutex continuava ocupado na consulta posterior.

Não repetir os helpers, encerrar `msiexec`, reiniciar serviço/máquina ou fazer
reparo para liberar o instalador. Aguardar o término normal da operação concorrente.
Depois, consultar essa tentativa e readmitir a instalação/mutex antes de definir
continuação única dos passos comprovadamente não iniciados. Journals/perfil
anteriores foram preservados. A sessão de fonte **não foi aberta**, e configuração
e pareamento não foram chamados. Evidências privadas:
`.tools/windows-replace-0.1.5-v1/`.

Consultar a tentativa original antes de qualquer efeito. Manter a mesma reserva/perfil de
dispositivo, leitor e endpoint já fixados; não executar os scripts antigos nem
criar outra reserva para contornar expiração ou falha. Preservar estado que
apareça, mesmo se parcial. O erro administrativo MariaDB 1396 continua sem causa
identificada; não repetir ALTER para obter uma confirmação artificial.

## Continuação posterior e configuração LAB

Após o operador informar o término da instalação concorrente, nova leitura
confirmou mutex livre e instalação original intacta. Uma continuação específica
reutilizou o MSI já estagiado, sem repetir o staging nem os helpers antigos.
Remoção e instalação retornaram 0. Leitura independente confirmou a 0.1.5,
hashes corretos e serviço Manual/Parado. Journals/perfis anteriores preservados,
sem reboot, mudança de confiança ou publicação central. Evidências privadas:
`.tools/windows-replace-0.1.5-continuation-v1/`.

Na nova sessão autorizada, o agente executou `setup-init` uma vez e retornou **0**:
validação RO MariaDB e criação/reabertura do estado protegido concluídas. Isso
supera o bloqueio de pasta neste fluxo feliz, sem editar ACL global; não certifica
resistência adversarial nem o acesso efetivo da conta virtual do serviço.

O comando `pair` foi chamado uma vez e retornou **1**. Consulta nativa local,
sem rede/ERP ou novo POST, confirmou fase **`initialized`**, mesma configuração e
mesmos bytes cifrados. A intenção nativa `pair_attempted` não foi registrada;
o retorno genérico não identifica qual validação anterior falhou. Não atribuir
automaticamente a senha, código, rede ou servidor. Não foi executado `pair-recover`,
que exige `pair_attempted`, nem repetido o pareamento.

O estado protegido **agora existe e deve ser preservado**: não reinstalar limpo,
reexecutar init, trocar chave/cifra, apagar spool ou criar outro dispositivo.
Senha e código foram recebidos somente pelos prompts nativos, sem eco. O helper
encaminhou apenas stderr fixo do agente, sem persistir seu conteúdo e sem ler
stdin de segredos. O código continua fora de logs/chat/arquivos do helper.

A consulta administrativa SSH não autenticou; não houve fallback de credencial
ou alteração de matrícula no banco. A reserva foi confirmada pelo operador no
QG normal e vinculada ao perfil local original. A consulta local não é prova de
identidade operacional aceita na central.

A ponte foi encerrada e o mesmo leitor bloqueado; consulta independente confirmou
zero sessões, porta livre e a mesma vida da fonte. ALTER lock/unlock retornaram
1396, mas cada efeito persistido foi consultado sem repetir SQL; causa ainda
não identificada. Evidências privadas: `.tools/agent-setup-0.1.5-v1/`.

Próximo passo: esclarecer apenas o uso/formato do código original, sem pedir seu
valor. Uma eventual continuação do **primeiro** pareamento não precisa reabrir ERP
e deve ser explícita, condicionada à fase original e preservar configuração/cifra.
Serviço permanece sem autorização de início; nenhuma janela de captura foi
habilitada. Pareamento, ativação e captura são etapas distintas.

## Referências primárias

- [CreateFileW — compartilhamento e abertura de diretórios/reparse points](https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-createfilew).
- [FSCTL_SET_REPARSE_POINT — STATUS_DIRECTORY_NOT_EMPTY](https://learn.microsoft.com/en-us/windows-hardware/drivers/ifs/fsctl-set-reparse-point).
- [KnownFolderPath/SHGetKnownFolderPath](https://learn.microsoft.com/en-us/windows/win32/api/shlobj_core/nf-shlobj_core-shgetknownfolderpath).
- [Débitos Windows e tentativa original](windows-agent-technical-debt.md).
