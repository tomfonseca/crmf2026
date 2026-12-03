// Direct native v4 window. Backend is supplied only by the admitted worker;
// this host has no process launcher, simulation, elevation or fallback backend.
using System;
using System.ComponentModel;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Shell;
using CRMF.SetupUI.Journey;
using Ui = Wpf.Ui.Controls;

namespace CRMF.Installer
{
    public sealed class JourneyWindow : Ui.FluentWindow
    {
        readonly JourneyView view;
        readonly JourneyController controller;
        bool allowedClose, prompting;
        public JourneyController Controller { get { return controller; } }
        public JourneyWindow(IJourneyBackend admittedBackend) {
            Title="Instalação do agente CRM Farma";WindowStartupLocation=WindowStartupLocation.CenterScreen;
            WindowBackdropType=Ui.WindowBackdropType.None;ExtendsContentIntoTitleBar=true;WindowStyle=WindowStyle.None;
            ResizeMode=ResizeMode.NoResize;BorderThickness=new Thickness(0);Width=760;Height=600;
            MinWidth=Math.Min(760,Math.Max(320,SystemParameters.WorkArea.Width-32));MinHeight=Math.Min(500,Math.Max(300,SystemParameters.WorkArea.Height-32));
            Width=MinWidth;Height=Math.Min(600,SystemParameters.WorkArea.Height-32);
            view=new JourneyView(true,true);Content=view;controller=new JourneyController(view,admittedBackend);
            controller.Changed+=delegate { Fit(); };
            view.ActionRequested+=async delegate(object sender,JourneyActionEventArgs e) { if(e.ActionId=="interrupt") await RequestCloseAsync(); };
            Loaded+=async delegate { await controller.InitializeAsync();Fit(); };
            Closing+=ClosingWindow;Closed+=delegate { view.ClearDraft(); };
            Fit();
        }
        protected override void SetWindowChrome() {
            base.SetWindowChrome();
            WindowChrome.SetWindowChrome(this,new WindowChrome { CaptionHeight=36,CornerRadius=new CornerRadius(8),GlassFrameThickness=new Thickness(0),ResizeBorderThickness=new Thickness(0),UseAeroCaptionButtons=false });
        }
        void Fit() { view.Width=Double.NaN;view.Height=Double.NaN; }
        async void ClosingWindow(object sender,CancelEventArgs e) {
            if(allowedClose) return;e.Cancel=true;
            if(controller.CanClose&&!prompting) await RequestCloseAsync();
        }
        async Task RequestCloseAsync() {
            if(prompting||!controller.CanClose) return;
            var state=controller.State;
            if(state!=null&&state.Phase==JourneyPhase.Complete) { allowedClose=true;Close();return; }
            bool beforeEffects=state==null||state.Phase==JourneyPhase.Requirements||state.Phase==JourneyPhase.Code||state.Phase==JourneyPhase.Destination;
            // An uncertain outcome cannot be converted to "paused successfully".
            // Closing preserves durable original state; no cleanup/control retry.
            if(controller.OutcomeUncertain||state!=null&&(state.Phase==JourneyPhase.Uncertain||state.Phase==JourneyPhase.Interrupted)) { allowedClose=true;Close();return; }
            prompting=true;
            try {
                var scene=new JourneyScreen("pause-confirm","Interromper",0,"Interromper a instalação?","",320,true);
                scene.Blocks.Add(new ParagraphBlock("O progresso confirmado será preservado. O guardião deste instalador permanecerá ativo; para retomar, abra este mesmo instalador. Nenhuma operação incerta será repetida.",false));
                scene.Actions.Add(new ScreenAction("continue","Continuar instalando",true,true));scene.Actions.Add(new ScreenAction("pause","Interromper instalação"));
                var dialog=new PauseWindow(this,scene);
                if(dialog.ShowDialog()!=true) return;
                if(beforeEffects) { allowedClose=true;Close();return; }
                await controller.ExecuteAsync(JourneyOperation.Pause);
                if(controller.State!=null&&controller.State.Phase==JourneyPhase.Interrupted) { allowedClose=true;Close(); }
            } finally { prompting=false; }
        }
        sealed class PauseWindow : Ui.FluentWindow
        {
            internal PauseWindow(Window owner,JourneyScreen scene) {
                Owner=owner;Title=scene.Title;WindowStartupLocation=WindowStartupLocation.CenterOwner;WindowStyle=WindowStyle.None;ResizeMode=ResizeMode.NoResize;ShowInTaskbar=false;
                WindowBackdropType=Ui.WindowBackdropType.None;ExtendsContentIntoTitleBar=true;Width=520;Height=scene.PreferredHeight;
                var content=new JourneyView();content.Bind(scene,false);content.Width=Double.NaN;content.Height=Double.NaN;Content=content;
                content.ActionRequested+=delegate(object sender,JourneyActionEventArgs e) { DialogResult=e.ActionId=="pause"; };
            }
        }
    }
}
