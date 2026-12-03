# Instalador Windows — revisão de segurança parcial (item 2)

**Estado:** endurecimento de fonte e testes isolados, não auditoria completa nem
homologação. O aceite do usuário para o fluxo da prévia não autoriza elevar,
configurar, parear, ativar ou atualizar a instalação LAB existente. Nenhuma ação
sobre essa instalação ou sobre a central foi executada por este recorte.

## Achados e tratamento

| Área | Achado | Tratamento neste recorte | Estado |
| --- | --- | --- | --- |
| Filho do canal gráfico | O mecanismo padrão do Framework não exprimia uma lista explícita de handles | `SetupChildProcess`: `STARTUPINFOEX`, `PROC_THREAD_ATTRIBUTE_HANDLE_LIST`, somente stdin/stdout/stderr | Implementado e testado com entrada sintética |
| Resolução nativa da assinatura | `WinVerifyTrust` não declarava busca exclusiva no diretório de sistema | `DefaultDllImportSearchPaths(System32)` no import de `wintrust.dll` | Compilado e conferido estaticamente; não é ensaio de ataque/elevado |
| Imports do novo launcher de filho | Busca de DLL do sistema não deve depender do diretório corrente | Todos os imports de `kernel32.dll` declaram `System32` | Compilado; chamadas reais em fixtures não elevadas |
| WPF/CLR antes dos guards | DLLs/configuração adjacentes ao EXE elevado podem ser consumidas antes de verificar hashes | Mantido o bloqueio LAB; registrado requisito de entrada/loader protegido separado | **Bloqueador de distribuição** |
| Tokens e conta virtual | Filho executa com o token primário do processo chamador, não prova de identidade `NT SERVICE` | Sem mudança de token, credencial, UAC ou conta de serviço | Aceite instalado pendente |
| Memória, timeout e crash | I/O e efeitos nativos podem sobreviver ao timeout; runtime/driver/OS podem conservar cópias | Sem kill, fallback, retry ou alegação de reversão/zeroização universal | Aceite de ciclo de vida pendente |

## Canal gráfico: o que mudou

`SetupSecretTransport` deixa de usar `ProcessStartInfo` para esse canal específico.
Não altera silenciosamente a execução terminal legada ou os demais comandos MSI/SCM.

`SetupChildProcess`:

1. Recusa executável relativo, UNC, aspas/NUL/quebras de linha e argumentos com
   NUL/quebras de linha. Usa `lpApplicationName` explícito, sem shell/PATH lookup.
   Isso **não substitui a verificação de confiança/hash/custódia pelo adapter**.
2. Cria três pipes anônimos de tamanho solicitado 4096, com endpoints originais
   não herdáveis. Duplica como herdáveis somente os três endpoints do filho.
3. Informa exatamente esses três handles em `PROC_THREAD_ATTRIBUTE_HANDLE_LIST`,
   com `STARTF_USESTDHANDLES`, `EXTENDED_STARTUPINFO_PRESENT` e `CREATE_NO_WINDOW`.
   Não inclui pseudohandles na lista e não concede credenciais ou privilégios.
4. Mantém memória/handles da lista até `CreateProcessW` retornar. Fecha duplicatas,
   thread e recursos parciais com posse definida, inclusive em falha. Se um filho
   já foi criado, falha posterior **não** o mata ou reinicia.
5. Expõe streams binários privados ao transporte. Buffer de `FileStream` de tamanho
   1 reduz buffering adicional nas escritas de frame e leituras de descarte;
   não promete apagar cópias internas do runtime/OS.
6. Conserva frame único, EOF obrigatório, drenagem limitada em memória, espera do
   processo e descarte do segredo após tentativa. Falha na API/lista não produz
   fallback para criação com herança ampla.

### Limites que continuam abertos

- As duplicatas do filho são herdáveis durante a chamada, como exige a API.
  A lista restringe **este filho**. Outro launcher concorrente, que use herança
  ampla no mesmo processo, pode herdar essas duplicatas. Não se afirma isolamento
  contra DLL/processo comprometido nem coordenação com todo launcher do Framework.
- Ambiente ainda é herdado do processo chamador (`lpEnvironment=NULL`). Não são
  inseridos segredos pelo canal; isso não é sanitização de todo ambiente herdado.
- `CreateProcessW` usa o token primário do processo, não um token de impersonação.
  Não há elevação, troca de usuário ou prova de ACL/DPAPI da conta virtual nesse helper.
- Caminho explícito não elimina troca de binário entre verificação e execução.
  Confiança, ACL/ancestrais, vínculo do editor e proteção contra substituição do
  executável/configuração ainda exigem revisão/aceite instalados próprios.
- Timeout da espera não é deadline garantido da escrita, drenagem ou fechamento
  de I/O nativo. Um filho/descendente pode continuar; resultado incerto preserva
  journal e identidade, sem repetir automaticamente.
- Leitura por produtor arbitrário que não fecha EOF continua sem garantia de
  deadline no decoder Go. O frame não autentica o pai.

## Prova isolada de herança

`SetupHandleTests.cs` existe apenas sob `CRMF_SETUP_TEST`:

- Um pipe herdável contém marcador público/sintético, sem dados reais.
- Controle positivo deliberadamente amplo: filho precisa observar **os bytes do
  marcador**, não apenas um número de handle válido. Sem isso o teste falha.
- Com o launcher restrito, o mesmo marcador não pode estar acessível ao filho.
  `PeekNamedPipe` não bloqueia se o número tiver sido reutilizado para outro objeto.
- O filho restrito também consome stdin até EOF; mantém-se a verificação de descarte
  do segredo. As sondas não abrem estado do agente, ERP, rede, MSI ou serviços.
- Builder executa a suíte do canal em CLR pai nativo e **pai x86 real**, contra
  ambos os agentes empacotados. Cada pai confirma 30 verificações sintéticas e
  reporta `IntPtr.Size` (8 e 4 bytes nesta execução). O pai x86 e seus filhos de
  fixture também rodam em caminho contendo espaços e Unicode.
- Console compilado sem a definição recusa `--handle-probe`, `--ambient-probe` e
  as demais opções de fixture. O WinExe operacional não é executado pelo builder.

A prova não é enumeração de todos os handles, teste de adversário privilegiado,
Application Verifier, ensaio de crash/elevado ou homologação do Windows alvo.

## Carregamento anterior à elevação: base nativa parcial, cadeia ainda incompleta

O recorte seguinte adicionou `cmd/setup-loader` e `internal/setupbundle`: inspector
Go nativo, manifesto `asInvoker`, bytes WPF/configuração/DLLs embutidos e verificação
fechada/bounded em memória. Builds amd64/386 foram executados somente para
inspecionar os bytes. **Não há extração, elevação ou execução do worker**.

O teste revelou que XML adjacente malformado causa erro Windows SxS 14001 antes
do ponto de entrada, mesmo nativo. A falha original e os controles negativos
foram preservados. Configuração CLR bem formada e DLL WPF sentinela não alteram
a inspeção. Isso não prova proteção completa contra interferência pré-entrada.
[Contrato, evidências e próximos passos](windows-native-loader.md).

Há agora módulo separado `internal/setupstage` para staging privado/handoff único,
com fonte e primitivas não elevadas testados em 32/64 bits. Não está integrado ao
inspector. O teste real revelou e corrigiu rename permitido em handle de diretório
aberto apenas para metadados; o novo pinner inclui FILE_LIST_DIRECTORY. O primeiro
binário de testes x86 sem manifesto retornou 740; novo output `asInvoker` foi
preparado antes de executar, sem elevação/bypass. [Fonte, testes e limites](windows-protected-staging.md).
Criação elevada do staging, worker WPF assinado e ciclo instalado seguem pendentes.
O gate seguinte [pina o leaf do assinante primário verificado](windows-publisher-admission.md)
para a própria entrada e o worker. Ele precede o FS público do stager e mantém
admissão durante o filho; não é escolha de publisher por CN/recibo. O pin em fonte
está **vazio**: não há editor autorizado configurado ou assinatura real homologada,
e continuam faltando custódia pré-UAC e integração de elevação.


A verificação de hashes em `Distribution()` ocorre tarde demais para proteger
código que CLR/WPF já tenha carregado. Mover essa verificação para o início de
`Main`, ou fazer um launcher **gerenciado** ao lado de `.exe.config` mutável, não
é evidência suficiente de proteção prévia. A configuração do CLR pode indicar
um gerenciador de domínio personalizado; precisa integrar a cadeia de confiança.

Antes da distribuição funcional, implementar e revisar uma entrada confiável
sem dependências WPF/configuração gerenciada adjacentes mutáveis, com verificação
de assinatura/editor autorizado e recursos versionados. O worker, seu `.config`
e DLLs devem ser admitidos por bytes confiáveis em destino privado, local, sem
redirecionamento/reparse e protegido contra substituição **antes de carregar CLR/WPF**.
A entrada, transição de privilégio, staging, concorrência, crash e preservação
precisam de testes adversariais em ambiente Windows descartável autorizado.

Isso continua requisito: a base de inspeção nativa não é um launcher operacional
nem staging protegido já entregue ao operador. O adapter de staging/handoff em
fonte não resolve a admissão do editor/elevação ou substitui aceite elevado. Não criar
certificados locais, importar raízes, desativar SmartScreen/antivírus/políticas
ou promover a instalação LAB por coincidência de hashes.

## Gates preservados

- `signed:false`, `production_approved:false`.
- `setup_secret_channel_approved:false`, `secret_channel_security_accepted:false`.
- Continuação somente mesma versão/sem estado, sem adoção, reset ou reinstalação.
- Identidade original antes de parear; consulta após incerteza, nunca nova chave.
- Sem operação no PC instalado, ERP, lote original, central ou conta virtual real.

## Referências primárias

- [UpdateProcThreadAttribute / HANDLE_LIST](https://learn.microsoft.com/en-us/windows/win32/api/processthreadsapi/nf-processthreadsapi-updateprocthreadattribute)
- [CreateProcessW: token, herança, inicialização e segurança](https://learn.microsoft.com/en-us/windows/win32/api/processthreadsapi/nf-processthreadsapi-createprocessw)
- [Inheritance: flags e stdio](https://learn.microsoft.com/en-us/windows/win32/procthread/inheritance)
- [DefaultDllImportSearchPathsAttribute](https://learn.microsoft.com/en-us/dotnet/api/system.runtime.interopservices.defaultdllimportsearchpathsattribute)
- [appDomainManagerAssembly](https://learn.microsoft.com/en-us/dotnet/framework/configure-apps/file-schema/runtime/appdomainmanagerassembly-element)

Ver [contrato do canal](windows-setup-secret-channel.md) e
[bootstrap e demais bloqueios](windows-wpf-bootstrap.md).
