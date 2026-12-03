# Entrada nativa — inspeção LAB, não launcher operacional

## Escopo deste incremento

Há uma primeira base nativa Go, sem CLR/WPF na entrada, para conferir em memória
os bytes do worker WPF e sua configuração **antes de qualquer carregamento gerenciado**.
Ela **não extrai, eleva, inicia o worker nem instala**. Não substituir a prévia
aprovada ou o instalador por este executável. Não há nova ação do operador.

- `internal/setupbundle`: verificação pura da coleção fechada de oito arquivos.
- `cmd/setup-loader`: somente `--inspect-bundle`; demais argumentos e chamada sem
  argumentos retornam bloqueio. Não recebe caminhos, perfis ou segredos.
- `scripts/build_setup_loader.py`: empacotamento offline de worker **LAB bloqueado**,
  compilação nativa `CGO_ENABLED=0` para amd64/386 e fixtures próprias do inspector.

## Integridade, limites e configuração

Os nomes aceitos são fixos: `CRMF-Setup-WPF-worker.exe`, sua `.exe.config` e as seis
DLLs WPF já pinadas. Tamanhos e SHA-256 são compilados no inspector junto com os
bytes via `go:embed`. Não há manifesto, recurso ou download externo em runtime.

`Verify` recusa entradas ausentes, extras, duplicadas, diretórios, links declarados,
nomes/case divergentes, ADS/traversal, digest não canônico, tamanho incorreto,
truncamento, crescimento e erros de leitura. Limites: 64 MiB por arquivo, 128 MiB
no total, leitura de diretório limitada a nove entradas e leitura de bytes limitada
a tamanho declarado + 1. Falha tardia retorna erro genérico e **nenhum relatório parcial**.
A ordem do descritor não altera o fingerprint de domínio separado.

O builder confere o recibo e os bytes do worker, configuração, seis DLLs e avisos
legais antes de empacotar; só aceita flags de aprovação explicitamente falsas.
A configuração CLR atual de 273 bytes também tem digest fixo no builder. Alterar
esse contrato exige revisão de fonte, não só editar um hash num recibo.

**Hashes e recibos não autenticam o editor.** Um relatório bem-sucedido apenas
confirma a integridade interna dos bytes compilados. Não concede custódia,
assinatura confiável, permissão para staging, execução ou operação ERP.

## Evidências isoladas

O builder escreve somente em diretório novo e produz dois inspectors nativos.
Aplica manifesto `asInvoker`, `uiAccess=false` ao novo EXE via API de recursos
Windows; não modifica os EXEs de entrada e não importa certificados.

Antes de executar a única opção de inspeção, confere PE, arquitetura, ausência
do diretório CLR, imports estáticos restritos a `kernel32.dll` e manifesto exato.
Os testes confirmam:

- Mesmos oito arquivos/fingerprint nos inspectors amd64 e 386 executados.
- Configuração CLR adjacente **bem formada**, com `appDomainManagerAssembly/Type`
  sintéticos inexistentes, não altera a inspeção nativa.
- `Wpf.Ui.dll` adjacente, com texto sintético inválido como assembly, não é carregada.
- Nenhum argumento `--elevate`, `--stage`, caminho extra ou chamada padrão inicia
  outra etapa. O fonte não tem API de processo, elevação ou extração.
- As flags `managed_execution`, `elevation_requested`, `operational_approved` e
  `custody_accepted` permanecem falsas.

São fixtures privadas de desenvolvimento. As configurações e DLL sentinela são
conservadas no output e tornam esse diretório **impróprio para distribuição**.
Nenhum teste executa o worker WPF empacotado, MSI, SCM, ERP ou acesso à central.

### Achado: configuração lado a lado antes do ponto de entrada

O primeiro ensaio pretendia ignorar XML adjacente malformado. Falhou com
**WinError 14001**, antes de executar a entrada nativa: o Windows participa da
ativação lado a lado mesmo para esse EXE Go. O output/log originais foram
preservados, sem promover ou alterar o binário que falhou.

A suíte corrigida usa configuração CLR bem formada para o teste de não carregar
CLR e conserva um **controle negativo separado** com XML malformado. Nos dois
inspectors desse ambiente, esse controle confirma erro 14001 de ativação pelo OS.
Não é bloqueio de SmartScreen contornado, nem prova universal de todos os Windows.

Logo, ausência de CLR **não significa ignorar todo `.exe.config` do Windows**.
Interferência/negação de serviço por arquivo adjacente e a cadeia SxS permanecem
na revisão da entrada confiável. Não afirmar proteção pré-entrada completa.
Referência: [Application Configuration Files (Windows SxS)](https://learn.microsoft.com/en-us/windows/win32/sbscs/application-configuration-files).

## Staging/handoff em módulo separado — não integrado

O recorte seguinte implementou `internal/setupstage` com admissão CreateNew,
ACL Admin/SYSTEM desde a criação, ancestrais/arquivos pinados, ambiente fechado,
handoff único e observação de lifetime. Há testes em memória e primitivas reais
não elevadas em amd64/386; **não foi criado staging privilegiado ou iniciado WPF**.
[Contrato, achados 740/rename e limites](windows-protected-staging.md).
O inspector descrito aqui não importa/chama o módulo e continua sem operação.
O stager passou a exigir [pin do assinante verificado](windows-publisher-admission.md)
para self/worker; o pin compilado está vazio e recusa antes de escrever. Isso não
ativa o inspector ou resolve a custódia pré-UAC/elevação.

## O que ainda falta implementar/integrar

1. Configurar/homologar editor autorizado no gate de leaf pin implementado em
   fonte, completar confiança da distribuição e ancestrais. Pin ainda vazio;
   nenhuma confiança é derivada de flags, hashes ou recibo LAB, nem raiz importada.
2. Estratégia de admissão nativa e elevação com revalidação, sem aceitar destino
   de worker arbitrário nem transmitir segredos por argv/ambiente.
3. Integrar/homologar o staging NTFS/Admin/SYSTEM implementado em fonte; não adotar
   pasta/tentativa existente. Completar consulta da admissão original para retomada.
4. Homologar pinners do worker, `.config`, DLLs e ancestrais antes de CLR/WPF,
   incluindo crash do pai e redirecionamento SxS.
5. Integrar/homologar ambiente explícito, token/handles e handoff único já presentes
   no módulo separado; nenhum input de destino/código arbitrário.
6. Homologar falhas/crash/reboot/concorrência em Windows descartável: os testes de
   fluxo/primitivas não são lifecycle elevado ou autorização de replay.
7. Testes adversariais e elevados em Windows descartável autorizado, assinatura
   real e aceite independente da conta virtual/DPAPI/configuração instalada.

Os recibos do **inspector** continuam `protected_staging_implemented:false`,
`worker_handoff_implemented:false`, `elevation_implemented:false` e
`production_approved:false`: não passam a executar staging só porque o módulo
separado foi implementado. No módulo, fonte disponível não é integração ou aceite. O item 2 e o instalador funcional continuam incompletos.
A instalação original, identidade, credenciais, fila, journals e a prévia aprovada
não são inspecionadas/alteradas por esse inspector.

## Build de desenvolvimento

Em Windows, com Go local/cache e worker LAB já existente, sem restore/download:

```text
python scripts/build_setup_loader.py --worker-receipt <recibo-WPF-LAB> --output-directory <diretorio-novo>
```

O builder executa apenas os inspectors nativos e controles sintéticos descritos,
nunca o worker operacional. Não elevar o builder ou os outputs, nem entregar o
diretório de fixtures ao operador como instalador.

Ver [revisão do item 2](windows-installer-security-review.md).
