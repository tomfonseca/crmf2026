# Inicialização gerenciada: SystemDrive no ambiente fechado

## Falha reproduzida e minimizada

Após o bloqueio anterior de ProgramData ser corrigido, o LAB0.1.9 chegou ao
entry gerenciado, mas recusou a inicialização antes da jornada WPF. A mensagem
externa era genérica e não permitia localizar o ponto. Prefixo somente leitura
e construtor privado isolado passaram; não eram reproduções completas.

Uma fixture administrativa executou a autoridade inteira, mantendo o prefixo de
leitura contra o stage original e redirecionando a parte gravável, antes da UI
lease, para diretórios pessoais privados novos. Nenhum arquivo do stage original
foi alterado. Payloads foram extraídos somente como bytes sintéticos; não houve
execução de worker, MSI, serviços, rede ou ERP. O backend WPF aceitou só Inspect
sintético. Dois casos independentes deram o sinal:

- ambiente normal: inicialização completa e janela WPF sintética passaram;
- ambiente fechado de cinco variáveis do loader: `InvalidDataException` em
  `JourneyPackagePlan.KnownFolder` → `JourneyStageFiles.PinStage`, antes da lease.

O teste reduzido não elevado chamou a API Shell e o compositor C# real. Sem
`SystemDrive`, `SHGetKnownFolderPath(ProgramData, KF_FLAG_DEFAULT_PATH)` retornou
`0x80070003` (`ERROR_PATH_NOT_FOUND`). Adicionar **somente SystemDrive**, derivado
da pasta Windows obtida do OS, restaurou ProgramData e ProgramFiles. Adicionar
somente ProgramData ou somente ProgramFiles não resolveu. Assim não se atribuiu
a causa à criação de arquivo/owner, à ACL de ProgramData ou a bibliotecas WPF.

## Correção de fonte

- `internal/setupstage/native_windows.go`: o ambiente UTF-16 fechado recebe
  SystemDrive derivado de `filepath.VolumeName(GetWindowsDirectory())`.
- `installer/bootstrap/SetupChildProcess.cs`: a ponte com temp privado também
  deriva SystemDrive da pasta Windows retornada pelo OS para o filho worker.
- A whitelist continua fechada. Não se herda SystemDrive do chamador nem
  perfil, proxy, COMPLUS, DOTNET, credencial ou outras variáveis arbitrárias.
- Nenhuma alteração no caminho retornado por KnownFolder, exceção de ACL,
  admissão de editor, pin, WinTrust, assinatura, trust root ou política Windows.

É uma correção em fontes compartilhadas, não uma afirmação de que toda fonte de
produção permaneceu idêntica. A edição LAB continua não autenticando editor.
O ambiente do cliente MSI tem qualificação própria futura: não foi executado ou
promovido a validado por estes testes.

## Regressão e limites do aceite

`TestClosedEnvironmentSupportsManagedKnownFolders` usa o compositor nativo REAL,
compila o compositor C# de produção com um helper somente leitura e executa esse
helper sob o bloco fechado real. Falhou antes e passou depois da correção. A
suite conserva whitelist exata, ordenação, duplo NUL e não herança; SystemDrive
falso no pai não se propaga. O worker sintético da ponte C# verifica, somente por
leitura, SystemDrive e as KnownFolder APIs no ambiente efetivamente recebido.

Validação Windows realizada:

- staging x64/x86:116 casos/subcasos por arquitetura, zero skips;
- ponte nativa C#→Go x64/x86:14 casos totais, inclusive SystemDrive falso no pai;
- testes de elevation/entry x64/x86 e vet focalizado passaram;
- fixture completa administrativa repetida com os mesmos fontes/payloads originais
  e somente SystemDrive acrescentado ao ambiente fechado: inicialização e WPF
  sintética passaram nos dois casos; saídas originais observadas iguais a0.

Evidência privada: `.tools/installer-managed-init-v1/`. Não é captura do stack da
falha original nem nova execução do host original. É reprodução fiel do seu seam
com a autoridade completa original e o mesmo ambiente, seguida de red→green.
Não é instalação, verificação da conta real ou aceite operacional local/central.

## Continuação original: bloqueio ainda existente

O guardião0.1.9 em execução contém a montagem antiga do ambiente. Corrigir o fonte
não altera um processo já carregado. Seu coordenador aceita somente retomada do
**mesmo arquivo original**, e a capacidade Next não troca pacote/stage por bytes
novos. O protocolo atual não oferece encerramento explícito autenticado de uma
UI falhada antes dos efeitos. Não há caminho de migração por journal ou simples
substituição de executável.

Consequentemente, não repetir o mesmo entry para reproduzir a falha, não editar o
stage, apagar admission/travas, trocar identidade ou usar ausência de PID/job/pipe
como autorização. Não matar guardiões nem reiniciar a máquina como workaround.
A retomada de instalação está bloqueada até existir um desfecho suportado para a
tentativa antiga; esta correção não implementa retroativamente esse protocolo.
Somente capacidades nativas originais podem comprovar quiescência; metadados de
processo e saída da fixture não fazem essa prova. Até lá, sem nova entrada de
produto, limpeza/revogação, código/pareamento, ERP ou aceite operacional.
