// Isolated, asInvoker visual application. No bootstrap, MSI, agent, updater or native adapters.
using System;
using System.IO;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Media.Effects;
using System.Windows.Media.Imaging;
using System.Windows.Shell;
using System.Windows.Threading;
using CRMF.SetupUI.Journey;
using Wpf.Ui.Appearance;
using Wpf.Ui.Markup;
using Ui = Wpf.Ui.Controls;

namespace CRMF.JourneyPreview
{
    // This IS the application window: no gallery, desktop canvas, selector or
    // scaled window nested inside another window. Only synthetic state changes.
    internal sealed class PreviewWindow : Ui.FluentWindow
    {
        readonly Grid root = new Grid();
        readonly JourneyView view = new JourneyView(true);
        readonly DispatcherTimer simulation = new DispatcherTimer();
        readonly bool renderOnly;
        int current = 1, pendingTarget, resumeScene = 22;
        bool allowClose, prompting, resumeAfterReconciliation, interruptedByUser;
        internal FrameworkElement Client { get { return root; } }
        internal PreviewWindow(bool renderOnly = false)
        {
            this.renderOnly = renderOnly;
            Title = "Instalação do agente CRM Farma · PRÉVIA";
            WindowStartupLocation = WindowStartupLocation.CenterScreen;
            WindowBackdropType = Ui.WindowBackdropType.None;
            ExtendsContentIntoTitleBar = true; WindowStyle = WindowStyle.None;
            ResizeMode = ResizeMode.NoResize; BorderThickness = new Thickness(0);
            MinWidth = Math.Min(760,Math.Max(320,SystemParameters.WorkArea.Width-32));
            MinHeight = Math.Min(500,Math.Max(300,SystemParameters.WorkArea.Height-32));
            Width = MinWidth; Content = root; root.Children.Add(view);
            view.ActionRequested += Action;
            simulation.Interval = TimeSpan.FromMilliseconds(1400);
            simulation.Tick += delegate { int target = pendingTarget; StopSimulation(); if(target!=0) ShowScene(target); };
            Closing += delegate(object sender,System.ComponentModel.CancelEventArgs e) {
                if(allowClose || this.renderOnly || current>=33) { StopSimulation(); return; }
                e.Cancel = true;
                if(!prompting) Dispatcher.BeginInvoke(new System.Action(AskInterrupt));
            };
            Closed += delegate { StopSimulation(); view.ClearDraft(); };
            ShowScene(1);
        }
        protected override void SetWindowChrome()
        {
            // FluentWindow reapplies chrome at SourceInitialized and on later
            // property changes. Setting it only in our constructor was lost:
            // CaptionHeight became zero and WM_NCHITTEST returned HTCLIENT.
            base.SetWindowChrome();
            WindowChrome.SetWindowChrome(this,new WindowChrome { CaptionHeight=36, CornerRadius=new CornerRadius(8), GlassFrameThickness=new Thickness(0), ResizeBorderThickness=new Thickness(0), UseAeroCaptionButtons=false });
        }
        void StopSimulation() { simulation.Stop(); pendingTarget = 0; }
        void Schedule(int target) { if(renderOnly) return; pendingTarget = target; simulation.Start(); }
        internal void ShowScene(int number)
        {
            if(number<1 || number>39) throw new ArgumentOutOfRangeException("number");
            StopSimulation(); current = number;
            var scene = interruptedByUser && (number==34 || number==37 || number==38) ? InterruptedScreen(number) : PreviewScenes.All[number-1];
            view.Bind(scene,true);
            // The shared view has fixed dimensions for reference PNG export.
            // The actual application fills the native window without scaling.
            view.Width = Double.NaN; view.Height = Double.NaN;
            view.HorizontalAlignment = HorizontalAlignment.Stretch; view.VerticalAlignment = VerticalAlignment.Stretch;
            var work = SystemParameters.WorkArea;
            if(WindowState==WindowState.Normal)
            {
                double oldHeight = ActualHeight;
                Height = Math.Max(MinHeight,Math.Min(scene.PreferredHeight,work.Height-32));
                if(!renderOnly && IsLoaded && oldHeight>0) Top = Math.Max(work.Top+8,Math.Min(Top+(oldHeight-Height)/2,work.Bottom-Height-8));
            }
            // Simulated in-memory progression, never a service/network/ERP task.
            switch(number)
            {
                case 9: Schedule(11); break;
                case 12: Schedule(14); break;
                case 15: Schedule(18); break;
                case 19: Schedule(20); break;
                case 23: Schedule(26); break;
                case 28: Schedule(29); break;
                case 31: Schedule(33); break;
                case 35: Schedule(37); break;
                case 38:
                    int target = resumeAfterReconciliation ? resumeScene : 22;
                    resumeAfterReconciliation = false; Schedule(target); break;
            }
        }
        JourneyScreen InterruptedScreen(int number)
        {
            var previous = PreviewScenes.All[resumeScene-1]; bool paused = number==34, checking = number==38;
            var screen = new JourneyScreen("demo-interrupted-"+number,"Progresso fictício",previous.Step,paused ? "Instalação interrompida" : "Instalação anterior encontrada",paused ? "O progresso foi salvo. Nada foi apagado." : "Retomar de onde parou, em vez de iniciar outra instalação.",690);
            screen.Blocks.Add(new NoticeBlock(checking ? "Conferindo o progresso fictício antes de retomar..." : "A instalação foi interrompida por você. Nenhuma etapa seguinte avançou.",NoticeTone.Information));
            var rows = new DisplayRow[JourneyView.Steps.Length];
            for(int i=0;i<rows.Length;i++) rows[i]=new DisplayRow(JourneyView.Steps[i],i<previous.Step ? "Concluída nesta demonstração" : i==previous.Step ? "Interrompida por você" : "Não iniciada",i<previous.Step ? RowState.Success : i==previous.Step ? RowState.Warning : RowState.Pending);
            screen.Blocks.Add(new RowsBlock("Progresso da instalação",rows));
            screen.Blocks.Add(new ParagraphBlock("Esta prévia mantém o progresso somente enquanto a janela permanece aberta. Nenhuma operação real foi executada."));
            screen.Actions.Add(new ScreenAction(paused ? "scene:37" : "scene:22",checking ? "Conferindo..." : "Retomar instalação",!checking,true));
            screen.Actions.Add(new ScreenAction("close","Fechar")); return screen;
        }
        void Action(object sender,JourneyActionEventArgs e)
        {
            if(prompting) return;
            if(e.ActionId=="interrupt") { if(current>=33) Close(); else AskInterrupt(); return; }
            if(e.ActionId=="finish" || e.ActionId=="close") { Close(); return; }
            if(e.ActionId.StartsWith("scene:",StringComparison.Ordinal))
            {
                int target = Int32.Parse(e.ActionId.Substring(6));
                if(current==5 && target==11) target=9;
                else if(target==26 && (current==22 || current>=24 && current<=27)) target=23;
                else if(current==37 && target==22) target=38;
                ShowScene(target); return;
            }
            MessageBox.Show(this,"Ação ilustrativa nesta prévia. Nenhum arquivo ou registro real foi acessado ou copiado.","CRMF · prévia visual");
        }
        void AskInterrupt()
        {
            if(prompting) return;
            prompting = true; int original = current, scheduled = pendingTarget;
            StopSimulation();
            bool beforeChanges = current<=11;
            JourneyScreen confirmation = PreviewScenes.All[39];
            if(beforeChanges)
            {
                confirmation = new JourneyScreen("cancel-before","Cancelar",0,"Cancelar a instalação?","",230,true);
                confirmation.Blocks.Add(new ParagraphBlock("Nenhuma alteração foi feita nesta máquina. Você pode fechar o assistente ou continuar a instalação.",false));
                confirmation.Actions.Add(new ScreenAction("continue","Continuar instalando",true,true));
                confirmation.Actions.Add(new ScreenAction("confirm-stop","Cancelar instalação"));
            }
            var shade = new Border { Background = new SolidColorBrush(Color.FromArgb(100,0,0,0)) };
            root.Children.Add(shade);
            bool confirmed = false;
            try
            {
                var dialog = new ConfirmationWindow(this,confirmation);
                confirmed = dialog.ShowDialog()==true;
            }
            finally { root.Children.Remove(shade); prompting = false; }
            if(!confirmed) { if(scheduled!=0) Schedule(scheduled); return; }
            if(beforeChanges) { allowClose = true; Close(); return; }
            resumeScene = original; resumeAfterReconciliation = true; interruptedByUser = true;
            ShowScene(34);
        }
    }
    internal sealed class ConfirmationWindow : Ui.FluentWindow
    {
        internal ConfirmationWindow(Window owner,JourneyScreen scene)
        {
            Owner=owner; Title=scene.Title+" · PRÉVIA"; WindowStartupLocation=WindowStartupLocation.CenterOwner;
            WindowStyle=WindowStyle.None; ResizeMode=ResizeMode.NoResize; ShowInTaskbar=false;
            WindowBackdropType=Ui.WindowBackdropType.None; ExtendsContentIntoTitleBar=true;
            Width=Math.Min(520,SystemParameters.WorkArea.Width-40); Height=scene.PreferredHeight;
            var view=new JourneyView(); view.Bind(scene,true); view.Width=Double.NaN; view.Height=Double.NaN; Content=view;
            view.ActionRequested+=delegate(object sender,JourneyActionEventArgs e) { DialogResult=e.ActionId!="continue"; };
            PreviewKeyDown+=delegate(object sender,KeyEventArgs e) { if(e.Key==Key.Escape) { e.Handled=true; DialogResult=false; } };
        }
    }
    // Optional technical reference export ONLY. Never used as the live content.
    internal static class ReferenceRenderer
    {
        internal static Canvas BuildCanvas(int index)
        {
            var scene = PreviewScenes.All[index]; double height = Math.Max(1000,scene.PreferredHeight+80);
            var canvas = new Canvas { Width = 1440, Height = height, Background = new SolidColorBrush(Color.FromRgb(45,74,107)) };
            if(scene.Dialog)
            {
                var behind=MakeView(PreviewScenes.All[21]); canvas.Children.Add(behind); Canvas.SetLeft(behind,340); Canvas.SetTop(behind,200);
                canvas.Children.Add(new System.Windows.Shapes.Rectangle { Width=1440, Height=height, Fill=new SolidColorBrush(Color.FromArgb(115,0,0,0)) });
            }
            var view=MakeView(scene); canvas.Children.Add(view); Canvas.SetLeft(view,(1440-view.Width)/2); Canvas.SetTop(view,scene.Dialog ? 120 : (height-view.Height)/2); return canvas;
        }
        static JourneyView MakeView(JourneyScreen scene)
        {
            var view=new JourneyView(); view.Bind(scene,true);
            view.Effect=new DropShadowEffect { Color=Colors.Black, BlurRadius=55, Opacity=0.23, ShadowDepth=16 }; return view;
        }
    }
    internal static class Program
    {
        [STAThread] static int Main(string[] args)
        {
            try
            {
                var app=new Application { ShutdownMode=ShutdownMode.OnExplicitShutdown };
                app.Resources.MergedDictionaries.Add(new ThemesDictionary { Theme=ApplicationTheme.Light }); app.Resources.MergedDictionaries.Add(new ControlsDictionary());
                ApplicationThemeManager.Apply(SystemParameters.HighContrast ? ApplicationTheme.HighContrast : ApplicationTheme.Light,Ui.WindowBackdropType.None,false);
                if(args.Length==2 && args[0]=="--render") { Render(args[1]); return 0; }
                if(args.Length==2 && args[0]=="--render-window") { RenderApplication(args[1]); return 0; }
                if(args.Length!=0) return 2;
                app.ShutdownMode=ShutdownMode.OnMainWindowClose; app.Run(new PreviewWindow()); return 0;
            }
            catch { return 1; }
        }
        static void Save(FrameworkElement visual,string path)
        {
            visual.UpdateLayout(); visual.Dispatcher.Invoke(DispatcherPriority.Render,new System.Action(delegate { }));
            var bitmap=new RenderTargetBitmap((int)Math.Ceiling(visual.ActualWidth),(int)Math.Ceiling(visual.ActualHeight),96,96,PixelFormats.Pbgra32); bitmap.Render(visual);
            var encoder=new PngBitmapEncoder(); encoder.Frames.Add(BitmapFrame.Create(bitmap));
            using(var file=new FileStream(path,FileMode.CreateNew,FileAccess.Write,FileShare.None)) encoder.Save(file);
        }
        static void RenderApplication(string destination)
        {
            if(Directory.Exists(destination) || File.Exists(destination)) throw new IOException("New output required"); Directory.CreateDirectory(destination);
            var window=new PreviewWindow(true) { WindowStartupLocation=WindowStartupLocation.Manual, Left=-20000, Top=-20000, ShowInTaskbar=false, ShowActivated=false };
            window.Show();
            foreach(int number in new[] { 1,5,11,14,18,20,22,26,29,33,34,37 })
            {
                window.ShowScene(number); window.UpdateLayout();
                Save(window.Client,Path.Combine(destination,PreviewScenes.Files[number-1]+".png"));
            }
            window.Close();
        }
        static void Render(string destination)
        {
            if(Directory.Exists(destination) || File.Exists(destination)) throw new IOException("New output required"); Directory.CreateDirectory(destination);
            for(int i=0;i<PreviewScenes.All.Length;i++)
            {
                Canvas canvas=ReferenceRenderer.BuildCanvas(i);
                var window=new Window { Content=canvas, Width=canvas.Width, Height=canvas.Height, WindowStyle=WindowStyle.None, ResizeMode=ResizeMode.NoResize, ShowInTaskbar=false, ShowActivated=false, Left=-20000, Top=-20000 };
                window.Show(); canvas.Measure(new Size(canvas.Width,canvas.Height)); canvas.Arrange(new Rect(0,0,canvas.Width,canvas.Height));
                Save(canvas,Path.Combine(destination,PreviewScenes.Files[i]+".png")); window.Close();
            }
        }
    }
}
