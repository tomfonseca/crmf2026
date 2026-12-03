# Prévia visual do assistente Windows — WPF UI

A prévia atual usa **WPF UI 4.3.0**, por escolha do usuário após rejeitar o
experimento AntdUI. É uma aplicação WPF independente, não uma nova aparência
sobre WinForms. As entregas anteriores foram preservadas.

Serve **somente para avaliar as telas**. Não é instalador, atualização ou
continuação da instalação existente. Não comprova ERP, DPAPI, permissões efetivas,
pareamento, presença, coleta ou processamento.

## Abrir e navegar

1. Na nova pasta **CRMF-Previa-WPFUI-...** entregue em Downloads, abra
   **CRMF-Previa-WPFUI.exe**, sem **Executar como administrador**.
   Mantenha o EXE, seu **`.exe.config` e todas as DLLs** na mesma pasta.
   Requer Windows com **.NET Framework 4.7.2 ou posterior** já disponível.
   A entrega não instala runtime, SDK ou componentes globais.
2. Confira **PRÉVIA** no título e o aviso permanente de dados fictícios.
3. Use **Tela** para visitar os 34 cenários e **Tema** para alternar claro/escuro.
   Os botões apenas navegam entre cenários; inclusive testes, pareamento e ativação
   são simulados. A galeria permite saltos, não autorizados no fluxo operacional.
4. Percorra o caminho normal com **Avançar**. Teste Tab/Shift+Tab, Enter e os atalhos
   **Alt+T** (Tela) e **Alt+M** (Tema). Redimensione: textos longos têm rolagem
   vertical e as ações ficam no rodapé. **Fechar prévia** e X mostram primeiro as
   consequências no cenário fictício; confirme para encerrar. Não há desfazer,
   reinstalação nem repetição de operações nesse fechamento.
5. Confira requisitos verificados/pendentes/incompatíveis, banco, teste sem salvar,
   edição simulada que invalida o teste, gravação e confirmação separadas,
   códigos expirado/inválido/usado, verificações e destino com checkbox obrigatório.
   Visite resultado incerto (sem repetir), falhas antes/depois do pareamento,
   continuação compatível/bloqueada, diagnóstico e fechamento durante operação.
6. Para testar edição sem receber segredos, use **Simular edição dos dados** após
   o teste aprovado. Os campos continuam bloqueados; o botão apenas troca o cenário.

Todos os campos são fictícios **somente leitura**, incluindo senha e código.
O conteúdo do campo de código de pareamento usa **24 DIP e negrito**, nos quatro
cenários de convite; a tipografia dos demais campos permanece inalterada.
Não informe credenciais reais. Loja/dispositivo/status são ilustrações, não
resultados de inspeção deste PC.

O EXE é **não assinado**, de prévia, sem aprovação de produção. Se SmartScreen,
antivírus ou política bloquear, **pare e informe a mensagem**; não desative
proteções nem importe certificados. Abra **PREVIA-DAS-TELAS.html** ou os PNGs de
`telas` para avaliar sem executar o EXE.

## O que não acontece

- Não embute nem executa MSI, agente ou updater.
- Não instala, inicia, para, configura ou consulta serviços.
- Não lê ProgramData/identidade/configuração/journals da instalação existente.
- Não acessa ERP, central, rede, e-mail, credenciais ou lotes.
- Não cria identidade, não usa DPAPI e não consome códigos.
- Não remove arquivos nem sugere reinstalação/reboot como recuperação automática.
- Na navegação normal não grava configuração nem estado persistente da aplicação.

A instalação existente e o CRMFAgent continuam preservados. Este EXE não é a
ferramenta de configuração/pareamento dessa instalação. Consultas de área útil e
alto contraste são apenas recursos da interface, não inspeção operacional.

## Fluxo ilustrado

1. Boas-vindas e requisitos fictícios.
2. Permissões: somente CRMFAgent, sem anunciar um segundo serviço updater.
3. Arquivos: registro inicial Manual/parado, sem ativação.
4. Configuração: testar banco RO sem salvar identidade → salvar com novo diagnóstico
   → identidade protegida → código/perfil esperado.
5. Verificações: sem consumir código; conferência do destino.
6. Parear e ativar: identidade protegida antes da solicitação; confirmação
   definitiva antes da ativação. Resultado incerto não oferece repetição.
7. Conclusão: instalação, configuração, pareamento, serviço, contato, coleta,
   recepção e processamento separados; nenhum prazo fixo para o primeiro envio.

## Build offline e verificações

Arquivos independentes do bootstrap e da prévia AntdUI:

- `installer/preview-wpf/WpfPreview.cs`
- `installer/ui/SetupCopy.cs` (somente textos, compartilhados com o bootstrap)
- `installer/preview-wpf/preview.manifest` (`asInvoker`) e `preview.config`
- `installer/preview-wpf/wpfui.lock.json` e `Microsoft-LICENSE.txt`
- `scripts/build_installer_wpf_preview.py`
- `tests/test_build_installer_wpf_preview.py`

```powershell
python -m unittest discover -s tests -p test_build_installer_wpf_preview.py -v
python scripts/build_installer_wpf_preview.py --package-directory <cache-local> --output-directory <nova-pasta> --render
```

Fornecer os **seis arquivos `.nupkg`** indicados no lock: WPF-UI 4.3.0,
WPF-UI.Abstractions 4.3.0, System.Memory 4.6.3, System.Buffers 4.6.1,
System.Numerics.Vectors 4.6.1 e System.Runtime.CompilerServices.Unsafe 6.1.2.
Origem: `https://api.nuget.org/v3-flatcontainer/<id-minúsculo>/<versão>/<id-minúsculo>.<versão>.nupkg`.
O builder **não baixa, não faz restore e não instala** nada. Requer compilador e
runtime WPF/.NET Framework locais; não exige SDK .NET moderno.

Antes de extrair, confere SHA-256/tamanho dos pacotes; depois, identidade,
versão, licença e fechamento exato das dependências no nuspec. Seleciona WPF UI e
Abstractions `net472`, dependências Microsoft `net462`. Extrai somente as DLLs
selecionadas e avisos/licenças explícitos, nunca scripts de pacote. A DLL principal
contém fontes Fluent System Icons (MIT); nenhuma fonte Segoe do sistema é copiada.
Conservam-se também os avisos de terceiros do pacote. O projeto principal é MIT,
o que não dispensa os termos específicos de ícones/fontes e dependências.

Usa `FluentWindow`, `TitleBar`, `Card`, `InfoBar`, `TextBox`, `Button`, dicionários
de controles e temas reais da WPF UI. Layout, etapas e rolagem são compostos em WPF.
Não vincula MSI, agente ou adapter operacional. O recorte do item 1 também
acrescentou boas-vindas/pré-requisitos, orientações e confirmação de fechamento
no fonte WPF operacional, conservando os gates. Os textos de preservação são
compartilhados; a composição da galeria não é idêntica à janela operacional
bloqueada (por exemplo, saída inline na prévia e diálogo no bootstrap).

O builder recusa pasta de saída já existente, compila com warnings como erros,
executa **somente a UI fictícia** e emite recibo/hashes dos arquivos. Erros do
auto-teste preservam stdout/stderr na pasta nova, sem converter falha em sucesso.
Distribui as seis DLLs, `.exe.config`, licenças e avisos junto do EXE.

Auto-teste nativo: **34 cenários × 2 temas × 2 tamanhos de janela**
(920×790 e 780×590). Confere rotas via **Enter da ação padrão WPF**, campos
bloqueados, resultado incerto sem avanço, rodapé dentro da janela e ausência de
rolagem horizontal no conteúdo. Exporta opcionalmente 136 PNGs dos controles reais;
não reutiliza imagens das referências. Também testa seis fechamentos reais da janela fictícia e Enter sem confirmação
não pode avançar para pareamento. Os 18 testes Python usam arquivos
sintéticos/checagens estáticas, sem carregar a biblioteca ou instalar serviços.
Não são sandbox ou rastreamento de todo I/O.

## Pendências antes de promover ao instalador

- O usuário aprovou o fluxo visual desta prévia. Ainda faltam evidências específicas
  de testes reais Tab/Shift+Tab/Enter/Escape, foco, leitor de tela, alto contraste,
  DPI 100/125/150/200% e troca entre monitores; não inferir esses aceites da aprovação
  do fluxo. A aprovação não habilita a instalação operacional.
- Homologação das versões/arquiteturas Windows alvo; esta entrega não comprova
  Windows Server 2016 nem determina instalar runtime nas lojas.
- Auditoria de segurança e validação da cadeia de assinatura NuGet não realizadas.
  Hashes fixam bytes recebidos por HTTPS oficial, não aprovam confiança de produção.
- Integração operacional protegida continua separada: não reinstalar ou iniciar
  o serviço existente para testar o visual; não reduzir gates de assinatura.

## Histórico preservado

O experimento anterior permanece em `installer/preview/InstallerPreview.cs`,
com `scripts/build_installer_preview.py`, lock AntdUI 2.4.21 e respectivas entregas.
Não é mais a alternativa visual escolhida. A troca para WPF UI não altera nenhum
artefato já entregue nem autoriza ativação operacional automática. A posterior
[integração de fonte ao bootstrap](../implementation/windows-wpf-bootstrap.md)
é opt-in, continua bloqueada para uso real e não substitui esta prévia.
