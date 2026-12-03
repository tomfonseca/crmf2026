# Instalador Windows — laboratório, não distribuição de produção

**Assinatura adiada pelo operador:** aquisição/configuração do certificado segue
como [TD-WIN-001](../docs/implementation/windows-agent-technical-debt.md#td-win-001--editor-e-assinatura-confiável-da-distribuição).
Não exigir contratação para avançar desenvolvimento/testes e outras demandas.
O adiamento não remove os gates de distribuição/execução operacional.

## Edição LAB separada — pacote integrado montado, ainda não instalado

O operador autorizou os passos1–2: [edição LAB unsigned](../docs/implementation/installer-lab.md)
e montagem do pacote0.1.8 x64/x86. Há candidato integrado com namespaces/SID/MSI
próprios, binding compilado ao PC e aviso LAB/UAC, sem flag runtime de bypass,
certificado substituto ou alteração do fonte do verificador de produção.
Fixtures/inspeção passaram; **a instalação e a jornada real LAB não foram executadas**.
Não distribuir às lojas nem promover recibo LAB a release de produção.

## Controlador da jornada e worker — fonte em integração

`application/JourneyController.cs` / `JourneyWindow.cs` implementam o controlador
e o host com entradas protegidas separadas do modelo público. Os executores Go
incluem adoção da identidade original, despacho único, SCM fechado, diagnóstico
RO e prova de startup. O backend concreto WPF→worker, a autoridade do pacote e
o host WPF estão ligados em candidatos internos x64/x86; os novos MSIs são
files-only e foram compilados/inspecionados read-only. **Não há distribuição
operacional:** a [entrada nativa](../docs/implementation/installer-native-entry.md)
agora integra custódia/UAC e retomada por guardião original vivo em fonte;
recuperação sem essa capacidade continua limitada ao pré-handoff. Faltam
qualificação assinada/UAC e homologação de editor/contas/banco/local-central. Fixtures sintéticos não são fallback.
A [custódia da árvore](../docs/implementation/installer-process-tree.md) já espera
raiz e descendentes em Job Object sem kill. A continuação por capacidade viva
`RunContinuable/Next` agora está ligada à ação gráfica e à nova invocação admitida
do mesmo arquivo. Perder o guardião ainda bloqueia reabertura por exit0/journal.
[UAC, retomada e candidato assinado](../docs/implementation/installer-uac-resume.md)
detalham os limites e o pipeline sem seletor externo de certificado/chave.
[Pacote e host](../docs/implementation/installer-package-entry.md) ·
[Controlador e limites](../docs/implementation/installer-native-controller.md).

## Nova jornada — etapa 1: 40 telas de apresentação

A nova composição segue as 40 referências fornecidas pelo usuário: nove etapas,
com erros, resultados incertos, interrupção, reconciliação e retomada.
`ui/JourneyScreen.cs` e `ui/JourneyView.cs` são os componentes WPF reutilizáveis;
`preview-journey/` contém somente fixtures e o host visual, sem efeitos nativos.
`scripts/build_installer_journey_preview.py` compila offline e pode renderizar as
40 telas, com galeria HTML e comparação lado a lado com as referências.
O EXE abre diretamente a janela do instalador, sem vitrine ou seletor externo;
os próprios botões conduzem o fluxo fictício até a conclusão. A galeria HTML
é opcional e separada da aplicação.

**Somente etapa visual:** não liga o novo fluxo operacional, não altera a
instalação existente e não executa MSI, agente, updater, serviços, central ou ERP.
O bootstrap anterior e seus gates permanecem inalterados até a etapa 2.
[Composição, uso e limites](preview-journey/README.md).

## Prévia visual anterior independente — sem instalar

A escolha atual é **WPF UI 4.3.0**, após rejeição do experimento AntdUI.
`preview-wpf/WpfPreview.cs` / `scripts/build_installer_wpf_preview.py` geram
**CRMF-Previa-WPFUI.exe**, uma aplicação WPF independente com 34 cenários,
claro/escuro e navegação simulada. Usa `FluentWindow`, `TitleBar`, `Card`,
`InfoBar`, campos, botões e temas reais da biblioteca; não é WinForms reestilizado.

Manifest `asInvoker`: sem UAC, MSI, agente, ERP, rede, pareamento, leitura de
estado instalado ou alteração de serviços. Campos fictícios somente leitura;
resultado incerto sem repetição. Não substitui o bootstrap nem continua a
instalação existente. Requer .NET Framework 4.7.2+ já disponível. O builder
recebe seis pacotes offline fixados em `preview-wpf/wpfui.lock.json`, verifica
integridade/metadados/dependências e distribui as DLLs, `.exe.config`, licenças e
avisos. Sem restore de rede ou instalação global. Testa somente a UI fictícia,
com 136 combinações visuais e seis casos de fechamento, e exporta capturas para
pasta nova. Fluxo visual aprovado pelo usuário; não assinado. Aceite humano de
DPI/acessibilidade e aprovação operacional continuam pendentes.

A prévia WinForms/AntdUI em `preview/InstallerPreview.cs` e suas entregas foram
preservadas, mas não são mais o visual escolhido. A integração WPF ao bootstrap é um caminho de fonte/laboratório separado,
ainda não promovido. [Uso, build e limites](../docs/runbooks/windows-installer-visual-preview.md).

## Integração WPF do bootstrap — opt-in, não executar neste PC

`scripts/build_agent_setup.py --ui wpf --wpf-package-directory <cache-local>`
compila o assistente WPF com controlador de etapas e adapter nativo separados,
reutilizando parser/perfil/MSIs e os gates existentes. O caminho legado continua
como default do builder até homologação; não há fallback automático em runtime.

WPF bloqueia ordem inválida, concorrência, alteração de destino, repetição após
efeito incerto e instalação sobre estado/tentativa existente. O pacote continua
**lab não assinado, operação bloqueada**. Há caminho de fonte para verificar e
continuar instalação da mesma versão, Manual/parada e sem estado do agente,
sem MSI novo; não permite adotar configuração ou identidade. Assinatura e prova
nativa atual continuam obrigatórias, inclusive antes de configurar. Os binários
LAB atuais não ganham confiança por coincidirem com hashes esperados.
O default mantém senha/código no terminal sem eco. O modo opt-in `pipe-v1`
acrescenta entrada gráfica mascarada e frames locais de uso único, testados com
os dois agentes novos; não há fallback automático. **Canal não homologado**:
`setup_secret_channel_approved:false` mantém operação bloqueada, mesmo além da
assinatura. [Contrato e limites](../docs/implementation/windows-setup-secret-channel.md). Não executar o WinExe operacional no host: além de assinatura/lifecycle,
falta homologar a custódia/loader das DLLs antes da elevação. O build executa
somente fixtures e verificações de perfil sem efeitos nativos.
[Implementação, build e limites](../docs/implementation/windows-wpf-bootstrap.md).

`build_continuation_diagnostics.py` gera um **diagnóstico separado somente
leitura**, sem WPF, MSI embutido ou adapter operacional. Somente o operador pode
executá-lo quando indicado, para comparar binários/serviço/journal e salvar um
relatório novo. Não executa agente, muda ACLs ou autoriza configurar. Build testa
somente metadata, sem consultar instalação; bloqueio do Windows não deve ser
contornado. Não confundir o diagnóstico com o instalador funcional.

## Base nativa de inspeção — sem carregar WPF, não é instalador

`cmd/setup-loader`, `internal/setupbundle` e `scripts/build_setup_loader.py`
acrescentam um inspector Go amd64/386, `asInvoker`, com worker/configuração/seis
DLLs embutidos e pins compilados. Executa somente `--inspect-bundle`, sem extrair,
elevar ou iniciar o worker. Não consome perfil/segredos nem consulta instalação.
Hash não aprova assinatura/editor ou custódia. Os outputs incluem sentinelas
sintéticas, não são para distribuição ou execução pelo operador.

Há ensaio de configuração CLR bem formada e DLL WPF vizinhas não carregadas.
XML adjacente malformado impede a ativação Windows com erro 14001 neste ambiente;
foi preservado como controle negativo, não ignorado ou contornado. Staging
protegido/handoff agora existem em módulo de fonte separado, mas **não estão
integrados ao inspector ou homologados**; elevação segue não implementada.
[Base nativa](../docs/implementation/windows-native-loader.md) e
[staging/handoff, primitivas e limites](../docs/implementation/windows-protected-staging.md).
O stager agora exige [pin do assinante verificado](../docs/implementation/windows-publisher-admission.md)
antes de escrever e antes do handoff. O pin em fonte está vazio: recusa tudo, sem
editor LAB substituto. Entrada/elevação operacional e PKI real seguem pendentes.

## EXE separado para teste local de instalação

`LocalInstallTest.cs` / `scripts/build_agent_install_test.py` produzem
**CRMF-Teste-Instalacao.exe**: laboratório explicitamente sem assinatura, sem
perfil/credenciais/configuração/pareamento/coleta ou início de serviço. Reutiliza
MSIs congelados e verificados, exige confirmação digitada, recusa qualquer estado
anterior e conserva journal privado contra concorrência/repetição. Somente o
operador executa a instalação; o build não instala no host.

Este modo testa arquivos e registro de CRMFAgent **Manual/Parado**, não o fluxo
completo ou a operação da conta virtual. Não muda os gates Authenticode do
bootstrap completo/updater e não instrui desativar proteções ou importar raízes.
[Roteiro e limites do teste local](../docs/runbooks/windows-installer-local-test.md).

Após falha **1619** comprovadamente anterior à instalação, o builder pode emitir
um EXE de retomada vinculado ao diagnóstico e à tentativa originais. Relê o estado
protegido antes de qualquer ação, exige confirmação específica, conserva os
arquivos anteriores e grava intenção/resultado novos de uso único. Não é um
bypass genérico de journal nem retry automático; qualquer outro estado é recusado.

## Assistente EXE em desenvolvimento

`bootstrap/Setup.cs` organiza instalação offline, configuração/diagnóstico RO,
pareamento com dispositivo esperado e ativação do serviço. O builder
`scripts/build_agent_setup.py` embute os MSIs amd64/386 e testa o perfil gerado
contra ambos os agentes nativos, sem instalar. **Gera somente laboratório e
bloqueia instalação sem assinatura de produção.** Não é instalador final apto
para lojas. [Fluxo, ativação explícita e pendências](../docs/implementation/device-installation.md).

Exemplo após construir os MSIs e agentes correspondentes:

```powershell
python scripts/build_agent_setup.py --version 0.0.1 --central-origin https://ingest.synthetic.invalid --amd64-msi .tools/managed-installer/crmf-agent-lab-amd64.msi --amd64-agent bin/windows-amd64/agent.exe --386-msi .tools/managed-installer/crmf-agent-lab-386.msi --386-agent bin/windows-386/agent.exe --output .tools/managed-installer/CRMF-Setup-lab.exe --lab-unsigned
```

O domínio sintético não é destino de produção. Build não acessa o ERP, não usa
credenciais, não registra serviço e não importa certificado. Entrada de senha e
código usa terminal sem eco por default, ou o modo gráfico WPF opt-in ainda não
homologado. Nenhum dos caminhos passa segredos em argv.

## MSI e componentes já implementados

- `agent.wxs`, WiX4: pacote per-machine amd64/386, agente em
  `Program Files\CRMF\versions\<versão>\agent.exe`, updater em `CRMF\updater.exe`.
- Registra **somente CRMFAgent**, conta virtual `NT SERVICE\CRMFAgent`, sem
  listener. Start sob demanda: MSI não inicia captura/pareamento durante
  instalação, repair ou rollback. Stop/uninstall preservam ProgramData.
- Recusa registro prévio do serviço em instalação nova, sem adoção/upgrade cego.
- Nenhuma propriedade de senha/código, custom action executável ou remoção de
  `secrets.bin`, `state.db`, spool, logs ou outra instalação. Configuração e
  pareamento são assistidos no terminal sem eco por default; WPF tem modo
  gráfico opt-in ainda não homologado. Chave original persistida ANTES de chamar
  o servidor em ambos os caminhos.
- Arquivos executáveis: SYSTEM/Administradores escrevem; usuários autenticados
  leem/executam. Custódia/dados têm DACL privada própria, não a dos binários.
- `updater verify-release`: manifesto exato/bounded com domínio Ed25519 separado,
  SHA256/tamanho/componente/arquitetura/versão e schema de spool3. Chave pública
  de release embutida por build confiável, sem override por CLI/manifesto/ambiente.
  Default vazio recusa tudo. Exige também Authenticode pela política Windows,
  sem UI, importação de certificado ou alteração de confiança.

**Verificar não é instalar.** O verificador compara a versão com `--current`
fornecido pelo operador; ainda não é contador/fence durável de antirollback.
Não baixa URLs, troca serviço/binário, confirma saúde nem apaga versões.
Manifesto/chave de teste não aprovam distribuição real. Consulta nativa de cadeia
pode realizar I/O Windows não cancelável simplesmente por um contexto Go.

## Build reproduzível de laboratório

Primeiro construir binários: `python scripts/tasks.py agent`. Com WiX4.0.6
confiável disponível (entrada DLL funciona com runtime .NET6, sem SDK global):

```powershell
python scripts/build_agent_msi.py --architecture amd64 --version 0.0.1 --wix-dll <wix.dll> --output .tools/managed-installer/crmf-agent-lab-amd64.msi --lab-unsigned
python scripts/build_agent_msi.py --architecture 386 --version 0.0.1 --wix-dll <wix.dll> --output .tools/managed-installer/crmf-agent-lab-386.msi --lab-unsigned
python tests/integration/inspect_agent_msi.py .tools/managed-installer/crmf-agent-lab-amd64.msi .tools/managed-installer/crmf-agent-lab-386.msi
```

Build/inspeção **não executam msiexec nem instalam serviços**. Inspeção usa banco
MSI somente leitura e confere serviço/conta/start, ausência de credenciais,
custom actions e limpeza de dados. Recibos de build marcam explicitamente
`lab_only:true`, `signed:false`, `installed:false`, `production_approved:false`.
Versão do pacote de laboratório não afirma ser a versão de release dos binários.
Não distribuir esses artefatos em lojas reais nem executar o bootstrap completo
ou MSIs avulsos no host de trabalho como substituto de homologação. Para o teste
local expressamente solicitado pelo operador, existe somente o EXE restrito
**CRMF-Teste-Instalacao.exe**, descrito acima e no roteiro; nenhuma instalação é
executada pelo builder/agente de desenvolvimento.

## Pendências — não marcar M3/M7 concluídos

- Testar instalação/repair/uninstall e DPAPI/DACL sob conta virtual real em
  Windows descartável autorizado. Testes atuais simulam canais SCM com arquivos,
  DPAPI e SQLite reais; não registram serviço no host. Compilar MSI não prova o
  ciclo de instalação. Não habilitar recursos Windows/reiniciar o host para
  criar esse ambiente sem decisão específica do operador.
- Serviço atual combina fila explicitamente preparada e [presença v1](../docs/implementation/agent-observation-channel.md)
  com uma sessão em memória: configuração/clock PostgreSQL e heartbeat mínimo
  confirmado antes de Running. [Recursos v2](../docs/implementation/agent-resource-telemetry.md)
  reportam Windows/disco/spool com desconhecidos explícitos. Não é scheduler ERP,
  telemetria completa, comandos ou conector assinado. **A origem original deve
  compor configuração v1/heartbeat v2 e migration31 antes de
  instalar/selecionar este build**; ausência/negação/falha de trust impede readiness,
  sem fallback. Não houve composição/publicação desses endpoints no piloto. [Logs operacionais](../docs/implementation/agent-operational-logs.md)
  já estão integrados aos handlers; layout final aninhado depende de migração
  compatível para não impedir rollback de estado v1.
- [Journal/aplicação/rollback e saúde local](../docs/implementation/agent-update-journal.md)
  agora têm staging protegido, download autenticado em biblioteca, CLI assistida
  e handler SCM LocalSystem de planos previamente preparados, com rollback após
  falha positiva de saúde. Adaptador compilado/testes lógicos, ainda não exercido
  em serviço real. Faltam descoberta/sessão/download integrados ao serviço,
  relato ao servidor, watchdog, self-update, retenção e validação instalada.
  O MSI continua registrando somente CRMFAgent: registro/configuração/readiness
  do updater ainda não estão integrados ao instalador. Não confundir handler
  implementado ou teste lógico com lifecycle Windows homologado.
- O novo assistente configura início automático somente após configuração e
  pareamento confirmados. Ainda falta homologar startup offline/online,
  recuperação/delayed start sem repetição de POST/PUT incertos ou reextração.
- Release aprovada e assinatura Authenticode de agente/updater/MSI. Falta de
  certificado é gate da distribuição, **não do desenvolvimento independente**.

A especificação antiga ilustra segredos em propriedades MSI e rollback de
instalação. Neste recorte isso não é permitido: não passar código/senha em argv,
ambiente, MSI/log; não apagar identidade/estado durável para desfazer erro de rede.
Até o desenho transacional do instalador ser homologado, bootstrap é separado,
conservador e assistido. [Configuração, CLI e limites](../docs/implementation/agent-managed-state.md).
