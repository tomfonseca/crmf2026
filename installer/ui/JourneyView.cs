// Shared WPF presentation. Actions are notifications only; no native effects.
using System;
using System.Collections.Generic;
using System.Security;
using System.Windows;
using System.Windows.Automation;
using System.Windows.Controls;
using System.Windows.Markup;
using System.Windows.Media;
using System.Windows.Shapes;
using Ui = Wpf.Ui.Controls;

namespace CRMF.SetupUI.Journey
{
    public sealed class JourneyView : UserControl
    {
        public static readonly string[] Steps = { "Requisitos", "Código", "Destino", "Identidades", "Updater", "Acompanhamento", "Banco de dados", "Agente", "Conclusão" };
        public event EventHandler<JourneyActionEventArgs> ActionRequested;
        public JourneyScreen Screen { get; private set; }
        public ScrollViewer BodyScroll { get; private set; }
        readonly Brush foreground = Brush("#444444"), muted = Brush("#777777"), line = Brush("#E3E3E3");
        readonly bool editableInputs, operationalInputs;
        readonly Dictionary<string,string> draft = new Dictionary<string,string>();
        Ui.PasswordBox passwordInput;
        System.Windows.Controls.PasswordBox protectedPasswordInput;
        Ui.TextBox operationalCodeInput;
        // Live input is separate from the approved isolated preview. It grants
        // no native authority; only the trusted controller may request copies.
        public JourneyView(bool editableInputs = false) : this(editableInputs,false) { }
        public JourneyView(bool editableInputs,bool operationalInputs) { if(operationalInputs&&!editableInputs) throw new ArgumentException("Live input requires editing"); this.editableInputs=editableInputs; this.operationalInputs=operationalInputs; FontFamily = new FontFamily("Segoe UI"); FontSize = 14; UseLayoutRounding = true; SnapsToDevicePixels = true; TextOptions.SetTextFormattingMode(this, TextFormattingMode.Display); }
        public void ClearDraft() { Dispatcher.VerifyAccess(); draft.Clear(); ClearPairCode(); ClearDatabasePassword(); if(passwordInput!=null) { passwordInput.Password=""; passwordInput.Clear(); } }
        public void ClearPairCode() { Dispatcher.VerifyAccess(); if(operationalCodeInput!=null) operationalCodeInput.Clear(); }
        public void ClearDatabasePassword() { Dispatcher.VerifyAccess(); if(protectedPasswordInput!=null) protectedPasswordInput.Clear(); }
        public SecureString CopyPairCode() {
            Dispatcher.VerifyAccess(); if(!operationalInputs||operationalCodeInput==null||operationalCodeInput.Text.Length!=8) throw new InvalidOperationException("Pairing input unavailable");
            var value=new SecureString(); foreach(char c in operationalCodeInput.Text) value.AppendChar(c); value.MakeReadOnly(); return value;
        }
        public SecureString CopyDatabasePassword() {
            Dispatcher.VerifyAccess(); if(!operationalInputs||protectedPasswordInput==null) throw new InvalidOperationException("Database input unavailable");
            var value=protectedPasswordInput.SecurePassword; if(value.Length==0) { value.Dispose(); throw new InvalidOperationException("Database input required"); } value.MakeReadOnly(); return value;
        }
        // Public fields only; pairing code/password are deliberately not exposed
        // through the draft, snapshots, progress records, logs or serialization.
        public string PublicField(string name) { Dispatcher.VerifyAccess(); if(name!="Servidor"&&name!="Porta"&&name!="Banco"&&name!="Usuário") throw new ArgumentException("Unknown public field"); string value; return draft.TryGetValue(name,out value)?value:""; }
        static Brush Brush(string color) { return (Brush)new BrushConverter().ConvertFromString(color); }
        void Emit(string id) { var handler = ActionRequested; if (handler != null) handler(this, new JourneyActionEventArgs(id)); }
        TextBlock Text(string text, double size = 14, bool subdued = false, bool bold = false)
        { return new TextBlock { Text = text, FontSize = size, Foreground = SystemParameters.HighContrast ? SystemColors.WindowTextBrush : subdued ? muted : foreground, FontWeight = bold ? FontWeights.SemiBold : FontWeights.Normal, TextWrapping = TextWrapping.Wrap, LineHeight = size <= 12 ? 18 : 20 }; }
        public void Bind(JourneyScreen screen, bool preview)
        {
            if (screen == null || screen.Step < 0 || screen.Step >= Steps.Length) throw new ArgumentException("Invalid presentation snapshot");
            // Retain the live password control, not a password string in a model,
            // between simulated screens. Nothing is serialized or sent anywhere.
            if(operationalCodeInput!=null && operationalCodeInput.Parent is Panel) ((Panel)operationalCodeInput.Parent).Children.Remove(operationalCodeInput);
            if(protectedPasswordInput!=null && protectedPasswordInput.Parent is Panel) ((Panel)protectedPasswordInput.Parent).Children.Remove(protectedPasswordInput);
            if(passwordInput!=null) {
                passwordInput.SetCurrentValue(Ui.PasswordBox.IsPasswordRevealedProperty,false);
                if(passwordInput.Parent is Panel) ((Panel)passwordInput.Parent).Children.Remove(passwordInput);
            }
            Screen = screen; Width = screen.Dialog ? 520 : 760; Height = screen.PreferredHeight;
            var outer = new Border { Background = SystemParameters.HighContrast ? SystemColors.WindowBrush : Brushes.White, BorderBrush = line, BorderThickness = new Thickness(1), CornerRadius = new CornerRadius(8) };
            var root = new Grid(); outer.Child = root; Content = outer;
            root.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto });
            root.RowDefinitions.Add(new RowDefinition { Height = new GridLength(1, GridUnitType.Star) });
            // 36 DIP buttons + 24 DIP padding + 1 DIP divider require at
            // least 61 DIP. A fixed 60 DIP row clipped their bottom border.
            root.RowDefinitions.Add(new RowDefinition { Height = GridLength.Auto, MinHeight = 64 });
            outer.SizeChanged += delegate { outer.Clip = new RectangleGeometry(new Rect(0, 0, outer.ActualWidth, outer.ActualHeight), 8, 8); };
            if (screen.Dialog)
            {
                var heading = new StackPanel { Orientation = Orientation.Horizontal, Margin = new Thickness(20, 16, 20, 16) };
                heading.Children.Add(Icon(RowState.Warning)); var title = Text(screen.Title, 18, false, true); title.Margin = new Thickness(10,0,0,0); heading.Children.Add(title); root.Children.Add(heading);
            }
            else root.Children.Add(Chrome());
            var middle = new Grid();
            if (!screen.Dialog)
            {
                middle.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(199) }); middle.ColumnDefinitions.Add(new ColumnDefinition());
                var side = Sidebar(screen.Step); middle.Children.Add(side);
            }
            var body = new StackPanel { Margin = screen.Dialog ? new Thickness(20, 16, 20, 12) : new Thickness(28, 24, 28, 24) };
            if (!screen.Dialog)
            {
                var heading = Text(screen.Title,18,false,true); heading.Margin = new Thickness(0,0,0,6); body.Children.Add(heading);
                if (!String.IsNullOrEmpty(screen.Subtitle)) { var sub = Text(screen.Subtitle,14,true); sub.Margin = new Thickness(0,0,0,16); body.Children.Add(sub); }
            }
            foreach (var block in screen.Blocks) { var element = Block(block); element.Margin = new Thickness(0,0,0,16); body.Children.Add(element); }
            if (body.Children.Count > 0) ((FrameworkElement)body.Children[body.Children.Count-1]).Margin = new Thickness(0);
            BodyScroll = new ScrollViewer { Content = body, VerticalScrollBarVisibility = ScrollBarVisibility.Auto, HorizontalScrollBarVisibility = ScrollBarVisibility.Disabled, Focusable = false };
            middle.Children.Add(BodyScroll); if (!screen.Dialog) Grid.SetColumn(BodyScroll,1);
            root.Children.Add(middle); Grid.SetRow(middle,1);
            var footer = new Border { Background = Brush("#FAFAFA"), BorderBrush = line, BorderThickness = new Thickness(0,1,0,0), Padding = new Thickness(16,12,16,12) };
            var foot = new Grid(); foot.ColumnDefinitions.Add(new ColumnDefinition()); foot.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            if (!screen.Dialog) foot.Children.Add(new TextBlock { Text = preview ? "Versão 1.4.3 · x64 · PRÉVIA" : "", FontSize = 12, Foreground = muted, VerticalAlignment = VerticalAlignment.Center, ToolTip = "Prévia visual com dados fictícios; nenhuma operação é executada." });
            var buttons = new StackPanel { Orientation = Orientation.Horizontal, HorizontalAlignment = HorizontalAlignment.Right, VerticalAlignment = VerticalAlignment.Center };
            foreach (var action in screen.Actions) { var button = Button(action.Label,action.Primary,action.Enabled); string id = action.Id; button.Click += delegate { Emit(id); }; buttons.Children.Add(button); }
            foot.Children.Add(buttons); Grid.SetColumn(buttons,1); footer.Child = foot; root.Children.Add(footer); Grid.SetRow(footer,2);
        }
        FrameworkElement Chrome()
        {
            var chrome = new Border { Height = 36, BorderBrush = line, BorderThickness = new Thickness(0,0,0,1) };
            var grid = new Grid(); grid.ColumnDefinitions.Add(new ColumnDefinition()); grid.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto });
            var title = new StackPanel { Orientation = Orientation.Horizontal, Margin = new Thickness(12,0,0,0), VerticalAlignment = VerticalAlignment.Center };
            title.Children.Add(Logo(16)); var caption = Text("Instalação do agente CRM Farma",12,true); caption.Margin = new Thickness(8,0,0,0); title.Children.Add(caption); grid.Children.Add(title);
            var controls = new StackPanel { Orientation = Orientation.Horizontal };
            var close = new System.Windows.Controls.Button { Content = "×", Width = 44, Background = Brushes.Transparent, BorderThickness = new Thickness(0), Foreground = muted, Focusable = false, ToolTip = "Fechar" };
            AutomationProperties.SetName(close,"Fechar"); close.Click += delegate { Emit("interrupt"); }; controls.Children.Add(close);
            System.Windows.Shell.WindowChrome.SetIsHitTestVisibleInChrome(controls,true);
            grid.Children.Add(controls); Grid.SetColumn(controls,1); chrome.Child = grid; return chrome;
        }
        FrameworkElement Logo(double size)
        { return new Border { Width = size, Height = size, Background = Brush("#191919"), CornerRadius = new CornerRadius(size == 16 ? 4 : 6), Child = new TextBlock { Text = "C", Foreground = Brushes.White, FontWeight = FontWeights.Bold, FontSize = size == 16 ? 10 : 14, HorizontalAlignment = HorizontalAlignment.Center, VerticalAlignment = VerticalAlignment.Center } }; }
        FrameworkElement Sidebar(int active)
        {
            var border = new Border { Background = Brush("#FAFAFA"), BorderBrush = line, BorderThickness = new Thickness(0,0,1,0), Padding = new Thickness(20) };
            var stack = new StackPanel(); var brand = new StackPanel { Orientation = Orientation.Horizontal, Margin = new Thickness(0,0,0,18) };
            brand.Children.Add(Logo(24)); var name = Text("CRM Farma",15,false,true); name.Margin = new Thickness(8,0,0,0); name.VerticalAlignment = VerticalAlignment.Center; brand.Children.Add(name); stack.Children.Add(brand);
            for (int i=0;i<Steps.Length;i++)
            {
                var row = new Grid { Height = 36 }; row.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(30) }); row.ColumnDefinitions.Add(new ColumnDefinition());
                var circle = new Border { Width = 20, Height = 20, CornerRadius = new CornerRadius(10), HorizontalAlignment = HorizontalAlignment.Left, VerticalAlignment = VerticalAlignment.Center, Background = i < active ? Brush("#E3F3E6") : i == active ? Brush("#0078D4") : Brushes.Transparent, BorderBrush = i > active ? Brush("#D2D2D2") : Brushes.Transparent, BorderThickness = new Thickness(1) };
                circle.Child = i < active ? Icon(RowState.Success,12) : new TextBlock { Text = (i+1).ToString(), FontSize = 11, Foreground = i == active ? Brushes.White : muted, HorizontalAlignment = HorizontalAlignment.Center, VerticalAlignment = VerticalAlignment.Center };
                row.Children.Add(circle); var label = Text(Steps[i],13,i!=active,i==active); label.VerticalAlignment = VerticalAlignment.Center; row.Children.Add(label); Grid.SetColumn(label,1); stack.Children.Add(row);
            }
            border.Child = stack; return border;
        }
        FrameworkElement Icon(RowState state, double size = 16)
        {
            string color = state == RowState.Success ? "#16832C" : state == RowState.Error ? "#D92D31" : state == RowState.Warning ? "#A66B00" : state == RowState.Pending ? "#929292" : "#006FD6";
            var icon = new Viewbox { Width = size, Height = size, VerticalAlignment = VerticalAlignment.Center, HorizontalAlignment = HorizontalAlignment.Center };
            if (state == RowState.Pending) { icon.Child = new TextBlock { Text = "···", FontSize = 16, FontWeight = FontWeights.Bold, Foreground = Brush(color) }; return icon; }
            string path = state == RowState.Success ? "M2,8 L6,12 L14,3" : state == RowState.Error ? "M3,3 L13,13 M13,3 L3,13" : state == RowState.Warning ? "M8,1 L15,14 L1,14 Z M8,5 L8,9 M8,11 L8,12" : state == RowState.Working ? "M13,6 A5,5 0 1 0 12,12 M13,2 L13,6 L9,6" : "M8,1 A7,7 0 1 1 7.99,1 M8,7 L8,12 M8,4 L8,5";
            icon.Child = new Path { Data = Geometry.Parse(path), Stroke = Brush(color), StrokeThickness = 1.5, StrokeStartLineCap = PenLineCap.Round, StrokeEndLineCap = PenLineCap.Round, Width = 16, Height = 16 }; return icon;
        }
        Ui.Button Button(string label,bool primary,bool enabled)
        {
            var b = new Ui.Button { Content = label, IsEnabled = enabled, MinHeight = 36, Padding = new Thickness(14,6,14,6), Margin = new Thickness(8,0,0,0), FontSize = 14, FontWeight = primary ? FontWeights.SemiBold : FontWeights.Normal, Background = primary ? Brush(enabled ? "#0070D4" : "#80B5E6") : Brushes.White, Foreground = primary ? Brushes.White : foreground, BorderBrush = primary ? Brushes.Transparent : Brush("#D2D2D2"), BorderThickness = new Thickness(1) };
            b.IsDefault = primary && enabled;
            b.Template = (ControlTemplate)XamlReader.Parse("<ControlTemplate xmlns='http://schemas.microsoft.com/winfx/2006/xaml/presentation' TargetType='{x:Type Button}' xmlns:x='http://schemas.microsoft.com/winfx/2006/xaml'><Border Background='{TemplateBinding Background}' BorderBrush='{TemplateBinding BorderBrush}' BorderThickness='{TemplateBinding BorderThickness}' CornerRadius='6' Padding='{TemplateBinding Padding}'><ContentPresenter HorizontalAlignment='Center' VerticalAlignment='Center' RecognizesAccessKey='True'/></Border></ControlTemplate>");
            AutomationProperties.SetName(b,label); return b;
        }
        FrameworkElement Card(string title,FrameworkElement content)
        {
            var stack = new StackPanel(); var h = new Border { Padding = new Thickness(16,14,16,14), BorderBrush = line, BorderThickness = new Thickness(0,0,0,1), Child = Text(title,14,false,true) }; stack.Children.Add(h); stack.Children.Add(content);
            return new Border { BorderBrush = line, BorderThickness = new Thickness(1), CornerRadius = new CornerRadius(6), Child = stack };
        }
        FrameworkElement Block(JourneyBlock block)
        {
            var paragraph = block as ParagraphBlock; if (paragraph != null) { return Text(paragraph.Text,paragraph.Muted ? 12 : 14,paragraph.Muted); }
            var notice = block as NoticeBlock; if (notice != null)
            {
                string bg = notice.Tone == NoticeTone.Error ? "#FDEBEC" : notice.Tone == NoticeTone.Warning ? "#FFF3DC" : notice.Tone == NoticeTone.Success ? "#E5F5E8" : "#E6F1FC";
                var row = new Grid(); row.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(28) }); row.ColumnDefinitions.Add(new ColumnDefinition());
                var symbol = (Viewbox)Icon(notice.Tone == NoticeTone.Error ? RowState.Warning : notice.Tone == NoticeTone.Warning ? RowState.Warning : notice.Tone == NoticeTone.Success ? RowState.Success : RowState.Information,14);
                if (notice.Tone == NoticeTone.Error) ((Path)symbol.Child).Stroke = Brush("#D72C31"); row.Children.Add(symbol);
                var text = Text(notice.Text,13); text.Foreground = Brush(notice.Tone == NoticeTone.Error ? "#D72C31" : notice.Tone == NoticeTone.Warning ? "#9E6500" : notice.Tone == NoticeTone.Success ? "#16832C" : "#005DBB"); row.Children.Add(text); Grid.SetColumn(text,1);
                return new Border { Background = Brush(bg), Padding = new Thickness(12), CornerRadius = new CornerRadius(6), Child = row };
            }
            var rows = block as RowsBlock; if (rows != null)
            {
                var list = new StackPanel { Margin = new Thickness(16,12,16,16) };
                foreach (var item in rows.Rows)
                {
                    var row = new Grid { Margin = new Thickness(0,8,0,0) }; row.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(26) }); row.ColumnDefinitions.Add(new ColumnDefinition());
                    var icon = Icon(item.State,14); icon.VerticalAlignment = VerticalAlignment.Top; icon.Margin = new Thickness(0,3,8,0); row.Children.Add(icon);
                    var labels = new StackPanel(); labels.Children.Add(Text(item.Title,14,false,true)); if (!String.IsNullOrEmpty(item.Detail)) { var detail = Text(item.Detail,12,true); if (item.Detail.StartsWith(@"C:\",StringComparison.Ordinal) || item.Detail.StartsWith("NT SERVICE",StringComparison.Ordinal)) detail.FontFamily = new FontFamily("Consolas"); detail.Margin = new Thickness(0,2,0,0); labels.Children.Add(detail); }
                    row.Children.Add(labels); Grid.SetColumn(labels,1); list.Children.Add(new Border { BorderBrush = Brush("#EEEEEE"), BorderThickness = new Thickness(0,0,0,1), Padding = new Thickness(0,0,0,10), Child = row });
                }
                return Card(rows.Title,list);
            }
            var details = block as DetailsBlock; if (details != null)
            {
                var list = new StackPanel { Margin = new Thickness(16,12,16,14) };
                foreach (var item in details.Rows)
                {
                    var row = new Grid { Margin = new Thickness(0,4,0,4) }; row.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(166) }); row.ColumnDefinitions.Add(new ColumnDefinition()); row.Children.Add(Text(item.Label,14,true));
                    FrameworkElement value = item.Badge ? (FrameworkElement)new Border { Background = Brush("#E3F3E6"), CornerRadius = new CornerRadius(4), Padding = new Thickness(8,2,8,2), HorizontalAlignment = HorizontalAlignment.Left, Child = new TextBlock { Text = item.Value, FontSize = 12, Foreground = Brush("#087B20"), TextWrapping = TextWrapping.Wrap } } : Text(item.Value);
                    row.Children.Add(value); Grid.SetColumn(value,1); list.Children.Add(row);
                }
                return Card(details.Title,list);
            }
            var code = block as CodeBlock; if (code != null)
            {
                var list = new StackPanel(); list.Children.Add(Text("Código de pareamento")); var input = Input(code.DisplayValue,"Código de pareamento",code.Working); input.Width = 280; input.HorizontalAlignment = HorizontalAlignment.Left; input.Height = 48; input.FontFamily = new FontFamily("Consolas"); input.FontSize = 24; input.FontWeight = FontWeights.Bold; input.TextAlignment = TextAlignment.Center; input.Margin = new Thickness(0,6,0,6); if (code.Invalid) input.BorderBrush = Brush("#E14C50"); list.Children.Add(input);
                if (code.Message != "") { var message = Text((code.Working ? "⟳  " : "⚠  ")+code.Message,12); message.Foreground = Brush(code.Working ? "#006FD6" : "#D72C31"); message.Margin = new Thickness(0,0,0,6); list.Children.Add(message); }
                list.Children.Add(Text("8 caracteres. O código é gerado no QG do CRM Farma, na página da loja, vale 72 horas e funciona uma única vez.",12,true)); return list;
            }
            var db = block as DatabaseBlock; if (db != null)
            {
                var list = new StackPanel(); list.Children.Add(FormRow("Servidor",db.Server,"Porta",db.Port,2,1)); list.Children.Add(FormRow("Banco",db.Database,"Loja/filial no ERP",db.Store,1,1,true)); list.Children.Add(FormRow("Usuário",db.User,"Senha","••••••••••",1,1));
                if(editableInputs && !operationalInputs) list.Children.Add(Text("PRÉVIA: use apenas dados fictícios. Nenhuma conexão será realizada.",12,true));
                list.Children.Add(Text("Use o usuário dedicado somente leitura, criado por quem administra o banco. O instalador não cria usuários nem altera permissões no MariaDB. A senha é protegida neste computador (DPAPI) antes de ser guardada e nunca vai ao QG.",12,true)); return list;
            }
            var success = block as SuccessBlock; if (success != null)
            {
                var row = new Grid(); row.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(40) }); row.ColumnDefinitions.Add(new ColumnDefinition()); row.Children.Add(new Border { Background = Brush("#E3F3E6"), CornerRadius = new CornerRadius(22), Width = 28, Height = 44, HorizontalAlignment = HorizontalAlignment.Left, Child = Icon(RowState.Success,22) }); var message = Text(success.Text); row.Children.Add(message); Grid.SetColumn(message,1); return row;
            }
            var log = block as LogPathBlock; if (log != null)
            {
                var row = new Grid(); row.ColumnDefinitions.Add(new ColumnDefinition()); row.ColumnDefinitions.Add(new ColumnDefinition { Width = GridLength.Auto }); var path = Text(log.DisplayPath,10,true); path.FontFamily = new FontFamily("Consolas"); path.VerticalAlignment = VerticalAlignment.Center; row.Children.Add(path); var copy = Button("▢ Copiar caminho",false,true); copy.FontSize = 11; copy.MinHeight = 26; copy.Padding = new Thickness(8,2,8,2); copy.Click += delegate { Emit("copy-path"); }; row.Children.Add(copy); Grid.SetColumn(copy,1); return new Border { BorderBrush = line, BorderThickness = new Thickness(1), Background = Brush("#FAFAFA"), Padding = new Thickness(8), CornerRadius = new CornerRadius(4), Child = row };
            }
            throw new ArgumentException("Unknown presentation block");
        }
        Ui.TextBox Input(string value,string name,bool locked = false)
        {
            bool editable=editableInputs && !locked; string saved;
            bool liveCode=operationalInputs&&name=="Código de pareamento";
            if(liveCode&&operationalCodeInput!=null) { operationalCodeInput.IsReadOnly=!editable; return operationalCodeInput; }
            var field = new Ui.TextBox { Text = liveCode ? "" : editableInputs && draft.TryGetValue(name,out saved) ? saved : value, IsReadOnly = !editable, MaxLength = name=="Porta" ? 5 : name=="Código de pareamento" ? 32 : 256, ClearButtonEnabled = false, MinHeight = 36, VerticalContentAlignment = VerticalAlignment.Center, FontSize = 14, Foreground = foreground, Background = Brushes.White, BorderBrush = Brush("#D2D2D2"), BorderThickness = new Thickness(1), Padding = new Thickness(12,6,12,6) };
            if(editable&&!liveCode) { if(operationalInputs) draft[name]=field.Text; field.TextChanged+=delegate { draft[name]=field.Text; }; }
            if(liveCode) operationalCodeInput=field;
            field.Template = (ControlTemplate)XamlReader.Parse("<ControlTemplate xmlns='http://schemas.microsoft.com/winfx/2006/xaml/presentation' TargetType='{x:Type TextBox}' xmlns:x='http://schemas.microsoft.com/winfx/2006/xaml'><Border Background='{TemplateBinding Background}' BorderBrush='{TemplateBinding BorderBrush}' BorderThickness='{TemplateBinding BorderThickness}' CornerRadius='6'><ScrollViewer x:Name='PART_ContentHost' VerticalAlignment='Center'/></Border></ControlTemplate>");
            AutomationProperties.SetName(field,name); field.ToolTip=editable ? operationalInputs ? "Informe os dados para esta instalação." : "Prévia: use somente dados fictícios. Nada será gravado ou enviado." : "Somente leitura"; return field; }
        Ui.PasswordBox PasswordInput()
        {
            if(passwordInput==null)
            {
                passwordInput=new Ui.PasswordBox { Password="demonstracao", PasswordChar='●', RevealButtonEnabled=true, ClearButtonEnabled=false, MaxLength=256, MinHeight=36, FontSize=14, Foreground=foreground, Background=Brushes.White, BorderBrush=Brush("#D2D2D2"), BorderThickness=new Thickness(1), Padding=new Thickness(12,6,12,6), VerticalContentAlignment=VerticalAlignment.Center, ToolTip="Prévia: não informe uma senha real. O teste é apenas simulado." };
                AutomationProperties.SetName(passwordInput,"Senha");
            }
            return passwordInput;
        }
        FrameworkElement FormRow(string label1,string value1,string label2,string value2,int width1,int width2,bool store = false)
        {
            var row = new Grid { Margin = new Thickness(0,0,0,14) }; row.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(width1,GridUnitType.Star) }); row.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(12) }); row.ColumnDefinitions.Add(new ColumnDefinition { Width = new GridLength(width2,GridUnitType.Star) });
            for (int i=0;i<2;i++) { var field = new StackPanel(); string name=i==0 ? label1 : label2; field.Children.Add(Text(name));
                if(operationalInputs&&name=="Senha") {
                    if(protectedPasswordInput==null) { protectedPasswordInput=new System.Windows.Controls.PasswordBox { PasswordChar='●',MaxLength=256,MinHeight=36,FontSize=14,Foreground=foreground,Background=Brushes.White,BorderBrush=Brush("#D2D2D2"),BorderThickness=new Thickness(1),Padding=new Thickness(12,6,12,6),VerticalContentAlignment=VerticalAlignment.Center }; AutomationProperties.SetName(protectedPasswordInput,"Senha"); }
                    protectedPasswordInput.Margin=new Thickness(0,6,0,0);field.Children.Add(protectedPasswordInput);row.Children.Add(field);Grid.SetColumn(field,i*2);continue;
                }
                if(editableInputs && name=="Senha") { var password=PasswordInput(); password.Margin=new Thickness(0,6,0,0); field.Children.Add(password); row.Children.Add(field); Grid.SetColumn(field,i*2); continue; }
                var input = Input(i==0 ? value1 : value2,name,store && i==1); input.Margin = new Thickness(0,6,0,0); if (store && i==1) input.Background = Brush("#F5F5F5");
                if (i==1 && label2=="Senha") {
                    var wrap = new Grid { Margin = input.Margin }; input.Margin = new Thickness(0); wrap.Children.Add(input);
                    wrap.Children.Add(new Path { Data = Geometry.Parse("M1,8 C4,2 12,2 15,8 C12,14 4,14 1,8 Z M10,8 A2,2 0 1 1 9.99,8"), Stroke = muted, StrokeThickness = 1.2, Width = 16, Height = 16, HorizontalAlignment = HorizontalAlignment.Right, VerticalAlignment = VerticalAlignment.Center, Margin = new Thickness(0,0,13,0), IsHitTestVisible = false }); field.Children.Add(wrap);
                } else field.Children.Add(input); if (store && i==1) { var note = Text("Definida pela central. Não pode ser alterada aqui.",12,true); note.Margin = new Thickness(0,6,0,0); field.Children.Add(note); } row.Children.Add(field); Grid.SetColumn(field,i*2); }
            return row;
        }
    }
}
