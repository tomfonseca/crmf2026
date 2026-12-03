# Nova jornada — etapa 1: apresentação

Quarenta estados WPF, correspondentes às 40 referências fornecidas pelo usuário.
A composição reutilizável fica em `installer/ui/JourneyScreen.cs` e
`installer/ui/JourneyView.cs`. Os dados fictícios e a navegação de demonstração
ficam **somente** nesta pasta, separados do contrato de apresentação.

## Escopo desta etapa

- Nove etapas: Requisitos, Código, Destino, Identidades, Updater,
  Acompanhamento, Banco de dados, Agente e Conclusão.
- Estados normais, pendentes, erros, resultados incertos, interrupção,
  reconciliação e retomada; diálogo de confirmação sobre fundo escurecido.
- Layout claro, largura 760 DIP, lateral de 200 DIP, campos/cartões arredondados,
  azul nas ações e estados ativos, ícones vetoriais e tipografia Segoe UI.
- Rodapé fixo, conteúdo rolável e exportação completa das telas longas, sem cortar
  o rodapé como ocorre em algumas referências de 1000 pixels de altura.
- Na janela do EXE, código, servidor, porta, banco, usuário e senha são editáveis.
  A loja/filial continua bloqueada porque representa o destino dado pela central.
  Os valores persistem apenas na memória da sessão entre as telas simuladas.
  A senha usa um controle mascarado com botão de exibição e é limpa ao fechar.
  **Use apenas dados fictícios:** este controle de demonstração não implementa
  o canal protegido de credenciais do instalador operacional.
- As exportações de referência continuam somente leitura. Editar a prévia não
  grava configuração, não faz conexão e não altera as fixtures de referência.

Ao abrir `CRMF-Previa-Instalador.exe`, aparece **diretamente a janela do instalador**,
em tamanho nativo, sem vitrine, seletor, barra Anterior/Próxima, fundo de desktop
ou uma segunda moldura. A barra de título pertence à própria janela: permite
arrastar e fechar, sem controles de minimizar/maximizar. A janela não oferece
redimensionamento manual; sua altura acompanha a etapa e o conteúdo longo rola.
O rodapé tem altura automática (mínimo de 64 DIP), preservando a borda inteira
dos botões e o espaço abaixo deles.

Os botões do instalador conduzem a demonstração: Avançar → Validar código →
Confirmar destino → identidades → updater → acompanhamento → Testar conexão →
agente → conclusão. Estados em andamento terminam após um temporizador de 1,4 s,
sem executar operações reais. Interromper abre uma janela modal sobre o instalador
escurecido; é possível continuar ou interromper e retomar na mesma sessão.
Reabrir o EXE reinicia a demonstração: não há journal ou persistência real.

Abrir registro e copiar caminho mostram uma mensagem ilustrativa, sem acessar
arquivos ou clipboard reais. A galeria HTML continua sendo um artefato **separado**
e opcional para comparar os 40 estados com as referências; nunca é a interface
de abertura do EXE.

**Não é um instalador operacional.** Não inclui nem referencia o adapter nativo,
MSI, agente ou updater; não acessa ProgramData, registro do Windows, serviços,
credenciais, DPAPI, rede, central ou ERP. Só a exportação explicitamente solicitada
grava PNGs na pasta de saída nova. O manifest é `asInvoker`; não pede UAC.

A antiga composição em `installer/bootstrap/WpfSetup.cs` e os gates operacionais
não foram modificados. A etapa 2 deverá conectar esta apresentação ao novo fluxo
real e ao journal, em vez de adaptar artificialmente os estados do fluxo antigo.
`JourneyView.ActionRequested` é somente notificação de intenção visual: botão
habilitado ou mensagem na tela não confere autorização operacional.

## Cópia fiel não é afirmação operacional

Versão 1.4.3, caminhos, destinatário, filial, horários, resultados e prazo de
primeiro envio reproduzem o **exemplo visual**. Não alteram a versão instalada,
não são inventário desta máquina e não homologam regras do Linx Big. A etiqueta
PRÉVIA no rodapé e no título da janela identifica a demonstração, sem adicionar
uma moldura de vitrine ao aplicativo.

Na etapa 2, mensagens de sucesso, retomada, conta de serviço, tentativas de
heartbeat, paths e prazo de envio devem refletir contratos/evidências reais.
Particularmente, o updater atual usa LocalSystem; o agente usa conta virtual;
nenhuma migração de conta, promessa de coleta ou SLA de cinco minutos foi
implementado por estas telas. Origem, destino e filial devem vir da central
validada, não das fixtures. Segredos exigirão o canal gráfico protegido próprio,
sem transformar os controles de demonstração em armazenamento operacional de
senha/código. O rascunho editável existe somente na memória da aplicação visual.

## Build e apresentação

`scripts/build_installer_journey_preview.py` recebe os mesmos seis NuGets locais
fixados por `installer/preview-wpf/wpfui.lock.json`. Verifica os pacotes pelo loader
offline existente; não baixa dependências nem instala SDK/runtime.

O builder compila apenas quatro fontes de apresentação/fixtures em uma pasta
nova. `--render` executa somente o host visual `asInvoker` para produzir as 40
imagens reais dos controles WPF e 12 capturas da janela direta. O modo técnico
`--render-window <pasta-nova>` exporta somente estas últimas. Não é suite de testes
nem ensaio de serviço.

### Regressão de interação da janela

`tests/check_installer_journey_interaction.ps1 -Directory <build-confiável>` pode
ser executado explicitamente com `powershell.exe -NoProfile -STA -File ...`.
Abre uma instância própria fora da tela: verifica `WM_NCHITTEST` da barra,
exclusão de botões/conteúdo, edição por UI Automation, máscara da senha e retenção
de valores sintéticos entre etapas. Também verifica clipping dos botões em sete
etapas, existência apenas do botão Fechar na barra e ausência dos estilos nativos
de minimizar/maximizar. Não registra valores e não controla a janela
do usuário, serviços ou um instalador operacional. Isso não executa as suites
Go/Python nem homologa contas, DPAPI, banco ou instalação real.

O defeito de arraste da v2 vinha de `FluentWindow` reaplicar `WindowChrome` depois
do construtor, zerando `CaptionHeight`. O override de `SetWindowChrome` preserva
a região nativa da barra em cada reaplicação; não simula deslocamento por pixels.

A entrega inclui:

- `PREVIA-DAS-TELAS.html`: galeria offline com navegação e comparação lado a lado;
- `telas/`: PNGs renderizados, um por referência;
- `referencias/`: cópias das referências locais, se explicitamente fornecidas;
- `CRMF-Previa-Instalador.exe`: janela direta do instalador, com `.config`, DLLs e licenças;
- `janela/`: 12 capturas da janela real, sem o cenário de desktop das referências;
- `visual-preview.receipt.json`: hashes, dependências, fontes e limites.

O EXE é não assinado e exclusivo para avaliar a interface. Se uma política ou
proteção bloquear, não contornar: usar a galeria HTML/PNGs. Acessibilidade, teclado,
alto contraste e DPI/monitores reais ainda exigem aceite específico. Não há
aprovação de distribuição/segurança do instalador operacional nesta etapa.
