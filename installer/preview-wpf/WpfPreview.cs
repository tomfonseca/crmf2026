// Isolated visual preview: no agent/installer references, credentials, network or service APIs.
using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Windows;
using System.Windows.Automation;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using System.Windows.Threading;
using Wpf.Ui.Appearance;
using Wpf.Ui.Markup;
using Ui = Wpf.Ui.Controls;
using CRMF.SetupUI;

namespace CRMF.WpfPreview
{
    internal sealed class Scene
    {
        internal string Id, Name, Title, Next;
        internal int Step;
        internal Scene(string id, string name, int step, string title, string next)
        { Id = id; Name = name; Step = step; Title = title; Next = next; }
        public override string ToString() { return Name; }
    }
    internal static class Catalog
    {
        internal static readonly string[] Steps = { "Boas-vindas", "Permissões", "Arquivos", "Configuração", "Verificações", "Parear e ativar", "Conclusão" };
        internal static readonly Scene[] Scenes = {
            new Scene("welcome", "01 · Boas-vindas", 0, "Bem-vindo à instalação do agente", "requirements-ready"),
            new Scene("requirements", "01 · Requisito não atendido", 0, "Requisito incompatível", null),
            new Scene("permissions", "02 · Permissões", 1, "Permissões necessárias", "files"),
            new Scene("files", "03 · Preparação dos arquivos", 2, "Preparando os arquivos", "bank"),
            new Scene("bank", "04 · Banco do ERP", 3, "Conexão com o banco do Linx Big", "bank-ok"),
            new Scene("bank-error", "04 · Banco: erro", 3, "Conexão com o banco do Linx Big", "bank-ok"),
            new Scene("bank-ok", "04 · Banco: teste aprovado", 3, "Conexão testada, identidade não salva", "saving"),
            new Scene("code", "04 · Código e perfil esperado", 3, "Código de pareamento", "testing"),
            new Scene("expired", "04 · Código expirado", 3, "Código de pareamento", "code"),
            new Scene("invalid", "04 · Código inválido", 3, "Código de pareamento", "code"),
            new Scene("used", "04 · Código já utilizado", 3, "Código de pareamento", "code"),
            new Scene("testing", "05 · Verificações em andamento", 4, "Verificações de conexão", "review"),
            new Scene("test-fail", "05 · Verificações: falha", 4, "Verificações não concluídas", "testing"),
            new Scene("review", "05 · Conferência do destino", 4, "Confira o destino do pareamento", "pairing"),
            new Scene("pairing", "06 · Pareamento em andamento", 5, "Confirmando o pareamento", "paired"),
            new Scene("uncertain", "06 · Resultado não confirmado", 5, "Pareamento não confirmado", null),
            new Scene("paired", "06 · Pareamento confirmado", 5, "Pareamento confirmado", "activation"),
            new Scene("activation", "06 · Ativação", 5, "Ativando o agente", "success"),
            new Scene("success", "07 · Conclusão", 6, "Configuração concluída", null),
            new Scene("failed-before", "Falha · Antes do pareamento", 4, "A configuração não foi concluída", null),
            new Scene("failed-after", "Falha · Depois do pareamento", 5, "A ativação não foi concluída", null),
            new Scene("existing", "Instalação existente", 0, "Instalação existente detectada", null),
            new Scene("cancel", "Saída · Estado preservado", 0, "Prévia interrompida", null),
            new Scene("requirements-pending", "01 · Requisitos pendentes", 0, "Verificações ainda pendentes", null),
            new Scene("requirements-ready", "01 · Requisitos verificados", 0, "Requisitos do exemplo conferidos", "permissions"),
            new Scene("bank-dirty", "04 · Conexão alterada", 3, "Dados alterados: teste invalidado", "bank-ok"),
            new Scene("saving", "04 · Salvando configuração", 3, "Protegendo a configuração e identidade", "saved"),
            new Scene("saved", "04 · Configuração salva", 3, "Configuração protegida", "code"),
            new Scene("config-uncertain", "04 · Configuração incerta", 3, "Gravação não confirmada", null),
            new Scene("existing-eligible", "Continuação · Exemplo compatível", 0, "Conferir antes de continuar", "bank"),
            new Scene("existing-blocked", "Continuação · Estado incompatível", 0, "Continuação bloqueada", null),
            new Scene("diagnostics", "Ajuda · Diagnóstico seguro", 4, "Como solicitar diagnóstico", null),
            new Scene("exit", "Saída · Conferir consequências", 6, "Antes de fechar", null),
            new Scene("busy-close", "Saída · Operação em andamento", 5, "Aguarde a operação em andamento", null)
        };
        internal static int Index(string id)
        {
            for (int i = 0; i < Scenes.Length; i++) if (Scenes[i].Id == id) return i;
            throw new ArgumentException("Unknown preview scene");
        }
    }

    internal sealed class PreviewWindow : Ui.FluentWindow
    {
        readonly Grid root = new Grid(), sidebar = new Grid();
        readonly StackPanel body = new StackPanel(), actions = new StackPanel();
        readonly ScrollViewer scroll = new ScrollViewer();
        readonly ComboBox scenes = new ComboBox(), themes = new ComboBox();
        readonly Ui.TitleBar titleBar = new Ui.TitleBar();
        readonly Border safety = new Border();
        readonly Stack<string> history = new Stack<string>();
        readonly List<Ui.TextBox> inputs = new List<Ui.TextBox>();
        readonly bool automated;
        bool changing, allowClose;
        string closingFrom = "welcome";
        CheckBox destinationConfirm;
        Brush text, muted, line, surface, accent;
        internal Ui.Button Primary;
        internal Scene Current { get { return Catalog.Scenes[scenes.SelectedIndex]; } }
        internal int ThemeIndex { get { return themes.SelectedIndex; } }

        internal PreviewWindow(bool automated = false)
        {
            this.automated = automated;
            Closing += delegate(object sender, System.ComponentModel.CancelEventArgs e) {
                if (this.automated || allowClose) return;
                if (Current.Id == "exit") { allowClose = true; return; }
                e.Cancel = true; closingFrom = Current.Id; Go("exit");
            };
            Title = "CRM Farma · WPF UI · PRÉVIA VISUAL";
            Width = Math.Min(920, SystemParameters.WorkArea.Width - 40);
            Height = Math.Min(790, SystemParameters.WorkArea.Height - 40);
            MinWidth = Math.Min(740, SystemParameters.WorkArea.Width - 20);
            MinHeight = Math.Min(560, SystemParameters.WorkArea.Height - 20);
            WindowStartupLocation = WindowStartupLocation.CenterScreen;
            ExtendsContentIntoTitleBar = true;
            WindowBackdropType = Ui.WindowBackdropType.None;
            WindowCornerPreference = Ui.WindowCornerPreference.Round;
            FontFamily = new FontFamily("Segoe UI"); FontSize = 14;
            UseLayoutRounding = true; SnapsToDevicePixels = true;
            TextOptions.SetTextFormattingMode(this, TextFormattingMode.Display);
            Content = root;
            foreach (double h in new[] { 38.0, 48.0, 46.0, -1.0, 64.0 })
                root.RowDefinitions.Add(new RowDefinition { Height = h < 0 ? new GridLength(1, GridUnitType.Star) : new GridLength(h) });
            titleBar.Title = "Instalação do agente CRM Farma · PRÉVIA";
            titleBar.FontSize = 12; titleBar.ForceShutdown = false;
            root.Children.Add(titleBar);
            var toolbar = new Grid { Margin = new Thickness(18, 5, 18, 5) };
            toolbar.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(44) });
            toolbar.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            toolbar.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(62) });
            toolbar.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(112) });
            toolbar.Children.Add(new Label { Content = "_Tela:", VerticalAlignment = VerticalAlignment.Center, Target = scenes });
            scenes.ItemsSource = Catalog.Scenes; scenes.MinHeight = 32; scenes.Margin = new Thickness(0, 0, 12, 0);
            AutomationProperties.SetName(scenes, "Tela de demonstração");
            toolbar.Children.Add(scenes); Grid.SetColumn(scenes, 1);
            var themeLabel = new Label { Content = "Te_ma:", Target = themes, VerticalAlignment = VerticalAlignment.Center };
            toolbar.Children.Add(themeLabel); Grid.SetColumn(themeLabel, 2);
            themes.ItemsSource = new[] { "Claro", "Escuro" }; themes.MinHeight = 32;
            AutomationProperties.SetName(themes, "Tema da prévia");
            toolbar.Children.Add(themes); Grid.SetColumn(themes, 3);
            root.Children.Add(toolbar); Grid.SetRow(toolbar, 1);
            safety.Padding = new Thickness(18, 8, 18, 8);
            safety.Child = new TextBlock { Text = "PRÉVIA VISUAL  ·  Dados fictícios. Sem instalação, ERP, rede ou alteração de serviços.", TextWrapping = TextWrapping.Wrap, FontSize = 12 };
            root.Children.Add(safety); Grid.SetRow(safety, 2);

            var middle = new Grid();
            middle.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(190) });
            middle.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            sidebar.Margin = new Thickness(0);
            middle.Children.Add(sidebar);
            body.Margin = new Thickness(28, 24, 28, 20);
            scroll.Content = body;
            scroll.VerticalScrollBarVisibility = ScrollBarVisibility.Auto;
            scroll.HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled;
            middle.Children.Add(scroll); Grid.SetColumn(scroll, 1);
            root.Children.Add(middle); Grid.SetRow(middle, 3);
            var footer = new Border { BorderThickness = new Thickness(0, 1, 0, 0), Padding = new Thickness(18, 11, 18, 11) };
            var footGrid = new Grid();
            footGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            footGrid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            var version = new TextBlock { Text = "WPF UI · PRÉVIA NÃO ASSINADA", FontSize = 10, VerticalAlignment = VerticalAlignment.Center };
            footGrid.Children.Add(version);
            actions.Orientation = Orientation.Horizontal;
            footGrid.Children.Add(actions); Grid.SetColumn(actions, 1);
            footer.Child = footGrid; root.Children.Add(footer); Grid.SetRow(footer, 4);
            scenes.SelectionChanged += delegate { if (!changing) { history.Clear(); Render(); } };
            themes.SelectionChanged += delegate { if (!changing) Render(); };
            changing = true; scenes.SelectedIndex = 0; themes.SelectedIndex = 0; changing = false;
            Render();
        }
        static SolidColorBrush Color(string value) { return (SolidColorBrush)new BrushConverter().ConvertFromString(value); }
        internal void Select(int index, int theme)
        { changing = true; scenes.SelectedIndex = index; themes.SelectedIndex = theme; changing = false; history.Clear(); Render(); }
        void Theme()
        {
            bool dark = ThemeIndex == 1;
            ApplicationTheme selected = SystemParameters.HighContrast ? ApplicationTheme.HighContrast : dark ? ApplicationTheme.Dark : ApplicationTheme.Light;
            ApplicationThemeManager.Apply(selected, Ui.WindowBackdropType.None, false);
            titleBar.ApplicationTheme = selected;
            text = Color(dark ? "#EEEEEE" : "#333333"); muted = Color(dark ? "#B8B8B8" : "#686868");
            surface = Color(dark ? "#1D1D1D" : "#F8F9FB"); line = Color(dark ? "#424242" : "#E2E5E9");
            accent = Color(dark ? "#80C4FF" : "#0867BB");
            Background = Color(dark ? "#252525" : "#FFFFFF"); Foreground = text;
            if (SystemParameters.HighContrast)
            { text = SystemColors.WindowTextBrush; muted = text; surface = SystemColors.WindowBrush; line = text; accent = SystemColors.HotTrackBrush; Background = surface; Foreground = text; }
            sidebar.Background = surface;
            safety.Background = SystemParameters.HighContrast ? surface : Color(dark ? "#173247" : "#EAF4FF");
            ((TextBlock)safety.Child).Foreground = accent;
        }
        TextBlock Text(string value, Brush color, double size, FontWeight weight)
        { return new TextBlock { Text = value, Foreground = color, FontSize = size, FontWeight = weight, TextWrapping = TextWrapping.Wrap }; }
        void Paragraph(string value)
        { var block = Text(value, muted, 13, FontWeights.Normal); block.Margin = new Thickness(0, 0, 0, 18); block.LineHeight = 21; body.Children.Add(block); }
        void Notice(string message, Ui.InfoBarSeverity severity)
        {
            var notice = new Ui.InfoBar { IsOpen = true, IsClosable = false, Severity = severity,
                Title = severity == Ui.InfoBarSeverity.Error ? "Verificação necessária" : severity == Ui.InfoBarSeverity.Warning ? "Estado preservado" : "Importante",
                Message = message, Margin = new Thickness(0, 0, 0, 18) };
            AutomationProperties.SetName(notice, notice.Title + ". " + message);
            body.Children.Add(notice);
        }
        void Card(string title, params string[] rows)
        {
            var stack = new StackPanel();
            var heading = new Border { Padding = new Thickness(16, 13, 16, 13), BorderBrush = line, BorderThickness = new Thickness(0, 0, 0, 1), Child = Text(title, text, 14, FontWeights.SemiBold) };
            stack.Children.Add(heading);
            for (int i = 0; i < rows.Length; i++)
            {
                var row = new Border { Padding = new Thickness(16, 12, 16, 12), BorderBrush = line, BorderThickness = i == rows.Length - 1 ? new Thickness(0) : new Thickness(0, 0, 0, 1) };
                var block = Text(rows[i], text, 13, FontWeights.Normal); block.LineHeight = 21;
                row.Child = block; stack.Children.Add(row);
            }
            body.Children.Add(new Ui.Card { Content = stack, Padding = new Thickness(0), BorderBrush = line, BorderThickness = new Thickness(1), Margin = new Thickness(0, 0, 0, 18) });
        }
        FrameworkElement Field(string name, string value, bool pairingCode = false)
        {
            var panel = new StackPanel { Margin = new Thickness(0, 0, 0, 16) };
            var input = new Ui.TextBox { Text = value, IsReadOnly = true, ClearButtonEnabled = false, MinHeight = 38, VerticalContentAlignment = VerticalAlignment.Center };
            if (pairingCode)
            {
                input.FontSize = 24;
                input.FontWeight = FontWeights.Bold;
                input.MinHeight = 48;
                input.Tag = "pairing-code";
            }
            AutomationProperties.SetName(input, name);
            AutomationProperties.SetHelpText(input, "Exemplo fictício, somente leitura. Não informe credenciais reais.");
            var label = new Label { Content = name, Target = input, Padding = new Thickness(0, 0, 0, 6), FontSize = 13 };
            panel.Children.Add(label); panel.Children.Add(input); inputs.Add(input); return panel;
        }
        void PairFields(string firstName, string firstValue, string secondName, string secondValue)
        {
            var grid = new Grid();
            grid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(2, GridUnitType.Star) });
            grid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(12) });
            grid.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            grid.Children.Add(Field(firstName, firstValue)); var second = Field(secondName, secondValue);
            grid.Children.Add(second); Grid.SetColumn(second, 2); body.Children.Add(grid);
        }
        void Profile()
        { Card("Destino esperado · exemplo fictício", "Rede: Rede Demonstração", "Loja: Unidade A · Loja Demonstração", "Dispositivo reservado: DEMO-001 (apelido ilustrativo)", "Central: ingest.synthetic.invalid · sem conexão", "UUIDs e filial do ERP dependem do vínculo autorizado pela central."); }
        void Go(string id)
        {
            if (history.Count > 0 && history.Peek() == id) history.Pop(); else history.Push(Current.Id);
            changing = true; scenes.SelectedIndex = Catalog.Index(id); changing = false; Render();
        }
        void Action(string caption, string target, bool primary)
        {
            var button = new Ui.Button { Content = caption, Appearance = primary ? Ui.ControlAppearance.Primary : Ui.ControlAppearance.Secondary,
                MinHeight = 36, MinWidth = 86, Padding = new Thickness(16, 6, 16, 6), Margin = new Thickness(8, 0, 0, 0), IsDefault = primary, Tag = target };
            if (primary)
            {
                button.Background = SystemParameters.HighContrast ? SystemColors.HighlightBrush : Color("#0867BB");
                button.Foreground = SystemParameters.HighContrast ? SystemColors.HighlightTextBrush : Brushes.White;
                button.PressedForeground = button.Foreground;
            }
            AutomationProperties.SetName(button, caption);
            AutomationProperties.SetHelpText(button, target == null ? "Fecha somente a prévia." : "Navega entre cenários fictícios; não executa operações reais.");
            button.Click += delegate { if (target == null) Close(); else Go(target); };
            actions.Children.Add(button); if (primary) Primary = button;
        }
        void Example(string caption, string target)
        {
            Catalog.Index(target);
            var button = new Ui.Button { Content = caption, MinHeight = 34, Margin = new Thickness(0, 0, 0, 12), Tag = target };
            button.Click += delegate { Go(target); }; body.Children.Add(button);
        }
        string ExitExplanation()
        {
            if (new[] { "uncertain", "config-uncertain", "saving", "pairing", "activation", "failed-before", "busy-close" }.Contains(closingFrom)) return SetupCopy.Preserve + "\n\n" + SetupCopy.Uncertain;
            if (closingFrom == "success") return SetupCopy.CloseComplete;
            if (closingFrom == "paired" || closingFrom == "failed-after") return SetupCopy.ClosePaired;
            if (new[] { "saved", "code", "expired", "invalid", "used", "review", "testing", "test-fail" }.Contains(closingFrom)) return SetupCopy.CloseConfigured;
            if (closingFrom == "files" || closingFrom.StartsWith("bank") || closingFrom.StartsWith("existing")) return SetupCopy.CloseInstalled;
            return SetupCopy.CloseBefore;
        }
        void Steps()
        {
            sidebar.Children.Clear();
            var stack = new StackPanel { Margin = new Thickness(20, 24, 14, 16) };
            var brand = new StackPanel { Orientation = Orientation.Horizontal, Margin = new Thickness(0, 0, 0, 24) };
            brand.Children.Add(new Border { Background = accent, CornerRadius = new CornerRadius(6), Width = 26, Height = 26,
                Child = new TextBlock { Text = "C", Foreground = ThemeIndex == 1 ? Color("#112D42") : Brushes.White, FontWeight = FontWeights.Bold, HorizontalAlignment = HorizontalAlignment.Center, VerticalAlignment = VerticalAlignment.Center } });
            brand.Children.Add(new TextBlock { Text = "CRM Farma", FontSize = 15, FontWeight = FontWeights.SemiBold, VerticalAlignment = VerticalAlignment.Center, Margin = new Thickness(9, 0, 0, 0) });
            stack.Children.Add(brand);
            for (int i = 0; i < Catalog.Steps.Length; i++)
            {
                bool current = i == Current.Step, done = i < Current.Step;
                var row = new Grid { Height = 43 };
                row.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(29) });
                row.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
                var circle = new Border { Width = 22, Height = 22, CornerRadius = new CornerRadius(11), BorderThickness = new Thickness(current || done ? 0 : 1), BorderBrush = line,
                    Background = current ? accent : done ? Color(ThemeIndex == 1 ? "#193D2D" : "#E5F4E9") : Brushes.Transparent, HorizontalAlignment = HorizontalAlignment.Left, VerticalAlignment = VerticalAlignment.Center };
                circle.Child = new TextBlock { Text = done ? "✓" : (i + 1).ToString(), Foreground = current ? (ThemeIndex == 1 ? Color("#112D42") : Brushes.White) : done ? Color(ThemeIndex == 1 ? "#86D9A2" : "#19733B") : muted,
                    FontSize = 11, HorizontalAlignment = HorizontalAlignment.Center, VerticalAlignment = VerticalAlignment.Center };
                row.Children.Add(circle);
                var label = Text(Catalog.Steps[i], current ? text : muted, 12, current ? FontWeights.SemiBold : FontWeights.Normal);
                label.VerticalAlignment = VerticalAlignment.Center; row.Children.Add(label); Grid.SetColumn(label, 1);
                AutomationProperties.SetName(row, Catalog.Steps[i] + (current ? ", etapa atual ilustrativa" : ", ilustrativa")); stack.Children.Add(row);
            }
            sidebar.Children.Add(new ScrollViewer { Content = stack, HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled, VerticalScrollBarVisibility = ScrollBarVisibility.Auto });
        }
        internal void Render()
        {
            if (scenes.SelectedIndex < 0 || themes.SelectedIndex < 0) return;
            Theme(); Steps(); body.Children.Clear(); actions.Children.Clear(); inputs.Clear(); Primary = null; destinationConfirm = null;
            var title = Text(Current.Title, text, 22, FontWeights.SemiBold); title.Margin = new Thickness(0, 0, 0, 8); body.Children.Add(title);
            string id = Current.Id;
            switch (id)
            {
                case "welcome":
                    Paragraph(SetupCopy.Welcome); Card("O que acontece em cada etapa", SetupCopy.Stages);
                    Notice("Tudo nesta entrega é fictício. O botão percorre a simulação, sem instalar nem consultar este PC.", Ui.InfoBarSeverity.Informational);
                    Example("Ver exemplo de requisito incompatível", "requirements");
                    Example("Ver exemplo de checagens pendentes", "requirements-pending");
                    Example("Ver instalação existente (simulação)", "existing"); break;
                case "requirements": case "requirements-pending": case "requirements-ready":
                    Paragraph(SetupCopy.Prerequisites);
                    Card("Pré-requisitos · evidência simulada, não deste PC", "Verificado — Windows e runtime compatíveis no exemplo",
                        id == "requirements" ? "Incompatível — pacote sem confiança aprovada no exemplo" : id == "requirements-pending" ? "Pendente — assinatura e integridade ainda não conferidas" : "Verificado — integridade e confiança no cenário fictício",
                        "Pendente até a etapa correspondente — ERP somente leitura, filial e central",
                        "Espaço/capacidade e permissões efetivas: não medidos por esta prévia");
                    Notice(id == "requirements-ready" ? "O exemplo pode seguir à explicação de permissões. As verificações reais continuam obrigatórias antes dos efeitos." : "Não há avanço de instalação neste estado. Obtenha diagnóstico e corrija o requisito com o responsável; não contorne políticas de segurança.", id == "requirements" ? Ui.InfoBarSeverity.Error : Ui.InfoBarSeverity.Informational);
                    if (id != "requirements-ready") Example("Ver cenário corrigido (não executa correção)", "requirements-ready");
                    break;
                case "permissions":
                    Paragraph("Veja o que o instalador real precisará fazer. Esta prévia não solicita elevação.");
                    Card("Permissões e componentes", "CRMFAgent: conta virtual NT SERVICE\\CRMFAgent, inicialmente Manual e parado.", "Binários: Program Files\\CRMF. Escrita por SYSTEM/Administradores; leitura e execução por usuários autenticados.", "Dados: ProgramData\\CRMF, com acesso privado; identidade e credenciais protegidas por DPAPI.", "Rede: somente HTTPS de saída. Nenhuma porta de entrada aberta.", "ERP: usuário dedicado somente leitura. Nenhum usuário ou grant criado automaticamente.");
                    Notice("O pacote atual registra somente CRMFAgent. Updater não é anunciado como serviço instalado nem atualização automática já entregue.", Ui.InfoBarSeverity.Informational); break;
                case "files":
                    Paragraph("Exemplo de preparação: serviço inicialmente parado, com início Manual.");
                    body.Children.Add(new ProgressBar { Minimum = 0, Maximum = 100, Value = 62, Height = 6, Margin = new Thickness(0, 6, 0, 8) });
                    Paragraph("62% · progresso simulado");
                    Card("Etapas", "✓ Conferir integridade e assinatura — exemplo", "↻ Copiar binários e registrar CRMFAgent Manual/parado", "• Conferir arquivos e preservar o registro da tentativa");
                    Notice("Nenhum arquivo está sendo instalado. Configurar, parear e ativar são etapas separadas.", Ui.InfoBarSeverity.Informational); break;
                case "bank": case "bank-error": case "bank-ok": case "bank-dirty":
                    Paragraph("Informe onde está o banco do ERP da loja. Campos fictícios bloqueados nesta prévia.");
                    if (id == "bank-error") Notice("Exemplo de acesso negado. Confira usuário e senha com o responsável técnico. Não conceda permissões de escrita.", Ui.InfoBarSeverity.Error);
                    if (id == "bank-ok") Notice("Conexão RO confirmada — simulação. Nenhuma identidade foi salva e nenhum convite consumido. Salvar repetirá o diagnóstico antes de criar identidade.", Ui.InfoBarSeverity.Success);
                    if (id == "bank-dirty") Notice("Exemplo de edição: o teste anterior não confirma os dados atuais. Faça novo teste antes de considerar a conexão validada.", Ui.InfoBarSeverity.Warning);
                    PairFields("Servidor", "localhost (exemplo)", "Porta", "3306"); body.Children.Add(Field("Banco", "banco_demonstracao"));
                    PairFields("Usuário somente leitura", "usuario_demo", "Senha fictícia", "••••••••••");
                    Paragraph("Não informe credenciais reais. A senha do ERP, no fluxo real, fica protegida nesta máquina e não é enviada à central.");
                    if (id == "bank-ok") Example("Simular edição dos dados", "bank-dirty");
                    else Example("Ver erro de conexão (simulação)", "bank-error");
                    break;
                case "code": case "expired": case "invalid": case "used":
                    Paragraph("Confira o perfil esperado antes de consumir o convite."); body.Children.Add(Field("Código fictício · somente leitura", "DEMO-NÃO-VÁLIDO", pairingCode: true));
                    if (id != "code") Notice(id == "expired" ? "Convite expirado. A renovação deve preservar o dispositivo e a reserva originais; não recrie o cadastro." : id == "used" ? "Código já utilizado. Consulte o vínculo com a identidade original antes de qualquer continuação." : "Código recusado. Confira o convite recebido pelo canal autorizado; não crie outro dispositivo automaticamente.", Ui.InfoBarSeverity.Error);
                    Profile(); Notice("Formato e validade vêm da central. As verificações da próxima etapa não consomem o código.", Ui.InfoBarSeverity.Informational); break;
                case "testing": case "test-fail":
                    Paragraph("Somente verificações de leitura e conectividade, sem coleta ou pareamento.");
                    Card("Verificações · simulação", "✓ Conectar ao banco com usuário somente leitura", "✓ Conferir compatibilidade do conector", id == "test-fail" ? "✕ Central sem resposta — exemplo" : "↻ Verificar conectividade HTTPS com a central", "• Conferir o perfil e a filial autorizada", "• Pareamento definitivo: não solicitado nesta etapa");
                    Notice(id == "test-fail" ? "Preserve os arquivos. Uma falha de diagnóstico não autoriza repetir escritas nem presumir a validade do convite." : "Esta tela não consome o convite. O botão apenas mostra o cenário seguinte.", id == "test-fail" ? Ui.InfoBarSeverity.Error : Ui.InfoBarSeverity.Informational); break;
                case "review":
                    Paragraph("No fluxo real, confirme o destino antes da solicitação definitiva.");
                    Card("Verificações ilustrativas", "✓ ERP e central acessíveis", "✓ Configuração e chave original protegidas", "✓ Perfil esperado conferido; convite ainda não consumido"); Profile();
                    Notice("Confirmar pareamento é uma escrita definitiva. Nesta prévia, o botão apenas muda de tela.", Ui.InfoBarSeverity.Warning);
                    destinationConfirm = new CheckBox { Content = new TextBlock { Text = "Conferi rede, loja e dispositivo fictícios acima.", TextWrapping = TextWrapping.Wrap }, Margin = new Thickness(0, 0, 0, 16) };
                    destinationConfirm.Checked += delegate { if (Primary != null) Primary.IsEnabled = true; };
                    destinationConfirm.Unchecked += delegate { if (Primary != null) Primary.IsEnabled = false; };
                    body.Children.Add(destinationConfirm); break;
                case "pairing":
                    Paragraph("A identidade original deve estar protegida antes da solicitação.");
                    Card("Pareamento · sequência ilustrativa", "✓ Persistir configuração e chave originais", "↻ Solicitar vínculo único com o dispositivo reservado", "• Aguardar confirmação para a mesma identidade");
                    Notice("Resposta ausente exige consulta explícita com a identidade original, nunca nova chave ou repetição automática.", Ui.InfoBarSeverity.Warning); break;
                case "config-uncertain":
                    Paragraph("A gravação pode ter ocorrido, mesmo sem confirmação de retorno.");
                    Notice(SetupCopy.Uncertain, Ui.InfoBarSeverity.Warning); Card("Preservar antes de consultar", SetupCopy.Preserve, SetupCopy.Recovery);
                    break;
                case "saving":
                    Paragraph("Novo diagnóstico RO antes da gravação protegida — sequência simulada.");
                    body.Children.Add(new ProgressBar { IsIndeterminate = true, Height = 6, Margin = new Thickness(0, 6, 0, 18) });
                    Card("Salvar é diferente de testar", "Conferir os dados novamente", "Persistir configuração e identidade originais protegidas", "Não consumir o convite nesta etapa");
                    Example("Ver gravação não confirmada (simulação)", "config-uncertain"); break;
                case "saved":
                    Notice("Configuração e identidade protegidas — simulação. Convite ainda não consumido; serviço Manual/parado.", Ui.InfoBarSeverity.Success);
                    Paragraph(SetupCopy.CloseConfigured); Profile(); break;
                case "uncertain":
                    Paragraph("Uma resposta ausente não significa que a operação falhou.");
                    Notice("Não repita o pareamento, não gere outra chave e não apague os dados locais. O efeito da solicitação ainda não foi confirmado.", Ui.InfoBarSeverity.Warning);
                    Card("Estado preservado", "Identidade e configuração originais mantidas", "Serviço não ativado automaticamente", "Próximo passo real: diagnóstico e consulta explícita com a identidade original");
                    Paragraph("Não há ação de tentar novamente. Use a galeria apenas para continuar a avaliação visual."); break;
                case "paired":
                    Paragraph("Confirmação ilustrativa, sem vínculo real com a central."); Profile();
                    Card("Pareamento confirmado · exemplo", "✓ Identidade esperada confirmada", "• CRMFAgent ainda parado", "• Primeira coleta ainda não confirmada"); break;
                case "activation":
                    Paragraph("A ativação só pode ocorrer após configuração e pareamento confirmados.");
                    Card("Ativação · exemplo", "✓ Configuração e vínculo confirmados", "↻ Configurar início automático e iniciar CRMFAgent", "• Confirmar serviço e contato autenticado com a central");
                    Notice("Nenhum serviço é iniciado nesta prévia. Não há prazo fixo prometido para contato ou coleta.", Ui.InfoBarSeverity.Informational); break;
                case "success":
                    Paragraph("Resumo ilustrativo. Estes estados não descrevem este computador.");
                    Card("Resumo da configuração", "✓ Arquivos instalados — simulação", "✓ Configuração protegida — simulação", "✓ Pareamento confirmado — simulação", "✓ Serviço em execução — simulação", "• Contato com a central: ainda não confirmado", "• Primeira coleta: ainda não confirmada", "• Recepção e processamento: ainda não confirmados");
                    Paragraph("Serviço iniciado não comprova coleta ou processamento. No produto real, o agente trabalha em segundo plano, sem aplicativo para abrir."); break;
                case "failed-before": case "failed-after":
                    Paragraph("Falha ilustrativa. Os arquivos e registros existentes devem ser preservados.");
                    Notice(id == "failed-after" ? "Exemplo: o serviço não iniciou depois do pareamento confirmado." : "Exemplo: configuração interrompida antes da solicitação de pareamento.", Ui.InfoBarSeverity.Error);
                    Card("Preservar para diagnóstico", "Arquivos e registros existentes", "Configuração, identidade e credenciais protegidas, se já criadas", "Spool e lotes originais, sem nova extração", id == "failed-after" ? "Vínculo confirmado: não revogar ou substituir automaticamente" : "Validade do convite: conferir explicitamente, sem presumir");
                    Paragraph("Não reinicie, reinstale ou apague pastas para tentar novamente. Consulte o diagnóstico antes de decidir a continuação."); break;
                case "existing":
                    Paragraph("Cenário fictício. Esta prévia não inspeciona o computador.");
                    Card("Instalação existente · exemplo", "Arquivos já instalados", "CRMFAgent: parado, início Manual", "ERP: ainda não configurado", "Pareamento: ainda não realizado");
                    Notice("Preserve a instalação e os registros. A continuação real exige ferramenta compatível e conferência do estado. Esta prévia não inicia nem configura serviços.", Ui.InfoBarSeverity.Warning);
                    Example("Ver exemplo compatível (não é este PC)", "existing-eligible");
                    Example("Ver continuação bloqueada", "existing-blocked"); break;
                case "existing-eligible":
                    Paragraph("Exemplo de distribuição confiável da mesma versão, serviço Manual/parado, arquivos íntegros e ausência de configuração/identidade/fila. Não descreve a instalação LAB deste PC.");
                    Notice("A continuação real depende de rechecagem atual e de todos os gates. Não chama reinstalação nem adota estado existente.", Ui.InfoBarSeverity.Warning);
                    Paragraph(SetupCopy.CloseInstalled); break;
                case "existing-blocked":
                    Notice("Exemplo: versão diferente, identidade já existente ou prova incompleta. Nenhuma continuação disponível.", Ui.InfoBarSeverity.Error);
                    Paragraph(SetupCopy.Preserve); Paragraph(SetupCopy.Recovery); Example("Ver orientação de diagnóstico", "diagnostics"); break;
                case "diagnostics":
                    Paragraph(SetupCopy.Recovery); Card("Informações úteis", "Etapa e mensagem observada", "Versão do pacote e resultado confirmado ou não confirmado", "Nunca enviar senha, código, secrets.bin ou chaves privadas");
                    Notice("Não há coleta ou exportação automática de arquivos nesta prévia. Acesso negado não autoriza alterar ACLs.", Ui.InfoBarSeverity.Informational); break;
                case "exit":
                    Paragraph("Consequências no cenário fictício que você estava avaliando:");
                    Card("Estado que deve ser preservado", ExitExplanation()); Paragraph("Nesta entrega, fechar encerra somente a prévia. Nada foi instalado, salvo no agente ou conectado. Voltar retorna ao mesmo cenário, sem repetir operação."); break;
                case "busy-close":
                    Notice("No instalador real, fechar fica bloqueado enquanto uma solicitação está em andamento. Aguarde; não reinicie nem suponha que o timeout desfez o efeito.", Ui.InfoBarSeverity.Warning);
                    Paragraph("Este cenário é estático. A prévia pode ser fechada, pois não há processo operacional em andamento."); break;
                case "cancel":
                    Paragraph("Somente a navegação foi interrompida.");
                    Card("Nenhuma operação real", "Nenhuma instalação ou conexão de rede", "Nenhuma credencial real solicitada", "Nenhuma alteração nos arquivos ou serviços CRMF"); break;
                default: throw new InvalidOperationException("Missing scene");
            }
            bool critical = id == "files" || id == "pairing" || id == "activation" || id == "uncertain" || id == "config-uncertain" || id.StartsWith("failed") || id == "existing";
            if (!critical && history.Count > 0) Action("Voltar", history.Peek(), false);
            Action("Fechar prévia", null, false);
            if (Current.Next != null)
            {
                string caption = "Avançar (simular)";
                if (id == "bank" || id == "bank-error" || id == "bank-dirty") caption = "Testar (simular)";
                if (id == "bank-ok") caption = "Salvar (simular)";
                if (id == "saving") caption = "Ver confirmação fictícia";
                if (id == "existing-eligible") caption = "Continuar (simular)";
                if (id == "review") caption = "Parear (simular)";
                if (id == "paired") caption = "Ativar (simular)";
                if (id == "requirements" || id == "expired" || id == "invalid" || id == "used") caption = "Ver exemplo válido";
                if (id == "test-fail") caption = "Rever diagnóstico";
                Action(caption, Current.Next, true);
                if (destinationConfirm != null) Primary.IsEnabled = destinationConfirm.IsChecked == true;
            }
            scroll.ScrollToTop();
        }
        internal void ValidateView()
        {
            UpdateLayout();
            if (safety.ActualHeight < 30 || actions.ActualHeight < 30) throw new Exception("Chrome clipped");
            Point actionEdge = actions.TranslatePoint(new Point(actions.ActualWidth, actions.ActualHeight), root);
            if (actionEdge.X > root.ActualWidth + 1 || actionEdge.Y > root.ActualHeight + 1) throw new Exception("Footer outside window");
            if (inputs.Any(f => !f.IsReadOnly || f.ClearButtonEnabled)) throw new Exception("Real input forbidden");
            if (Current.Id.StartsWith("bank") && inputs.Count != 5) throw new Exception("Missing WPF UI inputs");
            if (Current.Id == "code" || Current.Id == "expired" || Current.Id == "invalid" || Current.Id == "used")
            {
                if (inputs.Count != 1 || !Equals(inputs[0].Tag, "pairing-code") || inputs[0].FontSize != 24 || inputs[0].FontWeight != FontWeights.Bold || inputs[0].ActualHeight < 48)
                    throw new Exception("Pairing code typography missing");
            }
            if ((Current.Id == "uncertain" || Current.Id == "config-uncertain") && (Primary != null || actions.Children.Count != 1)) throw new Exception("Unsafe uncertain action");
            if (scroll.ExtentWidth > scroll.ViewportWidth + 1) throw new Exception("Horizontal overflow");
            foreach (Ui.Button button in actions.Children) if (button.Tag != null) Catalog.Index((string)button.Tag);
        }
        internal void ExercisePrimary()
        {
            if (Primary == null) return;
            if (destinationConfirm != null)
            {
                if (Primary.IsEnabled) throw new Exception("Destination confirmation missing");
                string before = Current.Id;
                AccessKeyManager.ProcessKey(PresentationSource.FromVisual(this), "\r", false);
                if (Current.Id != before) throw new Exception("Enter bypassed destination confirmation");
                destinationConfirm.IsChecked = true;
                if (!Primary.IsEnabled) throw new Exception("Explicit confirmation did not enable pairing");
            }
            string next = Current.Next;
            if (!Primary.IsDefault) throw new Exception("Missing default action");
            AccessKeyManager.ProcessKey(PresentationSource.FromVisual(this), "\r", false);
            if (Current.Id != next) throw new Exception("Navigation failed");
        }
        internal void Export(string file)
        {
            UpdateLayout();
            var image = new RenderTargetBitmap((int)ActualWidth, (int)ActualHeight, 96, 96, PixelFormats.Pbgra32);
            image.Render(this); var encoder = new PngBitmapEncoder(); encoder.Frames.Add(BitmapFrame.Create(image));
            using (var stream = new FileStream(file, FileMode.CreateNew, FileAccess.Write)) encoder.Save(stream);
        }
    }
    internal static class Program
    {
        [STAThread]
        static int Main(string[] args)
        {
            try { return Run(args); }
            catch (Exception error)
            {
                if (args.Length == 0) MessageBox.Show("Não foi possível abrir a prévia. Preserve os arquivos; não instale nem altere serviços. " + error.Message, "CRMF · Prévia visual", MessageBoxButton.OK, MessageBoxImage.Warning);
                else Console.Error.WriteLine(error);
                return 1;
            }
        }
        static int Run(string[] args)
        {
            if (!(args.Length == 0 || (args.Length == 1 && args[0] == "--self-test") || (args.Length == 2 && args[0] == "--render"))) return 2;
            var app = new Application { ShutdownMode = ShutdownMode.OnExplicitShutdown };
            app.Resources.MergedDictionaries.Add(new ThemesDictionary { Theme = ApplicationTheme.Light });
            app.Resources.MergedDictionaries.Add(new ControlsDictionary());
            if (args.Length > 0) return Test(app, args.Length == 2 ? args[1] : null);
            app.ShutdownMode = ShutdownMode.OnMainWindowClose; app.Run(new PreviewWindow()); return 0;
        }
        static void Pump() { Dispatcher.CurrentDispatcher.Invoke(DispatcherPriority.ApplicationIdle, new Action(delegate { })); }
        static int Test(Application app, string destination)
        {
            if (destination != null)
            {
                if (Directory.Exists(destination) || File.Exists(destination)) throw new IOException("Preserve prior exports");
                Directory.CreateDirectory(destination);
            }
            var window = new PreviewWindow(true) { ShowInTaskbar = false };
            window.Show(); Pump(); int cases = 0;
            foreach (var size in new[] { new Size(920, 790), new Size(780, 590) })
            {
                window.Width = size.Width; window.Height = size.Height; Pump();
                for (int theme = 0; theme < 2; theme++)
                    for (int i = 0; i < Catalog.Scenes.Length; i++)
                    {
                        window.Select(i, theme); Pump(); window.ValidateView();
                        if (destination != null) window.Export(Path.Combine(destination, Catalog.Scenes[i].Id + "-" + theme + "-" + size.Width + ".png"));
                        window.ExercisePrimary(); cases++;
                    }
            }
            window.Close();
            int closeCases = 0;
            foreach (string id in new[] { "welcome", "bank", "saved", "paired", "uncertain", "success" })
            {
                var closing = new PreviewWindow(); closing.Show(); closing.Select(Catalog.Index(id), 0); Pump();
                closing.Close(); Pump();
                if (!closing.IsVisible || closing.Current.Id != "exit" || closing.Primary != null) throw new Exception("Close must explain preserved state, without retry");
                closing.ValidateView(); closing.Close(); Pump();
                if (closing.IsVisible) throw new Exception("Confirmed preview close failed");
                closeCases++;
            }
            app.Shutdown();
            Console.WriteLine("{\"preview_only\":true,\"ui_library\":\"WPF UI\",\"scenes\":" + Catalog.Scenes.Length + ",\"themes\":2,\"sizes\":2,\"cases\":" + cases + ",\"close_cases\":" + closeCases + ",\"network_or_installation\":false}");
            return 0;
        }
    }
}
