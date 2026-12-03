# Host WPF e pacote files-only — candidato interno

## Estado e limite

O host gerenciado agora liga a janela v4 aprovada ao backend/worker real em
**fonte e executáveis internos compilados x64/x86**. Há implementação concreta de
`IJourneyWorkerAuthority`; não é mais apenas uma interface de integração.

**Não é um setup operacional distribuído.** O incremento de
[entrada nativa](installer-native-entry.md) liga o bundle ao stager e agora inclui
[UAC/retomada](installer-uac-resume.md) com custódia original em fonte. A recuperação
sem capacidade viva ainda é só pré-handoff; qualificação assinada/UAC/instalada
não foi feita. Não executar o EXE gerenciado diretamente como substituto do loader.
A configuração CLR é interpretada antes de `Main`; verificá-la dentro do host
não resolve esse limite. O loader deve admitir/pinar os oito arquivos antes de CLR.
A prévia aprovada em Downloads continua separada/intocada.

## Composição e autoridade

- `JourneyEntry`: recebe zero argumentos operacionais e liga `JourneyWindow` →
  `JourneyWorkerBackend` → `JourneyNativeWorker` → worker Go. Sem backend fictício
  ou seleção de caminhos, contas, serviços, origem ou comandos pela interface.
  Uma opção interna `--inspect-source` só devolve metadados estáticos, sem WPF,
  admissão, staging, extração ou filho. Não é teste do fluxo padrão.
- `JourneyPackageData`: metadados públicos gerados no build e recursos embutidos
  do updater/MSI. O pin do editor vem somente do literal revisado em
  `internal/setuppublisher/admit.go`, nunca de flag/ambiente/JSON externo.
- `JourneyPackagePlan`: Known Folder APIs para ProgramData/ProgramFiles e catálogo
  fixo de paths/contas. Compõe o plano público canônico `installer-package/v1`.
  Código de pareamento e senha não entram em metadados, hashes ou plano.
- `JourneyStageFiles`: NTFS fixo, abertura de ancestrais com LIST_DIRECTORY,
  sem share-delete, no-follow/reparse/hardlink checks e descritores conservadores
  de máquina/privados. ACL privada BA/SYSTEM nasce na criação; sem retrofit.
- `JourneyStageEvidence`: recompõe o fingerprint de domínio do bundle original
  e exige bytes canônicos exatos da admissão permanente, stage-intent,
  stage-sealed e handoff-intent originais. Todos são mantidos sob guardas.
  Evidência não substitui editor, lease do ator original ou readiness.
- `JourneyPackageAuthority`: primeiro admite o próprio editor. Pin vazio recusa
  antes de resolver/criar staging. Exige token administrador e stage original
  com layout fechado. Conserva guardas do host/config/DLLs e evidências; cria
  workspace privado sob `temp` da própria tentativa e extrai somente recursos
  embutidos com CreateNew/flush/hash. Um workspace parcial não é recriado/reparado.
- Antes de cada invocação, a autoridade revalida o conjunto fechado de três
  arquivos do workspace, os mesmos hashes/editor do updater/MSI e os bytes do
  plano original. Mantém as guardas até o encerramento original observado pela
  ponte. Dispose da UI não libera ancestrais/lock se houver admissão em uso.
  Erro de fechamento permanece incerto e não permite nova liberação/replay.

A lock exclusiva da sessão UI não substitui a lease nativa durável do executor.
Reabrir um marker/evidência não autoriza novo handoff do loader nem um efeito
consumido. O futuro ingresso nativo deve reconciliar o original e demonstrar
quiescência, sem reset/retry ou tentativa nova para escapar de uma incerteza.

## MSI files-only compilado

`scripts/build_installer_journey_msi.py` usa `installer/journey-files.wxs` para
compilar somente updater e agente versionado. Não instala, assina, chama SCM ou
transfere estado/credencial. Só aceita arquitetura correspondente aos dois PEs.

Os candidatos x64/x86 foram compilados e decompilados. A decompilação WiX4 não
reconstrói `MsiLockPermissionsEx`; portanto ela **não** é prova de ausência das
ACLs. `tests/check_installer_journey_msi.ps1` abre o MSI em modo0/read-only e
confere diretamente duas linhas File, duas ACLs exatas e ausência das tabelas
ServiceInstall/ServiceControl/CustomAction/Registry. Não abre sessão de instalação
nem chama InstallProduct/ConfigureProduct/DoAction. Remoção dos arquivos continua
bloqueada enquanto existem serviços CRMF; limpeza requer quiescência/procedimento
explícitos, não rollback ou deleção silenciosa.

## Build e evidências

`scripts/build_installer_journey_package.py` exige `--source-candidate` e monta
somente um host interno, com dependências WPF offline pinadas, MSI e updater
embutidos. A versão do candidato foi compilada também em agent/updater; não há
assinatura, importação de certificado, elevação, execução da entrada padrão,
instalação ou acesso ERP/central. Os outputs não são distribuição unsigned.

Validação privada: `.tools/installer-package-v1/validated-02/receipt.json`,
14 verificações exit0; MSIs compilados em `candidates-01/`:

- 16 casos x64/x86: plano C# validado/re-serializado pelo tipo Go, fingerprint
  C# comparado com `setupbundle.Verify`, campos públicos inválidos, descritores
  sintéticos, Known Folders, pin vazio, retenção após Dispose da UI e fechamento
  incerto sem segundo decremento/liberação.
- 14 casos de regressão da ponte por pipes/processos nativos, worker/autoridade
  explicitamente sintéticos, e quatro casos do controlador WPF.
- Dois hosts completos compilados e apenas `--inspect-source` executado; dois
  MSIs decompilados e tabelas inspecionadas read-only; vet do Go fixture, sintaxe
  Python e diff-check.

Falhas conservadas: `fixture-01` passou os seis primeiros casos x64, mas o
harness falhou ao apagar um Go fixture temporário ainda bloqueado após exit;
causa do bloqueio não estabelecida. O harness atual preserva os artefatos e não
faz controle/retry de processo. `validated-01` preserva a suposição errada de que
WiX decompile reemitiria PermissionEx; a confirmação final consulta a tabela
real sem afrouxar o requisito. Não houve falha operacional de instalação.

Os testes **não** qualificam WinTrust positivo, criação real de staging BA/SYSTEM,
lifecycle elevado/crash/reboot, efetividade das ACLs instaladas, token de serviço,
diagnóstico ERP real ou confirmação central final. TD-WIN-001 continua adiada;
a falta de contratação não bloqueia fonte, nem autoriza bypass/raiz LAB.
