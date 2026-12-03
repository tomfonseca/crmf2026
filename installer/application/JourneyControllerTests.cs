// Explicit fixture entrypoint only. Synthetic secrets, fake backend, offscreen
// windows. No native installer/SCM/ERP/central/DPAPI adapter is linked here.
using System;
using System.Collections.Generic;
using System.Reflection;
using System.Security;
using System.Threading;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Automation;
using System.Windows.Controls;
using System.Windows.Media;
using System.Windows.Threading;
using CRMF.SetupUI.Journey;
using Wpf.Ui.Appearance;
using Wpf.Ui.Markup;
using Ui=Wpf.Ui.Controls;

namespace CRMF.Installer
{
    static class JourneyControllerTests
    {
        static readonly Guid Device=Guid.Parse("11111111-1111-4111-8111-111111111111"),Tenant=Guid.Parse("22222222-2222-4222-8222-222222222222"),Store=Guid.Parse("33333333-3333-4333-8333-333333333333");
        sealed class Backend : IJourneyBackend {
            internal int Calls;internal Func<JourneyOperation,Task<JourneySnapshot>> Next;
            public Task<JourneySnapshot> ExecuteAsync(JourneyOperation operation,DatabaseFields fields,SecureString secret) { Calls++;if(secret!=null&&secret.Length==0) throw new Exception("empty protected input");return Next(operation); }
        }
        static JourneySnapshot Snapshot(JourneyPhase phase,JourneyOperation next,bool bound=true,bool account=false,bool complete=false,bool quiescent=true) {
            return new JourneySnapshot(phase,next,bound?Device:Guid.Empty,bound?Tenant:Guid.Empty,bound?Store:Guid.Empty,bound?4:0,"Rede sintética","Loja sintética",complete,complete,account,complete,quiescent);
        }
        static T Find<T>(DependencyObject root,string name=null) where T:DependencyObject {
            T self=root as T;if(self!=null&&(name==null||AutomationProperties.GetName(root)==name)) return self;
            for(int i=0;i<VisualTreeHelper.GetChildrenCount(root);i++) { var found=Find<T>(VisualTreeHelper.GetChild(root,i),name);if(found!=null) return found; }return null;
        }
        static void Assert(bool value,string message) { if(!value) throw new Exception(message); }
        static void Layout(JourneyView view) { view.Measure(new Size(760,600));view.Arrange(new Rect(0,0,760,600));view.UpdateLayout(); }
        static void Wait(Task task) {
            DateTime end=DateTime.UtcNow.AddSeconds(20);
            while(!task.IsCompleted) { if(DateTime.UtcNow>end) throw new Exception("fixture task deadline");var frame=new DispatcherFrame();Dispatcher.CurrentDispatcher.BeginInvoke(DispatcherPriority.Background,new Action(delegate { frame.Continue=false; }));Dispatcher.PushFrame(frame);Thread.Sleep(1); }
            task.GetAwaiter().GetResult();
        }
        static void SecretInputIsSeparate() {
            var view=new JourneyView(true,true);var screen=new JourneyScreen("live-code","Código",1,"Código","");screen.Blocks.Add(new CodeBlock("NEVER-COPY-THIS"));view.Bind(screen,false);Layout(view);
            var code=Find<Ui.TextBox>(view,"Código de pareamento");Assert(code!=null&&code.Text=="","display fixture entered live secret control");code.Text="ABCD2345";
            using(var copy=view.CopyPairCode()) Assert(copy.Length==8,"protected pairing input unavailable");
            var draft=(Dictionary<string,string>)typeof(JourneyView).GetField("draft",BindingFlags.Instance|BindingFlags.NonPublic).GetValue(view);
            Assert(!draft.ContainsKey("Código de pareamento"),"pairing code entered public draft");
            screen=new JourneyScreen("live-db","Banco",6,"Banco","");screen.Blocks.Add(new DatabaseBlock("127.0.0.1","3306","gerente","4","fixture_reader"));view.Bind(screen,false);Layout(view);
            var password=Find<System.Windows.Controls.PasswordBox>(view,"Senha");Assert(password!=null&&password.SecurePassword.Length==0,"live password initialized from demonstration");password.Password="synthetic-password";
            using(var copy=view.CopyDatabasePassword()) Assert(copy.Length==18,"native secure password unavailable");
            Assert(!draft.ContainsKey("Senha"),"password entered public draft");
            Assert(Find<Ui.TextBox>(view,"Loja/filial no ERP").IsReadOnly,"central store editable");
            Assert(view.PublicField("Servidor")=="127.0.0.1","initial public fields missing");
            bool rejected=false;try { view.PublicField("Senha"); } catch(ArgumentException) { rejected=true; }Assert(rejected,"secret exposed through public fields");
            view.ClearDraft();using(var empty=password.SecurePassword) Assert(empty.Length==0,"secret not cleared");Assert(code.Text=="","pairing control not cleared");
        }
        static void ImmutableDestinationAndUncertainty() {
            var view=new JourneyView(true,true);var backend=new Backend();backend.Next=op=>Task.FromResult(Snapshot(JourneyPhase.Code,JourneyOperation.Prevalidate,false));var controller=new JourneyController(view,backend);Wait(controller.InitializeAsync());Layout(view);
            Find<Ui.TextBox>(view,"Código de pareamento").Text="ABCD2345";backend.Next=op=>Task.FromResult(Snapshot(JourneyPhase.Destination,JourneyOperation.ConfirmDestination));Wait(controller.ExecuteAsync(JourneyOperation.Prevalidate));
            backend.Next=op=>Task.FromResult(new JourneySnapshot(JourneyPhase.Identities,JourneyOperation.PrepareIdentities,Guid.NewGuid(),Tenant,Store,4,"Rede sintética","Loja sintética",originalActorQuiescent:true));
            Wait(controller.ExecuteAsync(JourneyOperation.ConfirmDestination));Assert(controller.OutcomeUncertain&&!controller.CanClose&&controller.State.Device==Device,"changed binding accepted or released old actor");
            int calls=backend.Calls;Wait(controller.ExecuteAsync(JourneyOperation.InstallUpdater));Assert(backend.Calls==calls,"uncertainty allowed another write");
            backend.Next=op=>Task.FromResult(Snapshot(JourneyPhase.Uncertain,JourneyOperation.Inspect));Wait(controller.ExecuteAsync(JourneyOperation.Inspect));Assert(controller.CanClose,"independent quiescence not recognized");view.ClearDraft();
        }
        static void OneExplicitActionNoTimerOrConcurrentDispatch() {
            var view=new JourneyView(true,true);var backend=new Backend();backend.Next=op=>Task.FromResult(Snapshot(JourneyPhase.Receipt,JourneyOperation.ObserveUpdater));var controller=new JourneyController(view,backend);Wait(controller.InitializeAsync());
            var completion=new TaskCompletionSource<JourneySnapshot>();backend.Next=op=>completion.Task;int start=backend.Calls;
            Task original=controller.ExecuteAsync(JourneyOperation.ObserveUpdater);Assert(controller.Busy&&!controller.CanClose&&!view.IsEnabled,"active actor did not lock actions");
            Wait(controller.ExecuteAsync(JourneyOperation.ObserveUpdater));Assert(backend.Calls==start+1,"concurrent dispatch occurred");
            completion.SetResult(Snapshot(JourneyPhase.Database,JourneyOperation.ProtectAgent));Wait(original);Assert(!controller.Busy&&controller.CanClose&&view.IsEnabled,"known completion did not unlock UI");Assert(backend.Calls==start+1,"next effect automatically dispatched");view.ClearDraft();
        }
        static void CompletionRequiresAllPositiveFacts() {
            var view=new JourneyView(true,true);var backend=new Backend();backend.Next=op=>Task.FromResult(Snapshot(JourneyPhase.Readiness,JourneyOperation.Verify));var controller=new JourneyController(view,backend);Wait(controller.InitializeAsync());
            backend.Next=op=>Task.FromResult(Snapshot(JourneyPhase.Complete,JourneyOperation.Inspect,true,false,true));Wait(controller.ExecuteAsync(JourneyOperation.Verify));Assert(controller.OutcomeUncertain,"SCM/admin-only facts became actual-account readiness");
            Assert(!(view.Screen.Blocks[0] is SuccessBlock),"success displayed without real-account fact");
            backend.Next=op=>Task.FromResult(Snapshot(JourneyPhase.Complete,JourneyOperation.Inspect,true,true,true));Wait(controller.ExecuteAsync(JourneyOperation.Inspect));Assert(!controller.OutcomeUncertain&&controller.CanClose&&view.Screen.Blocks[0] is SuccessBlock,"complete positive fixture rejected");view.ClearDraft();
        }
        [STAThread] static int Main() {
            try {
                var app=new Application();app.Resources.MergedDictionaries.Add(new ThemesDictionary { Theme=ApplicationTheme.Light });app.Resources.MergedDictionaries.Add(new ControlsDictionary());SynchronizationContext.SetSynchronizationContext(new DispatcherSynchronizationContext(Dispatcher.CurrentDispatcher));
                foreach(Action test in new Action[]{SecretInputIsSeparate,ImmutableDestinationAndUncertainty,OneExplicitActionNoTimerOrConcurrentDispatch,CompletionRequiresAllPositiveFacts}) { test();Console.WriteLine("PASS "+test.Method.Name); }
                app.Shutdown();return 0;
            } catch(Exception e) { Console.WriteLine("FAIL "+e.GetType().Name);return 1; }
        }
    }
}
