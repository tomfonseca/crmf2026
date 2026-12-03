# Componentes visuais para o assistente Windows — pesquisa

Consulta às fontes primárias em **29/11/2026**. Escopo: melhorar a prévia e,
posteriormente, a interface do instalador Windows. Não trata das SPAs QG/Dash.
A comparação inicial abaixo foi documental, sem instalar SDK/aplicativo. Os
experimentos posteriores são registrados separadamente: **AntdUI foi rejeitada
pelo usuário, que pediu WPF UI; a prévia atual usa WPF UI 4.3.0**. Nenhuma das
experiências equivale a adoção no instalador operacional.

## Contexto e recomendação inicial — histórica

No início da pesquisa, a prévia era C#/WinForms sobre .NET Framework, compilada
por `scripts/build_installer_preview.py`, sem dependências gráficas externas. O
bootstrap operacional é separado; não confundir a galeria com a instalação real.
[Prévia e limites](../runbooks/windows-installer-visual-preview.md).

**Recomendação para experimentar primeiro: AntdUI**, mantendo WinForms. É a
candidata com correspondência mais direta entre componentes prontos e os PNGs
aprovados: etapas, campos com borda arredondada, painéis, alertas e indicadores de
progresso. Essa adequação é uma avaliação de desenho, não um benchmark ou
homologação de acessibilidade/compatibilidade.

A seleção definitiva depende de uma pequena comparação visual na prévia, de
versão estável fixada e dos testes abaixo. Não migrar o runtime operacional nem
exigir instalação de .NET/SDK nas lojas somente para realizar o experimento.

## Escolha posterior e experimento aplicado

Após a pesquisa, o usuário escolheu **AntdUI**. A prévia passou a usar a versão
estável **2.4.21**, com artefatos fixados em `installer/preview/antdui.lock.json`.
O pacote oficial NuGet e a DLL `net40` são conferidos por SHA-256/tamanho; o
nuspec selecionado não declara dependências transitivas para esse framework.
Etapas, campos, botões, alertas e progresso agora usam controles reais da
biblioteca; animações ficam desligadas. O builder recebe o pacote local e não
faz restore de rede. A licença Apache-2.0 acompanha a nova entrega.

É um experimento visual isolado, não adoção no bootstrap operacional. Não altera
a instalação existente nem encerra os testes de acessibilidade/Windows alvo.
[Build e limites atualizados](../runbooks/windows-installer-visual-preview.md).

## Escolha atual: WPF UI

O usuário rejeitou o resultado AntdUI e solicitou **WPF UI**. Foi criada uma
prévia WPF independente em `installer/preview-wpf/WpfPreview.cs`, com
`FluentWindow`, `TitleBar`, `Card`, `InfoBar`, `TextBox`, `Button` e temas da
biblioteca. Os 23 cenários e a separação de verificações/pareamento/ativação
permanecem; nenhum fluxo operacional foi conectado.

Versão estável **4.3.0**, commit NuGet
`153baadeaf475875a81a4605881ca5c2dbe53972`. O lock
`installer/preview-wpf/wpfui.lock.json` fixa SHA-256/tamanho de seis pacotes,
TFMs selecionados e dependências transitivas. O builder recebe arquivos locais,
sem restore de rede ou instalação global. Usa .NET Framework **4.7.2+** já
existente, sem exigir SDK/runtime .NET moderno para o experimento.

Conservam-se MIT, avisos de terceiros WPF UI e licença Microsoft. Inspeção dos
recursos da DLL selecionada identificou somente as fontes **Fluent System Icons
Filled/Regular**, não redistribuição de fonte Segoe do Windows. Os avisos de
terceiros do pacote são mantidos integralmente, inclusive suas restrições.
Fontes do sistema não são copiadas para a entrega.

SHA-256 fixa integridade, não é auditoria ou validação da cadeia NuGet. Faltam
aceite visual humano, teclado físico, alto contraste, leitor de tela, DPI real e
Windows alvo. A prévia AntdUI e todas as entregas anteriores permanecem intactas.
[Uso, build offline e limites](../runbooks/windows-installer-visual-preview.md).

## Comparação original

| Biblioteca | Tecnologia/licença | Evidência e adequação | Custo/limite da adoção |
| --- | --- | --- | --- |
| **AntdUI** | WinForms; **Apache-2.0** | README documenta temas claro/escuro, SVG, DPI e desenho GDI. Catálogo inclui `Steps`, `Input`, `Button`, `Panel`, `Alert`, `Progress`, `Tag`, `Descriptions` e layouts. Fonte declara targets `net40`, `net46`, `net48` e .NET moderno. [A1–A5] | Melhor candidata para reproduzir o desenho atual. Controles desenhados pela biblioteca precisam de validação real de teclado, leitura de tela e contraste. Compatibilidade declarada não é teste no nosso EXE. |
| **Krypton Standard Toolkit** | WinForms; **BSD-3-Clause** | Toolkit com botões/campos, paletas e temas Windows/Office/Visual Studio. Repositório oficial informa suporte a famílias .NET Framework e .NET moderno; README distingue Stable/Canary/Nightly e mudanças incompatíveis. [K1–K3] | Alternativa para aparência mais tradicional de aplicativo Windows. Etapas/cards do desenho exigem composição. Conferir o framework suportado pela versão efetivamente escolhida e as dependências; fonte consultada referencia `System.Memory` em .NET Framework. |
| **ReaLTaiizor** | WinForms; **MIT** | Biblioteca de controles com várias famílias de tema. README indica .NET Framework >=4.8; projeto fonte declara `net48`, `net481` e targets modernos. [R1–R3] | Alternativa para customização estética. Eu escolheria uma única família visual; misturar famílias tende a perder consistência. Não presumir suporte ao framework mínimo da prévia sem rever os targets. |
| **WPF UI** | **WPF**, não WinForms; **MIT** | Interface Fluent, temas, navegação e componentes adicionais. Exemplo oficial usa `FluentWindow`, `Card`, `Button`, `ThemesDictionary`. Projeto contém targets .NET Framework e .NET moderno. [W1–W3] | Boa opção se houver decisão separada por WPF. Não é substituição direta dos controles atuais: exige portar UI/build/testes. Não recomendada como primeiro passo deste instalador. |

Licenças acima são as dos projetos principais consultados. Uso comercial e
redistribuição exigem cumprir seus termos, conservar avisos e conferir também
licenças de dependências, ícones e fontes. Não equivalem a garantia, suporte
contratual ou aprovação jurídica de um pacote ainda não selecionado.

## Correspondência sugerida: AntdUI e o layout aprovado

| Elemento da interface | Componente candidato | Observação |
| --- | --- | --- |
| Etapas na lateral | `Steps`, `Vertical=true` | Documentação define `Current` e `Status`. No fluxo real, clicar em etapa não deve permitir saltar autorizações. [A3] |
| Servidor, banco, usuário, senha e código | `Input` | Documenta `ReadOnly`, `UseSystemPasswordChar`, `Radius` e cores de foco/erro. Na prévia os campos continuam fictícios/bloqueados. Senha mascarada não é, por si só, armazenamento protegido. [A4] |
| Avançar, voltar, testar e confirmar | `Button` | Separar aparência de ação: estados de habilitação continuam controlados pelo fluxo, não pela biblioteca. [A1] |
| Requisitos, resumo e destino esperado | `Panel` + `Descriptions`/`Label` | Ajustar margens, tipografia e largura à referência; usar composição mínima. [A1] |
| Informação, erro e resultado incerto | `Alert` | Disponível no catálogo e documentado como feedback. Não usar notificação efêmera para resultado incerto. [A1, A5] |
| Instalação/ativação em andamento | `Progress` + `Spin` | Barra apenas com progresso mensurável; indeterminado quando necessário. Sem percentual ou prazo inventados no fluxo real. [A1] |
| Estados no resumo | `Tag`/`Badge` + texto | Texto explícito além de cor; separar serviço, contato, coleta, recepção e processamento. [A1] |
| Linhas e distribuição | `Divider`, `GridPanel`/`StackPanel` | Usar apenas os layouts necessários; rodapé acessível e conteúdo com rolagem vertical. [A1] |

## O que validar antes de integrar

1. **Versão/pacote:** escolher release estável, fixar versão e integridade, conferir
   arquivos distribuídos, TFMs e dependências transitivas do pacote real. Branch
   de desenvolvimento não comprova o conteúdo do NuGet. Não executar demos
   baixadas nem instalar ferramentas globalmente como parte da pesquisa.
2. **Build atual:** o builder usa `csc.exe` diretamente, sem restore NuGet. A adoção
   exigirá fornecer referências/arquivos de runtime de forma explícita e
   reproduzível. Compatibilidade WinForms não significa alteração zero do build.
3. **Experimento isolado:** aplicar primeiro em três telas da prévia — banco,
   etapas/progresso e erro/resultado incerto — sem conectar APIs reais. Manter a
   entrega anterior e gerar um pacote novo, sem sobrescrever.
4. **Windows alvo:** verificar 32/64 bits, Windows 10/11 e Server 2016+ relevantes,
   sem pressupor que efeitos de borda/janela modernos funcionam em todos eles.
   Não alterar a instalação existente para testar.
5. **Acessibilidade:** Tab/Shift+Tab/Enter/Escape, foco visível, nomes e estados via
   UI Automation/leitor de tela, alto contraste e textos longos em português.
   Documentação de tema/DPI não substitui esses testes.
6. **Escala/layout:** DPI real 100/125/150/200%, mudança entre monitores, área
   útil pequena, rolagem, botões fixos e ausência de texto cortado.
7. **Offline/segurança:** UI sem fonte/CDN/recurso remoto; sem solicitações de
   rede, telemetria, atualização automática ou endpoints extras não revisados.
   Não confundir disponibilidade de controles com auditoria da biblioteca.
8. **Limites operacionais:** biblioteca visual não implementa DPAPI, pareamento,
   assinatura do instalador, serviço, coleta ou recuperação. Tudo permanece nos
   módulos e controles próprios. Não reduzir gates de assinatura para embalar UI.

## Fontes primárias

### AntdUI

- **A1:** [Repositório e catálogo oficial](https://github.com/AntdUI/AntdUI).
- **A2:** [Projeto/targets da biblioteca](https://github.com/AntdUI/AntdUI/blob/main/src/AntdUI/AntdUI.csproj).
- **A3:** [Documentação de Steps](https://github.com/AntdUI/AntdUI/blob/main/doc/wiki/en/Control/Steps.md).
- **A4:** [Documentação de Input](https://github.com/AntdUI/AntdUI/blob/main/doc/wiki/en/Control/Input.md).
- **A5:** [Documentação de Alert](https://github.com/AntdUI/AntdUI/blob/main/doc/wiki/en/Control/Alert.md).
- **A6:** [Licença Apache-2.0](https://github.com/AntdUI/AntdUI/blob/main/LICENSE).

### Krypton

- **K1:** [Repositório, temas, suporte e versões](https://github.com/Krypton-Suite/Standard-Toolkit).
- **K2:** [Projeto fonte do Toolkit](https://github.com/Krypton-Suite/Standard-Toolkit/blob/master/Source/Krypton%20Components/Krypton.Toolkit/Krypton.Toolkit%202022.csproj).
- **K3:** [Licença BSD-3-Clause](https://github.com/Krypton-Suite/Standard-Toolkit/blob/master/LICENSE).

### ReaLTaiizor

- **R1:** [Repositório e apresentação](https://github.com/Taiizor/ReaLTaiizor).
- **R2:** [Projeto/targets](https://github.com/Taiizor/ReaLTaiizor/blob/develop/src/ReaLTaiizor/ReaLTaiizor.csproj).
- **R3:** [Licença MIT](https://github.com/Taiizor/ReaLTaiizor/blob/develop/LICENSE).

### WPF UI

- **W1:** [Repositório e exemplos oficiais](https://github.com/lepoco/wpfui).
- **W2:** [Projeto/targets](https://github.com/lepoco/wpfui/blob/main/src/Wpf.Ui/Wpf.Ui.csproj).
- **W3:** [Licença MIT](https://github.com/lepoco/wpfui/blob/main/LICENSE).
- **W4:** [NuGet WPF-UI 4.3.0](https://www.nuget.org/packages/WPF-UI/4.3.0), [pacote oficial](https://api.nuget.org/v3-flatcontainer/wpf-ui/4.3.0/wpf-ui.4.3.0.nupkg).
- **W5:** [Fonte fixada pelo pacote](https://github.com/lepoco/wpfui/tree/153baadeaf475875a81a4605881ca5c2dbe53972).
- **W6:** [Licença Microsoft no commit declarado por System.Memory](https://github.com/dotnet/maintenance-packages/blob/f62ca0009b038cab4725a720f386623a969d73ad/LICENSE).

As fontes em branches são mutáveis; esta pesquisa registra o que foi consultado,
não uma versão aprovada para distribuição. Antes da adoção, repetir a conferência
contra a versão estável fixada e conservar os avisos correspondentes.
