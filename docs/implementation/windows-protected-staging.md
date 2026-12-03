# Staging e handoff Windows — fonte implementado, não liberado

## Estado e limite de autorização

`internal/setupstage` implementa a cópia privada e a passagem de controle para o
worker WPF. **Não está ligado ao `cmd/setup-loader` ou ao builder de distribuição**:
o inspector continua apenas inspecionando. Nenhuma nova opção operacional foi
liberada, nenhum worker WPF real foi executado e nenhuma instalação existente foi
consultada/modificada por este incremento.

O incremento seguinte criou uma entrada separada `cmd/setup-journey`, ligada ao
stager no caminho **já elevado**, e recuperação exclusiva apenas antes do primeiro
handoff. O inspector histórico segue separado. Ver [entrada nativa e limites](installer-native-entry.md).

A entrada pública agora exige [admissão do próprio assinante](windows-publisher-admission.md)
antes do filesystem, e o handoff exige o mesmo editor para o worker. O pin em fonte
continua vazio: tudo recusa, sem inventar autoridade LAB. Custódia pré-UAC,
elevação e revalidação agora estão integradas em fonte no chamador nativo;
[UAC/retomada](installer-uac-resume.md) descreve o fluxo e seus testes não elevados.
Qualificação real de editor/elevação ainda falta; hashes/recibos não bastam.
`Prepare` exige um processo **já elevado**; não pede UAC nem eleva o processo.
O chamador deve ter autorização operacional independente, inexistente no LAB atual.

## Interface e fluxo

- `Prepare(ctx, embeddedFS, pins)`: verificação completa, configuração CLR canônica,
  tentativa nova e cópia/selagem. Sem raiz/caminho de worker selecionável pelo usuário.
- `RecoverPrepared(ctx, embeddedFS, pins)`: reabre somente o stage original selado,
  mesma admissão/bundle e lock nativa exclusiva, sem intenção/resultado de handoff.
  Não extrai, repara ou continua handoff já consumido; stages legados sem lock recusam.
- `Lease.Run(ctx)`: uma única tentativa de handoff, inclusive se houver erro.
- `Lease.Wait(ctx)`: consulta o mesmo filho; não inicia outro processo.
- `RunContinuable/Next`: o chamador gráfico retém a capacidade original e só
  transfere após nova prova nativa, sem reabrir pelo journal. Pausa e falha da
  UI permanecem distintas; falha nativa de lifetime não ganha continuação.
- `Lease.Close()`: nunca remove arquivos/mata processos; recusa saída desconhecida.

A lease contém estado/mutex compartilhados por ponteiro: copiá-la por valor também
não permite repetir o handoff. Entrada inválida ou contexto cancelado antes da
preparação não chega ao adapter de filesystem. Os pins são copiados antes do uso.
O FS de origem deve ser o payload **embutido e admitido**, não rede/pasta de usuário.

A configuração continua restrita aos 273 bytes/digest da configuração CLR revisada.
O bundle passa novamente por verificação durante a cópia e sob read guards antes
do handoff. Falha tardia nunca devolve lease pronta ou inicia o worker.

## Implementação nativa de custódia

1. Exige token elevado e Windows 10+, resolve ProgramData por Known Folder API,
   não por variável de ambiente, e exige volume fixo NTFS.
2. Recusa UNC, namespace estendido, ADS, caminho relativo, componentes normalizados,
   aliases de dispositivo, controles, separadores de pesquisa e nomes ambíguos.
3. Abre ancestrais do volume para baixo com `OPEN_REPARSE_POINT`, confere tipo,
   owner/DACL pelo handle e mantém diretórios abertos sem compartilhamento de delete.
   Ancestrais com autoridade de substituição por identidades não confiáveis recusam.
4. Cria **uma admissão permanente CreateNew** em
   `ProgramData\CRMF-Loader-Admission-v1.json`, com owner BA, DACL protegida
   Admin/SYSTEM, fingerprint e nome da tentativa. Faz flush antes de criar a pasta.
   Arquivo existente, parcial ou inacessível bloqueia outra tentativa; não é adotado.
5. Cria `CRMF-Loader-Stage-<aleatorio>` com ACL privada **desde a criação**, sem
   retrofit de ACL. Só Admin/SYSTEM têm acesso; não inclui SID pessoal ou do serviço.
6. Grava `stage-intent.json` antes dos payloads. Cria `runtime` e `temp` privados,
   copia os oito arquivos com CreateNew, limite/tamanho/hash e flush. Fecha todos
   os writers antes de reabrir os arquivos para leitura imutável.
7. Conserva read guards sem share-write/share-delete, recusa reparse/hardlinks,
   confere conjunto físico fechado, DACL e hashes. Grava `stage-sealed.json`.
8. Antes do handoff, grava `handoff-intent.json`, revalida custódia e exige
   assinatura **e leaf pin do editor compilado** do worker, não somente cadeia
   Authenticode. O pin vazio recusa; custódia pré-UAC está ligada em fonte no
   entry, não homologada por instalação/elevação assinada.
9. Chama CreateProcess diretamente, com executável absoluto, sem shell, argumentos
   do usuário ou handles herdados. CWD é o runtime protegido.

Os checks de ancestrais são conservadores e podem recusar ACLs legítimas fora do
perfil. Não afrouxar direitos, ACLs ou políticas no PC para fazê-los passar.

A primeira entrada LAB0.1.8 revelou recusa de ProgramData com a ACE Users0x116.
O staging agora usa a `privatefs.ParentLease` existente: ancestrais retidos sem
share-write/delete e filho Microsoft OS-owned retido sem travessia, impedindo
ProgramData vazio/reparse. Somente com essa capacidade original viva, no Known
Folder exato, são admitidos create-file/EA/attributes do ancestral. DELETE,
DELETE_CHILD, WRITE_DAC, WRITE_OWNER e grants genéricos de escrita continuam
recusados. Diretórios/arquivos privados mantêm a DACL exata Admin/SYSTEM.
Recheck nativo usa o handle original e a lease; fechamento incerto permanece
sticky, com liberação da trava de atuação por último. WPF adquire seus próprios
handles/âncora antes da mesma exceção — evidência nativa gravada não a substitui.
Não se cria sentinel nem se altera ACL do Windows.
[Testes e limites do candidato corrigido](installer-lab-programdata-fix.md).
A aplicação completa da custódia ainda precisa de aceite instalado acompanhado.

### Descoberta e correção da trava de diretório

O primeiro ensaio real em diretório **temporário sintético** provou que abrir só
`FILE_READ_ATTRIBUTES|READ_CONTROL` não impedia renomear o diretório, mesmo sem
share-delete. O teste falhou e o log foi preservado.

A primitiva compartilhada por produção e teste agora abre também `FILE_READ_DATA`
(alias `FILE_LIST_DIRECTORY`). O teste confirma renomeação recusada enquanto o
handle está aberto e permitida após fechá-lo. Não há cópia independente das flags
na fixture: ela chama `openDirectory` do módulo. A trava de arquivo, também
compartilhada com o teste, recusa escrita/delete; hardlinks são recusados.

## Processo, ambiente e cancelamento

O filho recebe apenas `PATH=<Windows>\System32`, `SystemDrive`, `SystemRoot`,
`WINDIR`, `TEMP` e `TMP`. `SystemDrive` é derivado do volume de GetWindowsDirectory,
nunca herdado: as KnownFolder APIs precisam dele para resolver ProgramData mesmo
com caminho default. Os caminhos vêm do OS/da tentativa; o bloco UTF-16 é ordenado e termina em
dois NULs. Não são herdados APPDOMAIN, COMPLUS, DOTNET, proxy, credenciais ou outras
variáveis do pai. Não há código/senha em argumentos, ambiente ou evidência.

A tentativa é consumida **antes** de gravar o intent/iniciar. Falha, cancelamento,
concorrência ou cópia da lease não permitem novo `Run`. Um filho retornado junto
com erro ainda é observado. Cancelamento não é kill nem confirmação de saída.
`Wait` permite consultar esse mesmo filho sem repetir a escrita.

O observador retém a lease/guards até confirmar saída e grava `handoff-result.json`.
Em Run normal, após saída conhecida da raiz **e árvore**, fecha handles,
**sem apagar diretórios, payloads ou admissão**; RunContinuable retém capacidade
para pedido explícito autenticado no guardião original,
mesmo se o chamador já tiver desistido de esperar. Se a própria espera nativa
falhar, os recursos ficam retidos em quarentena em memória, sem reset/expiração.

Um erro inicial de handoff permanece na consulta e no resultado durável, mesmo
que depois o filho termine com zero. O resultado sempre traz
`operational_confirmed:false`.

Um exit code zero prova apenas término normal **do processo do assistente**:
não confirma serviço, ERP, pareamento, captura, recepção ou processamento.
I/O, Authenticode/revogação e fechamento nativos podem superar o deadline do ctx.
A saída do processo pai libera seus handles pelo OS; a ACL/evidência persistem,
mas resistência a crash/power loss e lifetime completo ainda exigem homologação.

### Limite deliberado da admissão permanente

Fechar normalmente ou cancelar **não** libera outra tentativa por presença de um
arquivo novo. A recuperação posterior implementada só continua o stage original
selado com lock exclusiva e ausência positiva de handoff, sem nova admissão ou
extração. Reabertura sem capacidade após handoff consumido continua bloqueada,
mesmo exit0. Agora a UI pode continuar no guardião vivo com prova original da
árvore e nova ação autenticada. Perda do guardião/crash sem prova não é renovação.
Nunca instruir apagar o arquivo/pasta, trocar ACL ou recriar tentativa.
Esse mecanismo não é uma estratégia pronta de atualização ou transição do LAB 0.1.0.

## O que os testes realmente exercem

- Fluxo com adapter em memória: todas as falhas de cópia, intent, selagem, início,
  resultado e espera; cancelamento; cópia da lease; 32 chamadas concorrentes;
  consulta do mesmo filho e preservação após falhas.
- DACL/owner/control/ACE usando **descritores sintéticos em memória**, sem aplicar
  ACLs, ler estado instalado ou criar a raiz protegida.
- Primitivas Windows reais em arquivos temporários do teste: read guards,
  proteção de renomeação, recusa de hardlinks, ambiente fechado e não herança.
- Um worker **Go de testes** copiado para caminho com espaços/Unicode. Controle
  positivo herda um marcador público via pipe; a chamada real da primitiva não
  o herda. Não é o worker WPF, agente, MSI, SCM ou executor ERP.
- Execução amd64 e 386; a suíte recusa token elevado no `TestMain`.

`test_setup_stage_windows.py` compila em diretório novo e aplica manifesto
`asInvoker`, `uiAccess=false` **antes de executar** os novos binários de testes.
A primeira cópia x86 sem manifesto retornou 740 (requer elevação); foi preservada.
Uma sondagem `-test.list` confirmou o código Windows sem rodar testes. Não houve
runas, mudança de ACL/política, importação de raiz, SmartScreen ignorado ou elevação.
O novo manifesto é uma declaração explícita de **não** solicitar elevação para
esses testes; não torna o instalador operacional.

```text
python scripts/test_setup_stage_windows.py --output-directory <diretorio-novo>
```

O runner não chama `nativeFactory` ou `nativeStore.start`. O `Prepare` público
só é exercido no controle negativo que comprova pin vazio recusado antes de I/O.
**Criação real do staging Admin/SYSTEM e handoff do worker WPF assinado não foram
executados/homologados**. Fonte compilado e primitivas isoladas não substituem isso.

## Pendências para ligar à distribuição

- Configurar/homologar o editor e qualificar custódia/UAC já ligados em fonte.
- Aceite operacional da integração elevação/staging/handoff/canal de segredos.
- Qualificar pausa/falha UI/retomada no guardião vivo já implementadas em fonte.
  Sem capacidade original, continuar recusando recuperação por journal/PID/nome
  de job. Recuperação pré-handoff não cria bundle/admissão/extração.
- Windows descartável autorizado para ACLs efetivas, comportamento CLR/WPF, crash,
  concorrência hostil, reboot, power loss, código assinado e transição de versão.
- Provas instaladas separadas para conta virtual, DPAPI e ciclo automático.

A prévia aprovada e a instalação original continuam separadas/intocadas.
`operational_installer_ready:false`, `security_accepted:false` e
`production_approved:false` permanecem. Ver [base nativa](windows-native-loader.md)
e [revisão do item 2](windows-installer-security-review.md).

### Fontes primárias

- [CreateFileW: desired access e compartilhamento](https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-createfilew)
- [File access rights / FILE_LIST_DIRECTORY](https://learn.microsoft.com/en-us/windows/win32/fileio/file-access-rights-constants)
- [UAC / installer detection](https://learn.microsoft.com/en-us/windows/security/application-security/application-control/user-account-control/how-it-works)
