using System;
using System.IO;
using System.Linq;
using System.Text;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Automation;
using System.Windows.Controls;
using System.Windows.Media;
using Wpf.Ui.Appearance;
using Wpf.Ui.Markup;
using Ui = Wpf.Ui.Controls;
using CRMF.SetupUI;

namespace CRMF.WpfSetup
{
    internal sealed class WpfWizard : Ui.FluentWindow
    {
        readonly SetupFlow flow;
        readonly StackPanel body = new StackPanel(), source = new StackPanel(), pairing = new StackPanel(), activation = new StackPanel();
        readonly CheckBox captureOnce = new CheckBox();
        readonly Ui.TextBox cycleDay = new Ui.TextBox(), cycleTrack = new Ui.TextBox();
        readonly TextBlock destination = new TextBlock(), heading = new TextBlock();
        readonly Ui.InfoBar status = new Ui.InfoBar();
        readonly Ui.Button load = new Ui.Button(), next = new Ui.Button(), close = new Ui.Button(), test = new Ui.Button();
        readonly ProgressBar progress = new ProgressBar { IsIndeterminate = true, Height = 4, Margin = new Thickness(0, 0, 0, 12), Visibility = Visibility.Collapsed };
        readonly Ui.TextBox host = new Ui.TextBox(), port = new Ui.TextBox(), user = new Ui.TextBox(), filial = new Ui.TextBox(), code = new Ui.TextBox();
        readonly PasswordBox password = new PasswordBox(), pairingSecret = new PasswordBox();
        readonly CheckBox confirm = new CheckBox();
        readonly ComboBox theme = new ComboBox();
        readonly ScrollViewer scroll = new ScrollViewer();
        readonly StackPanel introduction = new StackPanel();
        readonly TextBlock closeNote = new TextBlock { TextWrapping = TextWrapping.Wrap, FontSize = 12, Margin = new Thickness(0, 16, 0, 12) };
        readonly bool automated;
        bool pending, tested, introduced;
        SetupAction action;
        internal WpfWizard(SetupFlow flow, bool automated = false)
        {
            this.flow = flow; this.automated = automated; introduced = automated;
            Title = "CRMF · Assistente WPF · LABORATÓRIO BLOQUEADO";
            Width = 920; Height = 790; MinWidth = 780; MinHeight = 590;
            WindowStartupLocation = WindowStartupLocation.CenterScreen;
            ExtendsContentIntoTitleBar = true; WindowBackdropType = Ui.WindowBackdropType.None;
            WindowCornerPreference = Ui.WindowCornerPreference.Round;
            FontFamily = new FontFamily("Segoe UI"); FontSize = 14; UseLayoutRounding = true;
            var root = new Grid(); Content = root;
            foreach (var length in new[] { new GridLength(38), new GridLength(46), new GridLength(1, GridUnitType.Star), new GridLength(64) })
                root.RowDefinitions.Add(new RowDefinition { Height = length });
            var title = new Ui.TitleBar { Title = "CRM Farma · Assistente de instalação WPF", ForceShutdown = false, FontSize = 12 };
            theme.ItemsSource = new[] { "Claro", "Escuro" }; theme.Width = 110; theme.SelectedIndex = 0;
            AutomationProperties.SetName(theme, "Tema do assistente");
            theme.SelectionChanged += delegate { ApplyTheme(); };
            title.TrailingContent = theme; root.Children.Add(title);
            var banner = new Border { Padding = new Thickness(18, 10, 18, 8), Background = Brushes.LightGoldenrodYellow,
                Child = new TextBlock { Text = "LABORATÓRIO NÃO ASSINADO · Instalação bloqueada. Não é ferramenta de continuação da instalação deste PC.", Foreground = Brushes.Black, FontSize = 12, TextWrapping = TextWrapping.Wrap } };
            root.Children.Add(banner); Grid.SetRow(banner, 1);
            var middle = new Grid(); middle.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(190) });
            middle.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(1, GridUnitType.Star) });
            var steps = new StackPanel { Margin = new Thickness(20, 24, 14, 16) };
            steps.Children.Add(new TextBlock { Text = "CRM Farma", FontSize = 17, FontWeight = FontWeights.SemiBold, Margin = new Thickness(0, 0, 0, 20) });
            string[] names = { "1  Boas-vindas", "2  Permissões", "3  Arquivos", "4  Configuração", "5  Verificações", "6  Parear e ativar", "7  Conclusão" };
            foreach (var name in names) steps.Children.Add(new TextBlock { Text = name, FontSize = 12, Margin = new Thickness(0, 12, 0, 12) });
            middle.Children.Add(new Border { Background = new SolidColorBrush(Color.FromRgb(85, 85, 85)), Opacity = 0.14, IsHitTestVisible = false });
            middle.Children.Add(steps);
            body.Margin = new Thickness(28, 24, 28, 20);
            heading.FontSize = 22; heading.FontWeight = FontWeights.SemiBold; heading.TextWrapping = TextWrapping.Wrap;
            heading.Margin = new Thickness(0, 0, 0, 16); body.Children.Add(heading); body.Children.Add(progress);
            status.IsOpen = true; status.IsClosable = false; status.Margin = new Thickness(0, 0, 0, 18); body.Children.Add(status);
            body.Children.Add(introduction);
            load.Content = "Carregar perfil JSON do QG"; load.Margin = new Thickness(0, 0, 0, 14);
            load.Click += delegate { Load(); }; body.Children.Add(load);
            destination.TextWrapping = TextWrapping.Wrap; destination.FontSize = 13; destination.LineHeight = 22;
            body.Children.Add(new Ui.Card { Content = destination, Padding = new Thickness(16), Margin = new Thickness(0, 0, 0, 18) });
            host.Text = "127.0.0.1"; port.Text = "3306"; user.Text = "crmf_agent_reader"; filial.Text = "";
            foreach (var field in new[] { host, port, user, filial }) field.TextChanged += delegate { InvalidateTest(); };
            password.PasswordChanged += delegate { InvalidateTest(); };
            source.Children.Add(new TextBlock { Text = "Conexão com o Linx Big", FontSize = 17, FontWeight = FontWeights.SemiBold, Margin = new Thickness(0, 0, 0, 14) });
            Field(source, "Servidor local do ERP", host); Field(source, "Porta", port);
            Field(source, "Usuário dedicado somente leitura", user); Field(source, "Filial informada no ERP · ainda exige vínculo central autorizado", filial);
            password.MaxLength = 1024; password.MinHeight = 38; password.Margin = new Thickness(0, 0, 0, 16);
            AutomationProperties.SetName(password, "Senha do usuário somente leitura do ERP");
            if (flow.GraphicalSecrets) { source.Children.Add(new Label { Content = "Senha do usuário somente leitura", Target = password }); source.Children.Add(password); }
            source.Children.Add(new TextBlock { Text = flow.GraphicalSecrets ? "Banco: gerente. Senha mascarada, enviada uma vez ao processo filho por pipe local; nunca em parâmetros, ambiente ou arquivos." : "Banco: gerente. Senha solicitada pelo agente em terminal sem eco. Não é enviada em parâmetros, ambiente ou logs.", FontSize = 12, TextWrapping = TextWrapping.Wrap, Margin = new Thickness(0, 0, 0, 18) });
            test.Content = "Testar conexão sem salvar identidade"; test.Margin = new Thickness(0, 0, 0, 16);
            test.Click += async delegate { await Work(SetupAction.TestConnection); }; source.Children.Add(test);
            body.Children.Add(source);
            code.IsReadOnly = true; code.ClearButtonEnabled = false; code.FontSize = 24; code.FontWeight = FontWeights.Bold;
            code.MinHeight = 48; code.PlaceholderText = "Entrada no agente";
            pairingSecret.MaxLength = 8; pairingSecret.FontSize = 24; pairingSecret.FontWeight = FontWeights.Bold; pairingSecret.MinHeight = 48; pairingSecret.Margin = new Thickness(0, 0, 0, 16);
            AutomationProperties.SetName(pairingSecret, "Código de pareamento protegido");
            if (flow.GraphicalSecrets) { pairing.Children.Add(new Label { Content = "Código de pareamento", Target = pairingSecret }); pairing.Children.Add(pairingSecret); }
            else Field(pairing, "Código de pareamento · digitado no terminal protegido", code);
            pairing.Children.Add(new TextBlock { Text = flow.GraphicalSecrets ? "O código só será enviado ao agente após confirmar o destino. Diagnóstico não consome o convite. Resultado incerto bloqueia repetição; preserve a identidade original." : "A interface gráfica ainda não recebe senha ou código. O agente os solicita sem eco, somente após confirmação explícita do destino. Diagnóstico não consome o convite.", FontSize = 12, TextWrapping = TextWrapping.Wrap, Margin = new Thickness(0, 0, 0, 16) });
            confirm.Content = new TextBlock { Text = "Conferi a rede, loja e UUID do dispositivo exibidos acima.", TextWrapping = TextWrapping.Wrap };
            confirm.Checked += delegate { RefreshButtons(); }; confirm.Unchecked += delegate { RefreshButtons(); };
            pairing.Children.Add(confirm); body.Children.Add(pairing);
            captureOnce.Content = new TextBlock { Text = "Autorizo um primeiro ciclo: coletar, enviar e processar somente o dia informado abaixo.", TextWrapping = TextWrapping.Wrap };
            captureOnce.IsChecked = false; activation.Children.Add(captureOnce);
            Field(activation, "Dia civil expressamente autorizado na fonte · AAAA-MM-DD", cycleDay);
            cycleTrack.Text = "cold"; Field(activation, "Trilha autorizada na central · cold ou hot", cycleTrack);
            activation.Children.Add(new TextBlock { Text = "Exige a mesma janela, dispositivo e filial autorizados na central. Limite atual: um dia, 1000 linhas e 4 MiB. Não é coleta contínua. Resultado incerto interrompe o ciclo sem repetição. Serviço iniciado não confirma processamento.", TextWrapping = TextWrapping.Wrap, Margin = new Thickness(0,0,0,16) });
            body.Children.Add(activation);
            body.Children.Add(new Expander { Header = "Diagnóstico e preservação", Content = new TextBlock { Text = SetupCopy.Recovery + "\n\n" + SetupCopy.Preserve, TextWrapping = TextWrapping.Wrap, Margin = new Thickness(0, 12, 0, 12) } });
            body.Children.Add(closeNote);
            scroll.Content = body; scroll.VerticalScrollBarVisibility = ScrollBarVisibility.Auto; scroll.HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled;
            middle.Children.Add(scroll); Grid.SetColumn(scroll, 1);
            root.Children.Add(middle); Grid.SetRow(middle, 2);
            var actions = new StackPanel { Orientation = Orientation.Horizontal, HorizontalAlignment = HorizontalAlignment.Right, Margin = new Thickness(18, 12, 18, 12) };
            close.Content = "Fechar"; close.MinHeight = 36; close.Margin = new Thickness(8, 0, 0, 0); close.Click += delegate { Close(); };
            next.MinHeight = 36; next.Margin = new Thickness(8, 0, 0, 0); next.Appearance = Ui.ControlAppearance.Primary;
            next.Background = new SolidColorBrush(Color.FromRgb(8, 103, 187)); next.Foreground = Brushes.White; next.PressedForeground = Brushes.White;
            next.IsDefault = true; next.Click += async delegate { await Work(); };
            actions.Children.Add(close); actions.Children.Add(next); root.Children.Add(actions); Grid.SetRow(actions, 3);
            Closing += delegate(object sender, System.ComponentModel.CancelEventArgs e)
            {
                if (pending || flow.Busy) { e.Cancel = true; MessageBox.Show(this, "Aguarde a operação. Não interrompa nem repita uma escrita incerta.", "CRMF"); }
                else if (!this.automated && MessageBox.Show(this, CloseMessage() + "\n\nFechar o assistente agora?", "CRMF · Fechamento", MessageBoxButton.YesNo, MessageBoxImage.Question, MessageBoxResult.No) != MessageBoxResult.Yes) e.Cancel = true;
                else ClearSecrets();
            };
            ApplyTheme(); Refresh();
        }
        static void Field(Panel parent, string name, Ui.TextBox input)
        {
            var label = new Label { Content = name, Target = input, FontSize = 13, Padding = new Thickness(0, 0, 0, 6) };
            AutomationProperties.SetName(input, name); input.MinHeight = Math.Max(input.MinHeight, 38);
            input.Margin = new Thickness(0, 0, 0, 16); input.VerticalContentAlignment = VerticalAlignment.Center;
            parent.Children.Add(label); parent.Children.Add(input);
        }
        void ApplyTheme()
        {
            ApplicationThemeManager.Apply(SystemParameters.HighContrast ? ApplicationTheme.HighContrast : theme.SelectedIndex == 1 ? ApplicationTheme.Dark : ApplicationTheme.Light, Ui.WindowBackdropType.None, false);
        }
        void Load()
        {
            var dialog = new Microsoft.Win32.OpenFileDialog { Filter = "Perfil CRMF (*.json)|*.json", CheckFileExists = true, Multiselect = false };
            if (dialog.ShowDialog(this) != true) return;
            try
            {
                ClearSecrets(); flow.ClearProfile();
                using (var stream = new FileStream(dialog.FileName, FileMode.Open, FileAccess.Read, FileShare.Read))
                {
                    byte[] data = new byte[8193]; int count = 0, read;
                    while (count < data.Length && (read = stream.Read(data, count, data.Length - count)) > 0) count += read;
                    if (count > 8192) throw new InvalidDataException();
                    flow.LoadProfile(new UTF8Encoding(false, true).GetString(data, 0, count).TrimStart('\uFEFF'));
                }
                confirm.IsChecked = false; Refresh();
            }
            catch { Refresh(); status.Severity = Ui.InfoBarSeverity.Error; status.Message = "Perfil inválido ou leitura não confirmada. Obtenha o arquivo original do QG; não informe senha ou código nesse arquivo."; }
        }
        void InvalidateTest()
        {
            if (!tested) return; tested = false;
            status.Severity = Ui.InfoBarSeverity.Informational;
            status.Message = "Dados alterados. O teste anterior não confirma esta conexão. Nenhuma identidade foi salva pelo teste.";
        }
        void ClearSecrets() { password.Clear(); pairingSecret.Clear(); }
        string CloseMessage()
        {
            switch (flow.Stage)
            {
                case SetupStage.Installed: return SetupCopy.CloseInstalled;
                case SetupStage.Configured: return SetupCopy.CloseConfigured;
                case SetupStage.Paired: return SetupCopy.ClosePaired;
                case SetupStage.Complete: return SetupCopy.CloseComplete;
                case SetupStage.Unconfirmed: return SetupCopy.Preserve + "\n" + SetupCopy.Uncertain;
                default: return SetupCopy.CloseBefore;
            }
        }
        void ShowIntroduction(bool requirements)
        {
            introduction.Children.Clear();
            heading.Text = requirements ? "Pré-requisitos e limites" : "Bem-vindo ao agente CRM Farma";
            introduction.Children.Add(new TextBlock { Text = requirements ? SetupCopy.Prerequisites : SetupCopy.Welcome + "\n\n" + SetupCopy.Stages, TextWrapping = TextWrapping.Wrap, Margin = new Thickness(0, 0, 0, 18) });
            if (requirements) introduction.Children.Add(new Ui.Card { Content = new TextBlock { Text =
                "Windows: versão " + Environment.OSVersion.Version + " informada pelo sistema.\n\n" +
                (NativeSetupEffects.Approved ? "Pendente: confiança da distribuição e dos arquivos será verificada antes dos efeitos." : "Incompatível para operação: pacote LAB sem aprovação de produção.") + "\n\n" +
                "Pendente: permissões administrativas efetivas, integridade do destino e estado de instalação.\n\nPendente: ERP somente leitura, filial autorizada e conexão com a central.\n\nNão há prova de espaço/capacidade, custódia da conta virtual ou ciclo automático nesta tela.", TextWrapping = TextWrapping.Wrap }, Padding = new Thickness(16), Margin = new Thickness(0, 0, 0, 18) });
            var navigate = new Ui.Button { Content = requirements ? "Ir ao perfil e estado do pacote" : "Conferir pré-requisitos", MinHeight = 38 };
            navigate.Click += delegate { if (!requirements) ShowIntroduction(true); else { introduced = true; introduction.Children.Clear(); Refresh(); } };
            introduction.Children.Add(navigate);
        }
        internal void Refresh()
        {
            if (flow.Stage == SetupStage.Unconfirmed || flow.Stage == SetupStage.Complete) ClearSecrets();
            var profile = flow.Profile;
            destination.Text = profile == null ? "Perfil do dispositivo não carregado. Rede, loja e dispositivo devem vir do QG." :
                Setup.Value(profile, "network_name") + " / " + Setup.Value(profile, "store_name") + " / " + Setup.Value(profile, "device_name") +
                "\nTenant esperado (UUID): " + Setup.Value(profile, "expected_tenant_id") + "\nLoja (UUID): " + Setup.Value(profile, "expected_store_id") +
                "\nDispositivo (UUID): " + Setup.Value(profile, "expected_device_id") + "\nCentral: " + Setup.Value(profile, "origin");
            filial.IsReadOnly = profile != null && profile.ContainsKey("source_store");
            if (filial.IsReadOnly) filial.Text = Convert.ToString(profile["source_store"], System.Globalization.CultureInfo.InvariantCulture);
            source.Visibility = flow.Stage == SetupStage.Installed ? Visibility.Visible : Visibility.Collapsed;
            pairing.Visibility = flow.Stage == SetupStage.Configured ? Visibility.Visible : Visibility.Collapsed;
            activation.Visibility = flow.Stage == SetupStage.Paired ? Visibility.Visible : Visibility.Collapsed;
            status.Severity = Ui.InfoBarSeverity.Informational; status.Title = "Estado";
            switch (flow.Stage)
            {
                case SetupStage.Unsigned: heading.Text = "Pacote de laboratório"; status.Severity = Ui.InfoBarSeverity.Warning; status.Message = "Sem assinatura de produção. Nenhuma operação de instalação, configuração, pareamento ou ativação está habilitada."; break;
                case SetupStage.Existing: heading.Text = "Continuar instalação existente"; status.Severity = Ui.InfoBarSeverity.Warning; status.Message = "Nada foi alterado. Carregue o perfil do QG. Continuar exige a mesma versão, arquivos íntegros, MSI confirmado, serviço Manual/parado e ausência de estado do agente. Identidade, configuração ou fila já existentes bloqueiam esta continuação; não serão adotadas ou apagadas."; break;
                case SetupStage.Ready: heading.Text = "Preparar instalação"; status.Message = "Carregue o perfil não secreto do QG. Instalar registra somente CRMFAgent Manual/parado, sem coleta."; break;
                case SetupStage.Installed: heading.Text = "Configurar conexão com o ERP"; status.Message = "Arquivos instalados. O diagnóstico somente leitura precisa ser confirmado antes de salvar a configuração e a identidade protegidas."; break;
                case SetupStage.Configured: heading.Text = "Confira o destino do pareamento"; status.Message = "Diagnóstico confirmado e identidade protegida persistida. O convite ainda não foi consumido por esta etapa. Confirme o destino antes de parear."; break;
                case SetupStage.Paired: heading.Text = "Pareamento confirmado"; status.Message = "Vínculo com a identidade esperada confirmado. Serviço ainda não ativado por esta etapa. Ativar altera o início para Automático e inicia somente CRMFAgent."; break;
                case SetupStage.Complete: heading.Text = "Ativação confirmada"; status.Severity = Ui.InfoBarSeverity.Success; status.Message = "Arquivos, configuração, pareamento e serviço confirmados. Contato central, coleta, recepção e processamento precisam de evidências próprias; não são comprovados por esta tela."; break;
                default: heading.Text = "Resultado não confirmado"; status.Severity = Ui.InfoBarSeverity.Warning; status.Message = "Preserve instalação, identidade e fila. Não repita a operação, não reinstale nem gere outra chave. Consulte o estado original por diagnóstico assistido."; break;
            }
            closeNote.Text = "Ao fechar: " + CloseMessage();
            load.Visibility = destination.Visibility = introduced ? Visibility.Visible : Visibility.Collapsed;
            if (!introduced) { source.Visibility = pairing.Visibility = activation.Visibility = Visibility.Collapsed; ShowIntroduction(false); }
            RefreshButtons();
        }
        void RefreshButtons()
        {
            bool busy = pending || flow.Busy;
            progress.Visibility = busy ? Visibility.Visible : Visibility.Collapsed;
            test.IsEnabled = introduced && !busy && flow.Can(SetupAction.TestConnection);
            load.IsEnabled = introduced && !busy && flow.CanLoad; close.IsEnabled = !busy;
            action = flow.Stage == SetupStage.Existing ? SetupAction.ContinueExisting : flow.Stage == SetupStage.Installed ? SetupAction.Configure : flow.Stage == SetupStage.Configured ? SetupAction.Pair : flow.Stage == SetupStage.Paired ? SetupAction.Activate : SetupAction.Install;
            next.Content = action == SetupAction.ContinueExisting ? "Verificar e continuar sem reinstalar" : action == SetupAction.Configure ? "Testar e salvar" : action == SetupAction.Pair ? "Confirmar pareamento" : action == SetupAction.Activate ? "Ativar serviço" : "Instalar";
            next.IsEnabled = introduced && !busy && flow.Can(action) && (action != SetupAction.Pair || confirm.IsChecked == true);
            next.Visibility = !introduced || flow.Stage == SetupStage.Unconfirmed || flow.Stage == SetupStage.Complete || flow.Stage == SetupStage.Unsigned ? Visibility.Collapsed : Visibility.Visible;
            foreach (var field in new[] { host, port, user, filial }) field.IsEnabled = !busy && flow.Stage == SetupStage.Installed;
            confirm.IsEnabled = !busy && flow.Stage == SetupStage.Configured;
            captureOnce.IsEnabled = cycleDay.IsEnabled = cycleTrack.IsEnabled = !busy && flow.Stage == SetupStage.Paired;
            password.IsEnabled = !busy && flow.Can(SetupAction.Configure);
            pairingSecret.IsEnabled = !busy && flow.Can(SetupAction.Pair);
        }
        async Task Work(SetupAction? selected = null)
        {
            if (pending || (selected == null ? !next.IsEnabled : !test.IsEnabled)) return;
            SetupAction requested = selected ?? action;
            SourceInput input = null;
            if (requested == SetupAction.Configure || requested == SetupAction.TestConnection)
            {
                int parsedPort, parsedFilial;
                if (!Int32.TryParse(port.Text, out parsedPort) || !Int32.TryParse(filial.Text, out parsedFilial))
                { status.Severity = Ui.InfoBarSeverity.Error; status.Message = "Informe porta e filial válidas. Nenhuma operação foi solicitada."; return; }
                input = new SourceInput(host.Text.Trim(), parsedPort, user.Text.Trim(), parsedFilial);
            }
            bool confirmed = confirm.IsChecked == true;
            string authorizedDay = requested == SetupAction.Activate && captureOnce.IsChecked == true ? cycleDay.Text.Trim() : null;
            string authorizedTrack = cycleTrack.Text.Trim();
            SetupSecret secret = null;
            try
            {
                if (flow.GraphicalSecrets && (requested == SetupAction.Configure || requested == SetupAction.TestConnection || requested == SetupAction.Pair))
                {
                    SetupAction purpose = requested == SetupAction.Pair ? SetupAction.Pair : SetupAction.Configure;
                    using (var secure = (purpose == SetupAction.Configure ? password : pairingSecret).SecurePassword) secret = SetupSecret.FromSecure(purpose, secure);
                }
            }
            catch { status.Severity = Ui.InfoBarSeverity.Error; status.Message = "Informe senha válida ou código de oito bytes. Nenhuma operação foi iniciada."; return; }
            finally { ClearSecrets(); }
            pending = true; RefreshButtons(); status.Message = flow.GraphicalSecrets ? "Operação em andamento. Aguarde; não repita em caso de resultado incerto." : "Operação em andamento. Aguarde e responda ao terminal protegido do agente quando solicitado.";
            try
            {
                await Task.Run(delegate { flow.Execute(requested, input, confirmed, secret, authorizedDay, authorizedTrack); }); Refresh(); scroll.ScrollToTop();
                if (requested == SetupAction.TestConnection) { tested = true; status.Message = "Conexão somente leitura confirmada para os dados testados. Nenhuma identidade foi salva e nenhum convite foi consumido. Salvar repetirá o diagnóstico; alterações exigem novo teste."; }
            }
            catch
            {
                Refresh();
                if (flow.Stage != SetupStage.Unconfirmed) { status.Severity = Ui.InfoBarSeverity.Error; status.Message = "Dados inválidos ou ação indisponível. Nenhuma escrita dessa solicitação foi iniciada."; }
            }
            finally { if (secret != null) secret.Dispose(); pending = false; RefreshButtons(); }
        }
        internal void ValidateIntroduction()
        {
            var originalStage = flow.Stage;
            introduced = false; Refresh();
            if (next.IsEnabled || test.IsEnabled || load.IsEnabled || next.Visibility != Visibility.Collapsed) throw new Exception("Introduction cannot invoke effects");
            ShowIntroduction(true); UpdateLayout();
            if (introduction.Children.Count != 3 || flow.Stage != originalStage) throw new Exception("Prerequisites must remain presentation only");
            introduced = true; introduction.Children.Clear(); Refresh();
        }
        internal void TestTheme(int selected) { theme.SelectedIndex = selected; }
        internal void Validate()
        {
            UpdateLayout();
            if (code.FontSize != 24 || code.FontWeight != FontWeights.Bold || !code.IsReadOnly) throw new Exception("Pairing code style/secret custody invalid");
            if (pairingSecret.FontSize != 24 || pairingSecret.FontWeight != FontWeights.Bold || pairingSecret.MinHeight != 48) throw new Exception("Protected code style invalid");
            if ((flow.Stage == SetupStage.Unsigned || flow.Stage == SetupStage.Unconfirmed) && (next.IsEnabled || next.Visibility != Visibility.Collapsed)) throw new Exception("Unsafe UI action");
            if (flow.Stage == SetupStage.Existing && (action != SetupAction.ContinueExisting || next.IsEnabled != flow.Can(SetupAction.ContinueExisting))) throw new Exception("Unsafe existing-installation action");
            if (scroll.ExtentWidth > scroll.ViewportWidth + 1) throw new Exception("Horizontal overflow");
        }
    }
    internal static class Program
    {
        internal static Application Application()
        {
            var app = new Application { ShutdownMode = ShutdownMode.OnExplicitShutdown };
            app.Resources.MergedDictionaries.Add(new ThemesDictionary { Theme = ApplicationTheme.Light });
            app.Resources.MergedDictionaries.Add(new ControlsDictionary()); return app;
        }
        [STAThread] static int Main(string[] args)
        {
            try
            {
                Setup.Initialize();
                if (args.Length == 1 && args[0] == "--self-test")
                {
                    if (Setup.SelfTest() != 0) return 1;
                    int count = SetupFlowTests.Run();
                    Console.WriteLine("{\"workflow_checks\":" + count + ",\"native_effects_called\":false}"); return 0;
                }
#if CRMF_SETUP_TEST
                if (args.Length == 2 && (args[0] == "--handle-probe" || args[0] == "--ambient-probe")) return SetupHandleTests.Probe(args[1], args[0] == "--handle-probe");
                if (args.Length == 2 && args[0] == "--transport-probe" && (args[1] == "success" || args[1] == "nonzero")) return SetupSecretTests.Probe(args[1]);
                if (args.Length == 3 && args[0] == "--secret-input-self-test") { Console.WriteLine(SetupSecretTests.Run(args[1], args[2])); return 0; }
#endif
                if (args.Length != 0) return 2;
                if (Environment.OSVersion.Version.Major < 10) throw new InvalidOperationException("Windows 10/Server 2016 ou posterior necessário.");
                var app = Application();
                bool approved = NativeSetupEffects.Approved;
                var flow = new SetupFlow(approved, approved && NativeSetupEffects.HasExisting(), new NativeSetupEffects(), Setup.Value(Setup.Metadata, "setup_secret_input") == "pipe-v1", Setup.Metadata.ContainsKey("connection_test_supported") && Setup.Metadata["connection_test_supported"] is bool && (bool)Setup.Metadata["connection_test_supported"]);
                app.ShutdownMode = ShutdownMode.OnMainWindowClose; app.Run(new WpfWizard(flow)); return 0;
            }
            catch (Exception error)
            {
                if (args.Length == 0) MessageBox.Show("Pacote não confirmado. Preserve qualquer instalação existente. Não reinstale nem repita operações incertas.", "CRMF");
                else Console.Error.WriteLine(error);
                return 1;
            }
        }
    }
}
