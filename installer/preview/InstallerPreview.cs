// Standalone visual preview. No installer/agent references, native calls or host inspection.
using System;
using System.Collections.Generic;
using System.Drawing;
using System.Drawing.Imaging;
using System.IO;
using System.Windows.Forms;

namespace CRMF.InstallerPreview
{
    internal sealed class Scene
    {
        internal readonly string Id, Name, Title, Subtitle, Next;
        internal readonly int Step;
        internal Scene(string id, string name, int step, string title, string subtitle, string next)
        { Id = id; Name = name; Step = step; Title = title; Subtitle = subtitle; Next = next; }
        public override string ToString() { return Name; }
    }

    internal static class Catalog
    {
        internal static readonly string[] Steps = { "Boas-vindas", "Permissões", "Arquivos", "Configuração", "Verificações", "Parear e ativar", "Conclusão" };
        internal static readonly Scene[] Scenes = {
            new Scene("welcome", "01 · Boas-vindas", 0, "Bem-vindo à instalação do agente", "Confira como será a configuração nesta máquina.", "permissions"),
            new Scene("requirements", "01 · Requisito não atendido", 0, "Confira os requisitos", "Exemplo de bloqueio antes de qualquer instalação.", "welcome"),
            new Scene("permissions", "02 · Permissões", 1, "Permissões necessárias", "Veja o que o instalador real precisará fazer.", "files"),
            new Scene("files", "03 · Instalação dos arquivos", 2, "Preparando os arquivos", "Exemplo visual: o serviço permanece parado e Manual nesta etapa.", "bank"),
            new Scene("bank", "04 · Banco do ERP", 3, "Conexão com o banco do Linx Big", "Dados fictícios, somente para avaliação do formulário.", "bank-ok"),
            new Scene("bank-error", "04 · Banco: erro", 3, "Conexão com o banco do Linx Big", "Exemplo de acesso negado; nenhum banco foi consultado.", "bank-ok"),
            new Scene("bank-ok", "04 · Banco: teste aprovado", 3, "Conexão com o banco do Linx Big", "Confirmação ilustrativa, sem conexão real.", "code"),
            new Scene("code", "04 · Código e perfil esperado", 3, "Código de pareamento", "Confira o destino antes de consumir o código.", "testing"),
            new Scene("expired", "04 · Código expirado", 3, "Código de pareamento", "Exemplo de convite expirado.", "code"),
            new Scene("invalid", "04 · Código inválido", 3, "Código de pareamento", "Exemplo de código recusado.", "code"),
            new Scene("used", "04 · Código já utilizado", 3, "Código de pareamento", "Não recriar ou substituir o dispositivo automaticamente.", "code"),
            new Scene("testing", "05 · Verificações em andamento", 4, "Verificações de conexão", "Somente diagnóstico. Esta etapa não consome o código.", "review"),
            new Scene("test-fail", "05 · Verificações: falha", 4, "Não foi possível concluir as verificações", "Exemplo de indisponibilidade da central.", "testing"),
            new Scene("review", "05 · Conferência antes de parear", 4, "Confira a rede, a loja e o dispositivo", "No fluxo real, o pareamento só ocorre após confirmação explícita.", "pairing"),
            new Scene("pairing", "06 · Pareamento em andamento", 5, "Confirmando o pareamento", "Identidade original protegida antes da solicitação definitiva.", "paired"),
            new Scene("uncertain", "06 · Resultado não confirmado", 5, "Resultado do pareamento não confirmado", "Uma resposta ausente não significa que a operação falhou.", null),
            new Scene("paired", "06 · Pareamento confirmado", 5, "Pareamento confirmado", "Confirmação ilustrativa para a identidade esperada.", "activation"),
            new Scene("activation", "06 · Ativação", 5, "Ativando o agente", "Etapa separada, posterior à configuração e ao pareamento.", "success"),
            new Scene("success", "07 · Conclusão", 6, "Configuração concluída — simulação", "Este resumo não descreve o estado deste computador.", null),
            new Scene("failed-before", "Falha · Antes do pareamento", 4, "A configuração não foi concluída", "Arquivos e registros existentes devem ser preservados.", null),
            new Scene("failed-after", "Falha · Depois do pareamento", 5, "A ativação não foi concluída", "Falha ao iniciar não autoriza revogação nem novo pareamento.", null),
            new Scene("existing", "Instalação existente", 0, "Instalação existente detectada", "Cenário ilustrativo; esta prévia não inspeciona o computador.", null),
            new Scene("cancel", "Saída · Estado preservado", 0, "Prévia interrompida", "Nenhuma operação real foi executada.", null)
        };
        internal static int Index(string id)
        {
            for (int i = 0; i < Scenes.Length; i++) if (Scenes[i].Id == id) return i;
            throw new ArgumentException("Unknown preview scene");
        }
    }

    internal sealed class PreviewForm : Form
    {
        readonly ComboBox scenes = new ComboBox(), themes = new ComboBox();
        readonly Panel side = new Panel(), viewport = new Panel();
        readonly FlowLayoutPanel actions = new FlowLayoutPanel();
        readonly TableLayoutPanel content = new TableLayoutPanel(), shell = new TableLayoutPanel();
        readonly Label safety = new Label(), version = new Label();
        readonly Font regular = new Font("Segoe UI", 10), bold = new Font("Segoe UI", 10, FontStyle.Bold), heading = new Font("Segoe UI", 14, FontStyle.Bold);
        Color page, surface, ink, muted, border, blue, success, error, infoBackground, errorBackground;
        bool rendering;
        readonly Stack<string> history = new Stack<string>();
        bool fontsDisposed;
        internal int SceneIndex { get { return scenes.SelectedIndex; } }
        internal int ThemeIndex { get { return themes.SelectedIndex; } }
        internal Scene Current { get { return Catalog.Scenes[SceneIndex]; } }
        internal int VisitedActions;

        internal PreviewForm()
        {
            AntdUI.Config.Animation = false;
            AntdUI.Config.TextRenderingHighQuality = true;
            AntdUI.Config.FocusBorderEnabled = true;
            Text = "CRM Farma · AntdUI · PRÉVIA VISUAL — SEM AÇÕES REAIS";
            Font = regular;
            AutoScaleDimensions = new SizeF(96, 96);
            AutoScaleMode = AutoScaleMode.Dpi;
            StartPosition = FormStartPosition.CenterScreen;
            Size available = Screen.PrimaryScreen.WorkingArea.Size;
            ClientSize = new Size(Math.Min(940, available.Width - 40), Math.Min(790, available.Height - 80));
            MinimumSize = new Size(Math.Min(720, available.Width - 20), Math.Min(540, available.Height - 40));
            shell.Dock = DockStyle.Fill;
            shell.ColumnCount = 2;
            shell.ColumnStyles.Add(new ColumnStyle(SizeType.Absolute, 185));
            shell.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100));
            shell.RowCount = 4;
            shell.RowStyles.Add(new RowStyle(SizeType.Absolute, 48));
            shell.RowStyles.Add(new RowStyle(SizeType.Absolute, 51));
            shell.RowStyles.Add(new RowStyle(SizeType.Percent, 100));
            shell.RowStyles.Add(new RowStyle(SizeType.Absolute, 64));
            Controls.Add(shell);

            var toolbar = new FlowLayoutPanel { Dock = DockStyle.Fill, Padding = new Padding(12, 6, 8, 0), WrapContents = false };
            toolbar.Controls.Add(new Label { Text = "&Tela:", AutoSize = true, Padding = new Padding(0, 5, 0, 0) });
            scenes.DropDownStyle = ComboBoxStyle.DropDownList;
            scenes.Width = 335;
            scenes.AccessibleName = "Tela de demonstração";
            foreach (Scene scene in Catalog.Scenes) scenes.Items.Add(scene);
            toolbar.Controls.Add(scenes);
            toolbar.Controls.Add(new Label { Text = "Te&ma:", AutoSize = true, Padding = new Padding(8, 5, 0, 0) });
            themes.DropDownStyle = ComboBoxStyle.DropDownList;
            themes.Width = 100;
            themes.AccessibleName = "Tema da prévia";
            themes.Items.AddRange(new object[] { "Claro", "Escuro" });
            toolbar.Controls.Add(themes);
            shell.Controls.Add(toolbar, 0, 0);
            shell.SetColumnSpan(toolbar, 2);
            safety.Text = "PRÉVIA VISUAL · Dados fictícios · Sem instalação, ERP, rede, pareamento ou alteração de serviços. Não informe credenciais reais.";
            safety.Dock = DockStyle.Fill;
            safety.Padding = new Padding(14, 7, 12, 0);
            safety.AccessibleName = "Aviso permanente de simulação";
            shell.Controls.Add(safety, 0, 1);
            shell.SetColumnSpan(safety, 2);
            side.Dock = DockStyle.Fill;
            side.Padding = new Padding(18, 22, 10, 10);
            shell.Controls.Add(side, 0, 2);
            viewport.Dock = DockStyle.Fill;
            viewport.AutoScroll = true;
            viewport.Padding = new Padding(26, 22, 22, 16);
            content.AutoSize = true;
            content.AutoSizeMode = AutoSizeMode.GrowAndShrink;
            content.ColumnCount = 1;
            content.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100));
            content.Margin = Padding.Empty;
            content.Location = new Point(viewport.Padding.Left, viewport.Padding.Top);
            viewport.Controls.Add(content);
            viewport.SizeChanged += delegate { FitContent(); };
            shell.Controls.Add(viewport, 1, 2);

            var footer = new TableLayoutPanel { Dock = DockStyle.Fill, ColumnCount = 2, Padding = new Padding(12, 10, 12, 8) };
            footer.RowCount = 1;
            footer.RowStyles.Add(new RowStyle(SizeType.Percent, 100));
            footer.ColumnStyles.Add(new ColumnStyle(SizeType.Absolute, 165));
            footer.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100));
            version.Text = "AntdUI · NÃO ASSINADA";
            version.Dock = DockStyle.Fill;
            version.Font = new Font("Segoe UI", 8);
            version.TextAlign = ContentAlignment.MiddleLeft;
            footer.Controls.Add(version, 0, 0);
            actions.FlowDirection = FlowDirection.RightToLeft;
            actions.WrapContents = false;
            actions.Dock = DockStyle.Fill;
            footer.Controls.Add(actions, 1, 0);
            shell.Controls.Add(footer, 0, 3);
            shell.SetColumnSpan(footer, 2);
            scenes.SelectedIndexChanged += delegate { if (!rendering) { history.Clear(); RenderScene(); } };
            themes.SelectedIndexChanged += delegate { if (!rendering) RenderScene(); };
            rendering = true;
            scenes.SelectedIndex = 0;
            themes.SelectedIndex = 0;
            rendering = false;
            RenderScene();
        }

        void Palette()
        {
            bool dark = ThemeIndex == 1;
            AntdUI.Config.Mode = dark ? AntdUI.TMode.Dark : AntdUI.TMode.Light;
            page = dark ? Color.FromArgb(37, 37, 37) : Color.White;
            surface = dark ? Color.FromArgb(25, 25, 25) : Color.FromArgb(249, 249, 249);
            ink = dark ? Color.FromArgb(235, 235, 235) : Color.FromArgb(65, 65, 65);
            muted = dark ? Color.FromArgb(185, 185, 185) : Color.FromArgb(100, 100, 100);
            border = dark ? Color.FromArgb(85, 85, 85) : Color.FromArgb(215, 215, 215);
            blue = dark ? Color.FromArgb(112, 190, 255) : Color.FromArgb(0, 95, 184);
            success = dark ? Color.FromArgb(110, 220, 145) : Color.FromArgb(10, 112, 45);
            error = dark ? Color.FromArgb(255, 160, 153) : Color.FromArgb(175, 32, 32);
            infoBackground = dark ? Color.FromArgb(30, 53, 70) : Color.FromArgb(231, 242, 253);
            errorBackground = dark ? Color.FromArgb(68, 36, 36) : Color.FromArgb(253, 237, 237);
            if (SystemInformation.HighContrast)
            {
                page = surface = infoBackground = errorBackground = SystemColors.Window;
                ink = muted = success = error = SystemColors.WindowText;
                blue = SystemColors.HotTrack; border = SystemColors.WindowText;
            }
        }

        static void ClearControls(Control parent)
        { while (parent.Controls.Count > 0) parent.Controls[0].Dispose(); }

        void FitContent()
        {
            // Reserve scrollbar width even before it appears: stable wrapping, no horizontal scroll.
            int width = Math.Max(100, viewport.ClientSize.Width - viewport.Padding.Horizontal - SystemInformation.VerticalScrollBarWidth);
            content.MinimumSize = Size.Empty;
            content.MaximumSize = new Size(width, 0);
            content.MinimumSize = new Size(width, 0);
            content.Width = width;
            ConstrainText(content, width);
        }
        static void ConstrainText(Control parent, int width)
        {
            foreach (Control child in parent.Controls)
            {
                int available = Math.Max(80, width - child.Margin.Horizontal);
                if (child is Label || child is TableLayoutPanel) child.MaximumSize = new Size(available, 0);
                var alert = child as AntdUI.Alert;
                if (alert != null)
                    alert.Height = Math.Max(64, TextRenderer.MeasureText(alert.Text, alert.Font,
                        new Size(Math.Max(100, available - 80), int.MaxValue), TextFormatFlags.WordBreak).Height + 64);
                ConstrainText(child, Math.Max(80, available - child.Padding.Horizontal - 4));
            }
        }

        Label TextBlock(string text, Color color, Font font)
        {
            return new Label { Text = text, AutoSize = true, Dock = DockStyle.Top, ForeColor = color, Font = font,
                Margin = new Padding(0, 0, 0, 12), UseMnemonic = false };
        }
        void Add(Control control)
        {
            content.RowCount++;
            content.RowStyles.Add(new RowStyle(SizeType.AutoSize));
            content.Controls.Add(control, 0, content.RowCount - 1);
        }
        void Paragraph(string text) { Add(TextBlock(text, muted, regular)); }
        void Notice(string text, bool failure)
        {
            var box = new AntdUI.Alert { Text = text, TextTitle = failure ? "Atenção" : "Informação",
                Icon = failure ? AntdUI.TType.Error : AntdUI.TType.Info,
                TextColor = failure ? error : blue, Font = regular, Dock = DockStyle.Top,
                Height = 88, Radius = 6, BorderWidth = 1, CloseIcon = false, Loop = false,
                Margin = new Padding(0, 0, 0, 16), AccessibleRole = AccessibleRole.StaticText,
                AccessibleName = (failure ? "Atenção. " : "Informação. ") + text };
            Add(box);
        }
        void Card(string title, params string[] rows)
        {
            var card = new TableLayoutPanel { AutoSize = true, AutoSizeMode = AutoSizeMode.GrowAndShrink,
                Dock = DockStyle.Top, ColumnCount = 1, Padding = new Padding(14), Margin = new Padding(0, 0, 0, 15),
                BorderStyle = BorderStyle.FixedSingle, BackColor = page };
            card.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100));
            var header = TextBlock(title, ink, bold);
            header.Padding = new Padding(3, 4, 3, 2);
            card.Controls.Add(header);
            foreach (string row in rows)
            {
                Color color = row.StartsWith("✓") ? success : row.StartsWith("✕") ? error : ink;
                var line = TextBlock(row, color, regular);
                line.Padding = new Padding(3, 8, 3, 4);
                card.Controls.Add(line);
            }
            Add(card);
        }
        Control FieldControl(string name, string value, bool secret)
        {
            var field = new TableLayoutPanel { AutoSize = true, AutoSizeMode = AutoSizeMode.GrowAndShrink,
                ColumnCount = 1, Dock = DockStyle.Top, Margin = new Padding(0, 0, 0, 13) };
            field.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 100));
            var label = TextBlock(name, ink, regular);
            label.Margin = new Padding(0, 0, 0, 5);
            field.Controls.Add(label);
            var input = new AntdUI.Input { Text = value, ReadOnly = true, UseSystemPasswordChar = secret, Dock = DockStyle.Top,
                Height = 42, AutoSize = false, Radius = 6, WaveSize = 0,
                BackColor = page, ForeColor = ink, BorderColor = border, BorderActive = blue,
                PasswordCopy = false, PasswordPaste = false,
                Status = Current.Id == "bank-error" ? AntdUI.TType.Error : Current.Id == "bank-ok" ? AntdUI.TType.Success : AntdUI.TType.None,
                Margin = Padding.Empty, AccessibleName = name, AccessibleRole = AccessibleRole.Text,
                AccessibleDescription = "Valor fictício somente leitura. Não informe dados reais." };
            field.Controls.Add(input);
            return field;
        }
        void Field(string name, string value, bool secret) { Add(FieldControl(name, value, secret)); }
        void FieldPair(string leftName, string leftValue, string rightName, string rightValue, bool secret)
        {
            var pair = new TableLayoutPanel { AutoSize = true, AutoSizeMode = AutoSizeMode.GrowAndShrink,
                ColumnCount = 2, Dock = DockStyle.Top, Margin = Padding.Empty };
            pair.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 60));
            pair.ColumnStyles.Add(new ColumnStyle(SizeType.Percent, 40));
            var left = FieldControl(leftName, leftValue, false);
            left.Margin = new Padding(0, 0, 12, 13);
            pair.Controls.Add(left, 0, 0);
            pair.Controls.Add(FieldControl(rightName, rightValue, secret), 1, 0);
            Add(pair);
        }
        void ActionButton(string text, string target, bool primary)
        {
            var button = new AntdUI.Button { Text = text, AutoSizeMode = AntdUI.TAutoSize.Width, Height = 38,
                MinimumSize = new Size(82, 38), Radius = 6, WaveSize = 0,
                Type = primary ? AntdUI.TTypeMini.Primary : AntdUI.TTypeMini.Default,
                BackColor = primary ? Color.FromArgb(0, 102, 190) : page,
                ForeColor = primary ? Color.White : ink, Margin = new Padding(6, 0, 0, 0),
                AccessibleName = text.Replace("&", ""),
                AccessibleDescription = target == null ? "Fecha somente a prévia visual." : "Navega para outro cenário fictício; não executa operações reais.", Tag = target };
            if (SystemInformation.HighContrast) { button.BackColor = SystemColors.Control; button.ForeColor = SystemColors.ControlText; }
            button.Click += delegate { VisitedActions++; if (target == null) Close(); else Navigate(target); };
            actions.Controls.Add(button);
            if (primary) AcceptButton = button;
        }
        internal void Navigate(string id)
        {
            if (history.Count > 0 && history.Peek() == id) history.Pop();
            else history.Push(Current.Id);
            rendering = true;
            scenes.SelectedIndex = Catalog.Index(id);
            rendering = false;
            RenderScene();
            viewport.Focus();
        }
        internal void SelectScene(int index, int theme)
        {
            rendering = true; scenes.SelectedIndex = index; themes.SelectedIndex = theme; rendering = false;
            history.Clear(); RenderScene();
        }
        void ExpectedProfile()
        {
            Card("Perfil esperado · EXEMPLO FICTÍCIO", "Rede: Rede Demonstração", "Loja: Loja Demonstração · Unidade A",
                "Dispositivo reservado: DEMO-001 (apelido ilustrativo)", "Central: ingest.synthetic.invalid · sem conexão",
                "No instalador real, os UUIDs e a filial vêm do vínculo autorizado pela central.");
        }
        internal void RenderScene()
        {
            if (SceneIndex < 0 || ThemeIndex < 0) return;
            SuspendLayout(); content.SuspendLayout();
            Palette();
            BackColor = page; ForeColor = ink;
            shell.BackColor = surface; side.BackColor = surface; viewport.BackColor = page;
            safety.BackColor = infoBackground; safety.ForeColor = blue; version.ForeColor = muted;
            scenes.BackColor = themes.BackColor = page; scenes.ForeColor = themes.ForeColor = ink;
            foreach (Control c in shell.Controls[0].Controls) if (c is Label) c.ForeColor = ink;
            ClearControls(side); ClearControls(content); ClearControls(actions);
            content.RowStyles.Clear(); content.RowCount = 0; AcceptButton = null;
            var sidebar = new FlowLayoutPanel { Dock = DockStyle.Fill, FlowDirection = FlowDirection.TopDown, WrapContents = false, AutoScroll = true };
            sidebar.Controls.Add(TextBlock("▣  CRM Farma", ink, bold));
            var steps = new AntdUI.Steps { Vertical = true, Width = 140, Height = 315,
                Current = Current.Step, ForeColor = ink, Font = regular,
                AccessibleName = "Etapas ilustrativas. Atual: " + Catalog.Steps[Current.Step],
                AccessibleDescription = "Somente indicador; não permite saltar operações ou autorizações." };
            for (int i = 0; i < Catalog.Steps.Length; i++)
                steps.Items.Add(new AntdUI.StepsItem(Catalog.Steps[i]));
            if (Current.Id.StartsWith("failed")) steps.Status = AntdUI.TStepState.Error;
            if (Current.Id == "uncertain") steps.Status = AntdUI.TStepState.Wait;
            sidebar.Controls.Add(steps);
            side.Controls.Add(sidebar);
            Add(TextBlock(Current.Title, ink, heading)); Paragraph(Current.Subtitle);
            string id = Current.Id;
            switch (id)
            {
                case "welcome":
                case "requirements":
                    Paragraph("O agente será configurado uma vez no computador responsável pela coleta da loja, não em cada caixa. Esta prévia apenas apresenta o assistente.");
                    Card("Requisitos · valores ilustrativos", "✓ Windows 10/11 ou Windows Server 2016+ compatível",
                        "• Permissão administrativa: solicitada apenas pelo instalador real",
                        id == "requirements" ? "✕ Espaço insuficiente — exemplo de bloqueio" : "✓ Espaço em disco — exemplo de requisito atendido",
                        "• HTTPS de saída: ainda não verificado", "• Banco Linx Big: verificado na etapa de configuração");
                    if (id == "requirements") Notice("No instalador real, requisitos não atendidos impedem o avanço. Nenhum requisito deste PC foi medido.", true);
                    else Notice("A instalação, o serviço, o ERP e os dados existentes não serão consultados nem modificados por esta prévia.", false);
                    break;
                case "permissions":
                    Card("O que o fluxo real precisará fazer", "CRMFAgent: conta virtual NT SERVICE\\CRMFAgent; inicialmente Manual e parado.",
                        "Binários: Program Files\\CRMF. SYSTEM/Administradores escrevem; usuários autenticados leem e executam.",
                        "Estado: ProgramData\\CRMF, com acesso privado. Credenciais e identidade protegidas pelo Windows (DPAPI).",
                        "Rede: somente conexões de saída por HTTPS, sem abrir portas de entrada.",
                        "ERP: usuário dedicado somente leitura; nenhum usuário ou permissão criado automaticamente.");
                    Notice("O pacote atual registra apenas CRMFAgent. Updater é um binário separado; serviço e atualização automática não são prometidos nesta prévia.", false);
                    break;
                case "files":
                    Card("Preparação · progresso simulado", "✓ Conferir integridade e assinatura — exemplo visual",
                        "↻ Copiar binários e registrar CRMFAgent parado/Manual", "• Conferir os arquivos e registrar o resultado");
                    Add(new AntdUI.Progress { Value = 0.62F, Radius = 6, Dock = DockStyle.Top, Height = 22,
                        Margin = new Padding(0, 0, 0, 16), AccessibleName = "Progresso fictício: 62 por cento" });
                    Notice("Nenhum arquivo está sendo instalado. Configuração, pareamento e ativação são etapas separadas.", false);
                    break;
                case "bank":
                case "bank-error":
                case "bank-ok":
                    if (id == "bank-error") Notice("Exemplo: acesso negado. Confira o usuário dedicado e a senha com o responsável técnico. Não conceda permissões de escrita.", true);
                    if (id == "bank-ok") Notice("Conexão aprovada — SIMULAÇÃO. No fluxo real, editar qualquer campo invalida esta confirmação.", false);
                    FieldPair("Servidor", "localhost (exemplo)", "Porta", "3306", false);
                    Field("Banco", "banco_demonstracao", false);
                    FieldPair("Usuário somente leitura", "usuario_demo", "Senha fictícia", "demonstracao", true);
                    Paragraph("Campos bloqueados nesta prévia: não informe credenciais reais. No instalador real, a senha fica protegida nesta máquina e não é enviada à central.");
                    break;
                case "code":
                case "expired":
                case "invalid":
                case "used":
                    Field("Código fictício · somente leitura", "DEMO-NÃO-VÁLIDO", false);
                    if (id == "expired") Notice("Convite expirado. A renovação deverá preservar a reserva e o dispositivo originais; não recrie o cadastro.", true);
                    if (id == "invalid") Notice("Código não aceito. Confira o código recebido pelo canal autorizado. Esta prévia não valida códigos.", true);
                    if (id == "used") Notice("Código já utilizado. Inspecione o vínculo com a identidade original; não peça um novo dispositivo como solução automática.", true);
                    Paragraph("No fluxo real, formato e expiração correspondem ao convite emitido pela central. Código e perfil não são credenciais para substituir uma instalação existente.");
                    ExpectedProfile();
                    Notice("Avançar para as verificações não consome o código nem confirma o pareamento.", false);
                    break;
                case "testing":
                case "test-fail":
                    Card("Diagnóstico · sem pareamento", "✓ Conexão somente leitura com o ERP — simulação",
                        "✓ Compatibilidade do conector — simulação", id == "test-fail" ? "✕ Conectividade HTTPS: sem resposta — simulação" : "↻ Conectividade HTTPS da central — simulação",
                        "• Conferência do perfil e da filial autorizada", "• Pareamento definitivo: não solicitado nesta etapa");
                    Notice(id == "test-fail" ? "Falha de diagnóstico. Preserve os arquivos. Não há autorização para refazer escritas ou afirmar que um convite continua válido sem confirmação." : "Nenhuma coleta é realizada durante o diagnóstico. O botão apenas mostra o próximo cenário.", id == "test-fail");
                    break;
                case "review":
                    Card("Verificações · todas ilustrativas", "✓ ERP e central acessíveis", "✓ Configuração e identidade original protegidas", "✓ Perfil esperado conferido; código ainda não consumido");
                    ExpectedProfile();
                    Notice("No fluxo real, confirmar pareamento é uma escrita definitiva. Confira o destino antes de prosseguir. Nesta prévia, o botão apenas muda de tela.", false);
                    break;
                case "pairing":
                    Card("Pareamento · sequência ilustrativa", "✓ Persistir configuração e chave originais antes da solicitação", "↻ Enviar solicitação única para o dispositivo reservado", "• Aguardar confirmação da mesma identidade");
                    Notice("Uma resposta perdida exige consulta explícita com a identidade original, nunca repetição automática ou geração de outra chave.", false);
                    break;
                case "uncertain":
                    Notice("Não foi possível confirmar o efeito da solicitação. Não repita o pareamento, não gere outra chave e não apague os dados locais.", true);
                    Card("Estado preservado", "Identidade e configuração originais mantidas", "Serviço não ativado automaticamente", "Próximo passo real: diagnóstico e consulta explícita com a identidade original");
                    Paragraph("Esta tela não oferece um botão de tentar novamente. A galeria acima permite continuar a avaliação visual, sem operar o dispositivo.");
                    break;
                case "paired":
                    ExpectedProfile();
                    Card("Confirmação ilustrativa", "✓ Pareamento confirmado para o dispositivo esperado", "• CRMFAgent ainda parado", "• Primeira coleta ainda não confirmada");
                    Notice("A ativação é separada e só poderá ocorrer após configuração e pareamento confirmados.", false);
                    break;
                case "activation":
                    Card("Ativação · exemplo visual", "✓ Configuração e pareamento confirmados", "↻ Configurar início automático e iniciar CRMFAgent", "• Confirmar estado do serviço e contato autenticado com a central");
                    Notice("Nenhum serviço será iniciado por esta prévia. Não há prazo fixo prometido para contato ou coleta.", false);
                    break;
                case "success":
                    Card("Resumo · EXEMPLO FICTÍCIO", "✓ Arquivos instalados — simulação", "✓ Configuração protegida — simulação", "✓ Pareamento confirmado — simulação", "✓ CRMFAgent em execução — simulação",
                        "• Contato com a central: ainda não confirmado", "• Primeira coleta: ainda não confirmada", "• Recepção e processamento: ainda não confirmados");
                    Paragraph("No produto real, o agente trabalha em segundo plano. Serviço em execução não comprova coleta nem processamento. Cada estado deve ser confirmado separadamente.");
                    break;
                case "failed-before":
                case "failed-after":
                    Notice(id == "failed-after" ? "Exemplo: o serviço não iniciou após pareamento confirmado." : "Exemplo: a configuração foi interrompida antes da solicitação de pareamento.", true);
                    Card("O que deve ser preservado", "Arquivos e registros existentes", "Configuração, identidade original e credenciais protegidas, se já criadas", "Spool e lotes existentes, sem nova extração",
                        id == "failed-after" ? "Pareamento confirmado: não revogar nem substituir automaticamente" : "Validade do convite: não presumir; conferir explicitamente");
                    Paragraph("Não reinicie, reinstale ou apague pastas para tentar novamente. No fluxo real, consulte o diagnóstico antes de decidir a continuação.");
                    break;
                case "existing":
                    Card("Cenário ilustrativo · não é leitura deste PC", "Arquivos do agente já instalados", "CRMFAgent: parado, início Manual", "ERP: ainda não configurado", "Pareamento: ainda não realizado");
                    Notice("Preserve a instalação e os registros. A continuação real exige uma ferramenta compatível e conferência do estado existente. Esta prévia não configura nem inicia o serviço.", false);
                    break;
                case "cancel":
                    Card("Somente a navegação foi interrompida", "Nenhuma instalação ou consulta de rede", "Nenhuma credencial real solicitada", "Nenhuma alteração nos arquivos ou serviços CRMF");
                    Paragraph("Você pode fechar esta janela ou selecionar outra tela na galeria acima.");
                    break;
                default: throw new InvalidOperationException("Scene missing");
            }
            ActionButton("&Fechar prévia", null, false);
            if (Current.Next != null)
            {
                string caption = "&Avançar (simular)";
                if (id == "bank" || id == "bank-error") caption = "&Testar (simular)";
                if (id == "review") caption = "&Parear (simular)";
                if (id == "paired") caption = "&Ativar (simular)";
                if (id == "requirements" || id == "expired" || id == "invalid" || id == "used") caption = "&Ver exemplo válido";
                if (id == "test-fail") caption = "&Rever diagnóstico";
                ActionButton(caption, Current.Next, true);
            }
            bool critical = id == "files" || id == "pairing" || id == "activation" || id == "uncertain" || id.StartsWith("failed") || id == "existing";
            if (!critical && history.Count > 0)
            {
                ActionButton("&Voltar", history.Peek(), false);
                // Back navigation is preview-only; each route is validated by the self-test.
            }
            content.ResumeLayout(true); FitContent(); viewport.AutoScrollPosition = Point.Empty;
            content.Location = new Point(viewport.Padding.Left, viewport.Padding.Top);
            ResumeLayout(true);
        }

        internal void ValidateView()
        {
            if (!safety.Visible && Visible) throw new Exception("Safety banner missing");
            ValidateFields(this);
            if (CountControls<AntdUI.Steps>(side) != 1) throw new Exception("AntdUI steps missing");
            if (Current.Id.StartsWith("bank") && CountControls<AntdUI.Input>(content) != 5) throw new Exception("AntdUI fields missing");
            if (Current.Id == "files" && CountControls<AntdUI.Progress>(content) != 1) throw new Exception("AntdUI progress missing");
            if (Current.Id == "uncertain" && CountControls<AntdUI.Alert>(content) != 1) throw new Exception("AntdUI alert missing");
            if (Current.Id == "uncertain" && actions.Controls.Count != 1) throw new Exception("Unsafe uncertain action");
            foreach (Control action in actions.Controls)
            {
                string target = action.Tag as string;
                if (target != null) Catalog.Index(target);
            }
            if (side.HorizontalScroll.Visible || viewport.HorizontalScroll.Visible) throw new Exception("Unexpected horizontal scrollbar");
            if (version.Height < 18) throw new Exception("Footer clipped");
            if (content.Width > viewport.ClientSize.Width - viewport.Padding.Horizontal) throw new Exception("Horizontal overflow: " + Current.Id + " content=" + content.Width + " viewport=" + viewport.ClientSize.Width);
        }
        static int CountControls<T>(Control parent) where T : Control
        {
            int count = 0;
            foreach (Control child in parent.Controls)
                count += (child is T ? 1 : 0) + CountControls<T>(child);
            return count;
        }
        static void ValidateFields(Control parent)
        {
            foreach (Control child in parent.Controls)
            {
                var field = child as AntdUI.Input;
                if (field != null && !field.ReadOnly) throw new Exception("Real input is forbidden");
                ValidateFields(child);
            }
        }
        internal void ExerciseNext()
        {
            string target = Current.Next;
            if (target == null) return;
            foreach (Control control in actions.Controls)
                if ((string)control.Tag == target)
                {
                    // Exercise the form's actual Enter/AcceptButton path without global SendKeys.
                    if (!ProcessDialogKey(Keys.Enter)) throw new Exception("Keyboard navigation failed");
                    return;
                }
            throw new Exception("Missing navigation action");
        }
        protected override void Dispose(bool disposing)
        {
            if (disposing && !fontsDisposed)
            { fontsDisposed = true; regular.Dispose(); bold.Dispose(); heading.Dispose(); version.Font.Dispose(); }
            base.Dispose(disposing);
        }
    }

    internal static class Program
    {
        [STAThread]
        static int Main(string[] args)
        {
            Application.EnableVisualStyles();
            Application.SetCompatibleTextRenderingDefault(false);
            if (args.Length == 1 && args[0] == "--self-test") return SelfTest(null);
            if (args.Length == 2 && args[0] == "--render") return SelfTest(args[1]);
            if (args.Length != 0) return 2;
            Application.Run(new PreviewForm());
            return 0;
        }
        static int SelfTest(string destination)
        {
            // Export only to a new, explicitly requested directory. No installed-state access.
            if (destination != null)
            {
                if (Directory.Exists(destination) || File.Exists(destination)) throw new IOException("Preserve existing preview exports");
                Directory.CreateDirectory(destination);
            }
            int cases = 0;
            using (var form = new PreviewForm())
            {
                form.ShowInTaskbar = false;
                form.Show();
                foreach (Size size in new[] { new Size(940, 790), new Size(780, 560) })
                {
                    form.ClientSize = size;
                    for (int theme = 0; theme < 2; theme++)
                    {
                        for (int i = 0; i < Catalog.Scenes.Length; i++)
                        {
                            form.SelectScene(i, theme);
                            Application.DoEvents();
                            form.ValidateView();
                            if (destination != null)
                            {
                                using (var bitmap = new Bitmap(form.Width, form.Height))
                                {
                                    form.DrawToBitmap(bitmap, form.ClientRectangleForExport());
                                    bitmap.Save(Path.Combine(destination, Catalog.Scenes[i].Id + "-" + theme + "-" + size.Width + ".png"), ImageFormat.Png);
                                }
                            }
                            if (form.Current.Next != null)
                            {
                                string next = form.Current.Next;
                                form.ExerciseNext();
                                if (form.Current.Id != next) throw new Exception("Navigation failed");
                            }
                            cases++;
                        }
                    }
                }
                form.Close();
            }
            Console.WriteLine("{\"preview_only\":true,\"scenes\":" + Catalog.Scenes.Length + ",\"themes\":2,\"sizes\":2,\"cases\":" + cases + ",\"network_or_installation\":false}");
            return 0;
        }
        static Rectangle ClientRectangleForExport(this Form form) { return new Rectangle(0, 0, form.Width, form.Height); }
    }
}
