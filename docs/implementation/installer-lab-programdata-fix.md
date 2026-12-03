# LAB item3 — recusa de ProgramData e candidato corrigido

## Ocorrência e diagnóstico

Após autorização explícita do item3, houve uma única entrada padrão do LAB0.1.8
x64. O operador confirmou Sim no LAB/UAC e relatou o aviso nativo de pacote/
tentativa não confirmados. Não houve aceite de instalação. Pacote/evidência
originais preservados; nenhum relançamento automático, reset ou limpeza.

A consulta central com chave/host originais foi read-only. Vínculo anterior
preservado; não houve novo código/revogação/pareamento, ERP, captura/rehearsal,
serviço/MSI avulso ou operação sobre o arquivo aposentado.

A sondagem de requisitos/arquivo original passou. Uma fixture isolada usando
Acquire/peerFacts LAB reais passou pelo protocolo local e pelo controle negativo
de PID, sem elevar ou executar produto. Isso não prova o UAC da distribuição.
O probe seguinte reproduziu uma recusa concreta do staging: `pinParents` rejeita
C:\ProgramData antes de criar admissão/stage. O caso mínimo passou no volume e
falhou no descritor de ProgramData com a ACE Users0x116. O teste de regressão
`TestProgramDataParentsReadOnlyNative` falhou antes da correção e passou depois,
sem escrever no namespace do produto. É um bloqueio real da jornada; não prova
que não existam outros problemas depois dele, nem reconstrói o exit code perdido
da tentativa original.

## Correção e segurança

- Go staging reutiliza `privatefs.AcquireParents`, já existente: ancestrais nativos
  retidos e filho Microsoft OS-owned mantido aberto, sem enumerá-lo/modificá-lo.
- A exceção de create-file/EA/attributes aplica-se somente ao Known Folder exato,
  com lease original viva. O descritor genérico sem capacidade continua recusando
  a mesma ACE. Recheck usa o handle original, não path/recibo/PID como autoridade.
- DELETE/DELETE_CHILD/WRITE_DAC/WRITE_OWNER/GENERIC_WRITE/GENERIC_ALL continuam
  recusados a não confiáveis, inclusive com âncora. ACLs privadas exatas não mudam.
- WPF obtém custódia própria top-down sem share-write/delete, valida a âncora
  OS-owned e só então valida ProgramData nesse modo. Não confia em booleano de
  journal como substituto dos handles.
- Não houve alteração de ACL/política Windows. Código compartilhado Go/C# de
  staging foi corrigido; isso é distinto da projeção LAB. Admissão Authenticode,
  pin fonte, WinTrust e builder de assinatura de produção permanecem intactos.
- Candidato0.1.9 x64 montado em diretório novo, nunca editando/reutilizando o0.1.8.
  Build intermediário0.1.9-01 preservado; final é `build-amd64-019-02`.

## Validação

Evidências privadas sob `.tools/installer-lab-install-v1/`:

- `regression-programdata-red.log` → `regression-programdata-green.log`.
- `diagnostic-stage-acl.log`: minimização read-only da recusa original.
- `stage-fixed-01/tests.receipt.json`:115 casos/subcasos por arquitetura x64/x86,
  sem skips; inclui ancestral OS real read-only, não criação de staging elevado.
- Suites Go staging/elevation/entry/privatefs x64/x86 e publisher produção x86
  passaram; `go vet` dos módulos de entry/staging/elevation passou.
- `package-source-fixed-02/receipt.json`:16 casos C#/Go nas duas arquiteturas,
  incluindo retenção real read-only dos ancestrais e descritores negativos.
- Build final x64:16 passos; qualificação `qualified-019-02/receipt.json`:11
  resultados esperados, inclusive máquina errada e namespace produção recusados,
  contrato C#/Go e regressão publisher de produção x64.
-10 contratos Python LAB e3 contratos release passaram.

**Limite:**0.1.9 não executou entrada padrão/UAC/WPF/MSI/SCM/ERP/central. Não é
aceite instalado, conta de serviço, banco, retomada ou jornada completa. A próxima
execução deve ser um novo teste deliberado acompanhado, com gates frescos,
reconciliação dos originais e sem replay de launchers/efeitos incertos.
