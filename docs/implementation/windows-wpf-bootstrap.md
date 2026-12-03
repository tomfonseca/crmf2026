# Bootstrap WPF — fluxo protegido, somente fonte/laboratório

A interface WPF escolhida tem um caminho explícito no builder operacional:
`build_agent_setup.py --ui wpf`. Isso **não é entrega apta para uso**. Há admissão
restrita de instalação existente, da mesma versão e ainda sem estado do agente,
com prova nativa atual e gates de assinatura; não há adoção de configuração ou
identidade. A prévia aprovada permanece independente e preservada. O ajuste do
código de pareamento, **24 DIP em negrito**, é mantido.

## Implementado

- Item 1 de telas: boas-vindas e explicação das etapas, lista de pré-requisitos
  sem converter ausência de prova em sucesso, orientação expansível de diagnóstico,
  consequências de fechar por etapa e confirmação de saída com **Não** como padrão.
  Enquanto há operação, o fechamento continua bloqueado. Navegar na introdução não
  chama efeitos nem muda a etapa do controlador. Textos puros compartilhados em
  `installer/ui/SetupCopy.cs`; assinatura, canal e demais gates não são relaxados.
- [Prévia interativa isolada para aceite humano](../runbooks/windows-installer-visual-preview.md):
  34 cenários, campos fictícios bloqueados, claro/escuro, simulação de edição,
  destino com confirmação e saída explicada. O usuário aprovou o fluxo visual;
  isso não equivale a aceite de segurança, acessibilidade/DPI ou operação. Não lê nem configura a instalação
  existente. A galeria permite saltos apenas para avaliação, nunca no controlador.

- `installer/bootstrap/WpfSetup.cs`: janela WPF UI real, perfil do QG, destino
  esperado com UUIDs, campos não secretos do ERP, confirmação explícita do destino,
  ações conforme a etapa e fechamento bloqueado durante operação.
- `SetupFlow.cs`: sequência Instalar → Configurar/testar/salvar → Parear → Ativar.
  Alternativamente, Verificar/continuar instalação existente → Configurar,
  sem chamar MSI novamente e somente com distribuição aprovada e perfil válido.
  O controlador, não os botões, valida a ordem, bloqueia concorrência e impede
  alteração do perfil após começar. Perfil retornado para a UI é uma cópia.
- Perfil substituto inválido ou falha de leitura elimina a autorização anterior;
  não permite instalar usando silenciosamente o destino carregado antes.
- Erro de validação antes de chamar o adapter não é tratado como escrita incerta.
  Uma exceção **depois de invocar o adapter** termina em `Unconfirmed`, preserva
  perfil original e bloqueia todas as ações posteriores/repetições.
- `NativeSetupEffects.cs`: adapter nativo explícito para operações já existentes
  no bootstrap WinForms, conservando assinatura EXE/MSI/agente, hash, ImagePath,
  extração MSI com guard somente leitura e confirmação antes de ativar.
  Nenhum desses efeitos é executado pelo build/teste.
- Assinatura/distribuição é conferida antes de cada efeito nativo; pacote lab
  nunca habilita instalação, configuração, pareamento ou ativação. Hashes das
  seis DLLs também entram no metadata embutido e na conferência pré-efeito.
- Estado/diretório instalado, journal do teste local, serviço ou tentativa
  anterior `CRMF-Setup-*` impedem instalação nova; erro de acesso não vira ausência.
  Mutex serializa instâncias WPF; scratch privado conserva intenção `CreateNew`
  antes do MSI. Não há limpeza, repair, adoção ou retomada automática.

O caminho WinForms antigo permanece como default explícito do builder para
compatibilidade/regressão; **não é fallback automático** da aplicação WPF.
Seu `Wizard` não é instanciado pelo entry point WPF. Compartilham parser estrito
de perfil, metadata/payloads, validação do perfil gerenciado e `MsiPayload`.
A sequência WPF tem controlador/adapter próprios; não se declara que o fluxo
legado foi todo refatorado ou que ganhou esses novos controles.

## Segredos e instalação existente — limites importantes

O default **terminal** conserva senha/código no agente sem eco. O modo explícito
`--secret-input-mode pipe-v1` acrescenta `PasswordBox.SecurePassword`, convite
mascarado em 24 DIP/negrito e canal local de uso único para os agentes novos.
Não usa argv, propriedades MSI, ambiente, arquivos ou logs para segredos; não há
fallback após erro. [Contrato, testes e limites](windows-setup-secret-channel.md).
O canal está implementado no fonte, mas **não homologado**: metadata embutido
`setup_secret_channel_approved:false` bloqueia operação, além do bloqueio LAB.
Payload antigo mantém campo somente leitura indicando entrada no terminal.

O cadastro central pode registrar uma filial explícita e imutável na reserva
(migração 00033), com perfil schema 2 e campo somente leitura no WPF. Isso não
transforma JSON em autorização autenticada de captura. O vínculo operacional,
clock e custódia real ainda precisam de homologação. O teste de conexão pode
ser executado separadamente de salvar identidade em agentes com capacidade
confirmada; payload antigo não ganha esse comando por fallback.
Ver [recorte dos itens 1–3 e limites exatos](windows-installer-next-three.md).

### Continuação restrita, sem reinstalação

`InstallationAssessment.cs` exige quinze condições positivas; ausência de prova
não vira sucesso. `NativeInstallationProbe.cs` lê apenas binários, registro/estado
do serviço, versão/produto MSI e journal de instalação reconhecido. Confere
arquitetura PE de agente/updater, hashes do pacote, volumes locais fixos NTFS,
ancestrais sem reparse, conta/ImagePath/início Manual/estado parado, ausência de
outra arquitetura e **ausência completa do diretório de estado do agente**.
Não abre configuração, SQLite, ciphertext ou spool para tentar adotá-los.

Se houver journal do teste local, exige baseline histórica explicitamente
vinculada à tentativa 1619, ACL/proprietário privados e entradas/conteúdo de
intenção/resultado compatíveis com a retomada confirmada. Baseline JSON externa
não autoriza operação: serve somente para selecionar o histórico a comparar.
Tentativa WPF anterior/desconhecida, estado já configurado, versão diferente,
erro de acesso ou prova incompleta bloqueiam o caminho; sem limpeza ou retry.

A admissão é somente leitura e fechar nessa etapa não cria outra tentativa.
Antes de configurar, o adapter relê a prova sob mutex e só então grava intenção
nova, privada e durável. Preserva todo o journal original. Exceção no adapter
bloqueia a sessão; não existe retomada genérica de configuração incerta.

**Nenhum gate de assinatura foi flexibilizado.** Binários LAB originais não
ganham confiança de produção porque seus hashes coincidem. Uma instalação LAB
sem assinatura não pode ser promovida/configurada por esse caminho. Uma futura
estratégia de atualização confiável precisa de autorização e homologação próprias;
não reinstalar por cima, remover journals, iniciar serviço ou alterar ACLs como
atalho. O recorte de continuação ainda não foi exercido operacionalmente.

## Build offline

Usar MSIs e os agentes **correspondentes**, preservados na mesma entrega de
laboratório, e os seis NuGet fixados em `installer/preview-wpf/wpfui.lock.json`.
Não misturar binários atuais de `bin/` com um MSI congelado de outra compilação.
Nenhum MSI/EXE anterior é sobrescrito e nenhum runtime/SDK é instalado.

```powershell
python scripts/build_agent_setup.py --ui wpf --wpf-package-directory <cache-local> --version 0.1.0 --central-origin https://ingest.synthetic.invalid --amd64-msi <pacote-congelado>\amd64\agent.msi --amd64-agent <pacote-congelado>\amd64\agent.exe --386-msi <pacote-congelado>\386\agent.msi --386-agent <pacote-congelado>\386\agent.exe --output <nova-pasta>\CRMF-Setup-WPF-lab.exe --lab-unsigned
python -m unittest discover -s tests -p test_build_agent_wpf_setup.py -v
```

Builder não executa o WinExe operacional/elevado. Executa console separado, sem
manifest de elevação, com hashes/perfil e **adapter exclusivamente em memória**;
também monta 36 combinações de janela WPF (9 estados × 2 temas × 2 modos de
entrada), sem backend nativo. A fixture testa as 32.768 combinações dos quinze critérios de admissão,
limites de cabeçalho PE e a sequência de continuação sem efeito de instalação. Valida o perfil realmente produzido pelo C# com `managed-profile-check`
dos agentes amd64/386 correspondentes, sem estado, credenciais, ERP ou rede.
Recibo diferencia testes, fontes, dependências, instalação não executada e
produção não aprovada. Falhas preservam stdout/stderr binários na pasta nova.

## Diagnóstico independente, somente leitura

`scripts/build_continuation_diagnostics.py` recebe o recibo WPF e produz outro
EXE, sem WPF/DLLs de fornecedor, MSI embutido ou código do adapter operacional.
Compartilha apenas `SetupPackage.cs`, avaliação e probe. O builder executa
somente `--self-test` de metadata em console não elevado; não consulta instalação.
O WinExe diagnóstico não é executado pelo builder.

O operador pode executar somente esse diagnóstico quando expressamente indicado.
O manifest pede administração para ler o journal privado, sem alterar suas ACLs.
Gera apenas um JSON novo junto ao diagnóstico; não executa agente, configuração,
repair, serviço, ERP ou pareamento. Bloqueio do Windows exige parar, não contornar
proteções. `compatible_files_only` não é autorização: assinatura/custódia e ACL
efetiva da conta virtual não são homologadas por esse relatório. O adapter real
não importa esse resultado: consulta o estado atual novamente antes de agir.

```powershell
python scripts/build_continuation_diagnostics.py --bootstrap-receipt <recibo-WPF-lab.json> --output <nova-pasta>\CRMF-Verificar-Continuacao.exe --acknowledge-read-only
```

## Revisão de segurança parcial — item 2

O canal gráfico passou a criar o filho com lista explícita de três handles,
`STARTUPINFOEX` e imports de sistema restritos a `System32`. Há controle positivo
de herança ambiente e testes em pais CLR de 32/64 bits, sem efeitos instalados.
A importação de `WinVerifyTrust` também declara `System32`.
[Achados, limitações e próximo requisito de loader](windows-installer-security-review.md).
O item 2 continua aberto. Existe agora uma [base nativa de inspeção](windows-native-loader.md),
com recursos embutidos e validação antes de carregar CLR/WPF, mas ela não extrai,
eleva ou inicia o worker. Um [módulo separado de staging/handoff](windows-protected-staging.md)
foi implementado em fonte e testado com adapters sintéticos/primitivas não elevadas
em 32/64 bits, mas não foi integrado ao inspector. Admissão do editor/elevação,
staging privilegiado e execução WPF assinada ainda não foram homologados; não houve
aceite de segurança. O achado Windows SxS 14001
com XML adjacente malformado permanece explícito; nativo não ignora toda configuração
pré-entrada.

## Gates ainda abertos

- A distribuição lab contém DLLs junto ao EXE e o manifest operacional exige
  administrador. **Não executar esse pacote no PC de trabalho.** Conferir hashes
  antes de efeitos não comprova proteção contra carregamento/sideloading de DLL
  anterior ao primeiro efeito. Custódia/loader e assinatura antes da elevação
  precisam de revisão e homologação, além da assinatura dos payloads.
- Não houve teste do adapter nativo: MSI/SCM, ACL efetiva, DPAPI, reboot, offline,
  desinstalação ou falhas reais continuam dependentes de ambiente autorizado.
- Galeria aprovada não é aceite desta composição operacional: faltam teclado,
  acessibilidade, DPI/monitores e Windows alvo.
- Central/schema/gateway/SMTP, código expirado com mesma identidade, vínculo de
  filial, coleta/scheduler e comandos duráveis continuam pendentes.

Ver [fluxo completo e pendências](device-installation.md) e
[prévia aprovada](../runbooks/windows-installer-visual-preview.md).
