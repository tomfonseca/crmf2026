// Approved journey controller. No timers, simulated success, native commands or
// serialized secrets. Durable facts and effect fences belong to the backend.
using System;
using System.Security;
using System.Threading.Tasks;
using CRMF.SetupUI.Journey;

namespace CRMF.Installer
{
    public enum JourneyPhase { Requirements, Code, Destination, Identities, Updater, Receipt, Database, Agent, Readiness, Complete, Interrupted, Uncertain }
    public enum JourneyOperation { Inspect, Prevalidate, ConfirmDestination, PrepareIdentities, InstallUpdater, Pair, StartUpdater, ObserveUpdater, TestDatabase, ProtectAgent, RegisterAgent, StartAgent, Verify, Pause, Resume }
    public sealed class DatabaseFields
    {
        public readonly string Server, Port, Database, User;
        public DatabaseFields(string server,string port,string database,string user) { Server=server;Port=port;Database=database;User=user; }
        public override string ToString() { return "[public database fields]"; }
    }
    // Trusted backend data, never authority received from editable UI fields.
    // A native adapter must validate wire version/IDs/fields before constructing.
    public sealed class JourneySnapshot
    {
        public readonly JourneyPhase Phase;
        public readonly JourneyOperation Next;
        public readonly Guid Device, Tenant, Store;
        public readonly int SourceStore;
        public readonly string TenantLabel, StoreLabel;
        public readonly bool UpdaterReceipt, DatabaseReachable, ActualAccountVerified, AgentPresenceConfirmed, OriginalActorQuiescent;
        public JourneySnapshot(JourneyPhase phase,JourneyOperation next,Guid device,Guid tenant,Guid store,int sourceStore,string tenantLabel,string storeLabel,bool updaterReceipt=false,bool databaseReachable=false,bool actualAccountVerified=false,bool agentPresenceConfirmed=false,bool originalActorQuiescent=false)
        { Phase=phase;Next=next;Device=device;Tenant=tenant;Store=store;SourceStore=sourceStore;TenantLabel=tenantLabel;StoreLabel=storeLabel;UpdaterReceipt=updaterReceipt;DatabaseReachable=databaseReachable;ActualAccountVerified=actualAccountVerified;AgentPresenceConfirmed=agentPresenceConfirmed;OriginalActorQuiescent=originalActorQuiescent; }
        internal bool Valid() {
            if(!Enum.IsDefined(typeof(JourneyPhase),Phase)||!Enum.IsDefined(typeof(JourneyOperation),Next)) return false;
            bool bound=Device!=Guid.Empty&&Tenant!=Guid.Empty&&Store!=Guid.Empty&&SourceStore>0;
            bool empty=Device==Guid.Empty&&Tenant==Guid.Empty&&Store==Guid.Empty&&SourceStore==0;
            if(!bound&&!empty || !bound&&Phase!=JourneyPhase.Requirements&&Phase!=JourneyPhase.Code&&Phase!=JourneyPhase.Uncertain) return false;
            if(TenantLabel==null||StoreLabel==null||TenantLabel.Length>160||StoreLabel.Length>160) return false;
            if(Phase==JourneyPhase.Complete&&(!UpdaterReceipt||!DatabaseReachable||!ActualAccountVerified||!AgentPresenceConfirmed||!OriginalActorQuiescent||Next!=JourneyOperation.Inspect)) return false;
            switch(Phase) {
                case JourneyPhase.Requirements:return Next==JourneyOperation.Inspect;
                case JourneyPhase.Code:return Next==JourneyOperation.Prevalidate;
                case JourneyPhase.Destination:return Next==JourneyOperation.ConfirmDestination;
                case JourneyPhase.Identities:return Next==JourneyOperation.PrepareIdentities;
                case JourneyPhase.Updater:return Next==JourneyOperation.InstallUpdater||Next==JourneyOperation.Pair||Next==JourneyOperation.StartUpdater;
                case JourneyPhase.Receipt:return Next==JourneyOperation.ObserveUpdater;
                case JourneyPhase.Database:return Next==JourneyOperation.ProtectAgent;
                case JourneyPhase.Agent:return Next==JourneyOperation.RegisterAgent||Next==JourneyOperation.StartAgent;
                case JourneyPhase.Readiness:return Next==JourneyOperation.Verify;
                case JourneyPhase.Complete:return Next==JourneyOperation.Inspect;
                case JourneyPhase.Interrupted:return Next==JourneyOperation.Inspect||Next==JourneyOperation.Resume;
                case JourneyPhase.Uncertain:return Next==JourneyOperation.Inspect;
            }
            return false;
        }
    }
    public interface IJourneyBackend
    {
        // Called once per explicit user action. Inspect must be observational;
        // Resume reconciles ORIGINAL intents and never grants automatic replay.
        // No arbitrary command, password/code string, file selector or rollback.
        Task<JourneySnapshot> ExecuteAsync(JourneyOperation operation,DatabaseFields fields,SecureString secret);
    }
    public sealed class JourneyController
    {
        readonly IJourneyBackend backend;
        readonly JourneyView view;
        JourneySnapshot state;
        bool busy, uncertain, canRelease=true;
        public bool Busy { get { return busy; } }
        public bool CanClose { get { return !busy&&canRelease; } }
        public bool OutcomeUncertain { get { return uncertain; } }
        public JourneySnapshot State { get { return state; } }
        public event EventHandler Changed;
        public JourneyController(JourneyView view,IJourneyBackend backend) {
            if(view==null||backend==null) throw new ArgumentNullException();this.view=view;this.backend=backend;
            view.ActionRequested+=Action; Show();
        }
        public Task InitializeAsync() { return ExecuteAsync(JourneyOperation.Inspect); }
        async void Action(object sender,JourneyActionEventArgs args) {
            if(args.ActionId=="continue") { if(state!=null) await ExecuteAsync(state.Next);return; }
            if(args.ActionId=="inspect") { await ExecuteAsync(JourneyOperation.Inspect);return; }
            if(args.ActionId=="test-database") { await ExecuteAsync(JourneyOperation.TestDatabase);return; }
            if(args.ActionId=="resume") { await ExecuteAsync(JourneyOperation.Resume);return; }
            // Window close/pause are routed through the host's confirmation UI.
        }
        bool Allowed(JourneyOperation operation) {
            if(busy) return false;
            if(operation==JourneyOperation.Inspect) return true;
            if(state==null||uncertain||!canRelease||state.Phase==JourneyPhase.Complete) return false;
            if(operation==JourneyOperation.TestDatabase) return state.Phase==JourneyPhase.Database;
            if(operation==JourneyOperation.Pause) return state.Phase!=JourneyPhase.Requirements&&state.Phase!=JourneyPhase.Code&&state.Phase!=JourneyPhase.Destination;
            return operation==state.Next;
        }
        // UI-thread-only serialization; no forced child cancellation. A close or
        // exception cannot be converted into a second write on the old intent.
        public async Task ExecuteAsync(JourneyOperation operation) {
            view.Dispatcher.VerifyAccess(); if(!Allowed(operation)) return;
            SecureString secret=null;DatabaseFields fields=null;
            try {
                if(operation==JourneyOperation.Prevalidate||operation==JourneyOperation.Pair) secret=view.CopyPairCode();
                if(operation==JourneyOperation.TestDatabase||operation==JourneyOperation.ProtectAgent) {
                    secret=view.CopyDatabasePassword();fields=new DatabaseFields(view.PublicField("Servidor"),view.PublicField("Porta"),view.PublicField("Banco"),view.PublicField("Usuário"));
                }
            } catch { if(secret!=null) secret.Dispose();return; }
            busy=true;canRelease=false;Show();Notify();
            try {
                JourneySnapshot next=await backend.ExecuteAsync(operation,fields,secret);
                if(next==null||!next.Valid()) throw new InvalidOperationException("Installation facts unconfirmed");
                if(state!=null&&state.Device!=Guid.Empty&&(next.Device!=state.Device||next.Tenant!=state.Tenant||next.Store!=state.Store||next.SourceStore!=state.SourceStore)) throw new InvalidOperationException("Destination changed");
                state=next;uncertain=next.Phase==JourneyPhase.Uncertain||!next.OriginalActorQuiescent;canRelease=next.OriginalActorQuiescent;
                if(operation==JourneyOperation.Pair) view.ClearPairCode();
                if(operation==JourneyOperation.ProtectAgent) view.ClearDatabasePassword();
            } catch {
                // Do not display/store arbitrary child output or exception data.
                // Preserve the last immutable binding; only inspection is enabled.
                uncertain=true;
                if(operation==JourneyOperation.Pair) view.ClearPairCode();
                if(operation==JourneyOperation.TestDatabase||operation==JourneyOperation.ProtectAgent) view.ClearDatabasePassword();
            } finally { if(secret!=null) secret.Dispose();busy=false;Show();Notify(); }
        }
        void Notify() { var handler=Changed;if(handler!=null) handler(this,EventArgs.Empty); }
        void Show() {
            var phase=uncertain?JourneyPhase.Uncertain:state==null?JourneyPhase.Requirements:state.Phase;
            int step=phase==JourneyPhase.Code?1:phase==JourneyPhase.Destination?2:phase==JourneyPhase.Identities?3:phase==JourneyPhase.Updater?4:phase==JourneyPhase.Receipt?5:phase==JourneyPhase.Database?6:phase==JourneyPhase.Agent?7:phase==JourneyPhase.Readiness||phase==JourneyPhase.Complete?8:0;
            string[] titles={"Conferir requisitos","Informe o código de pareamento","Confirme o destino","Contas e permissões","Preparar o atualizador","Confirmar acompanhamento","Configurar banco de dados","Preparar o agente","Confirmar funcionamento","Instalação concluída","Instalação interrompida","Resultado ainda não confirmado"};
            string title=phase==JourneyPhase.Uncertain?titles[11]:titles[(int)phase];
            var screen=new JourneyScreen("live-"+phase.ToString(),title,step,title,busy?"Aguarde o término da operação original.":"Siga as etapas para instalar o agente CRM Farma.");
            if(phase==JourneyPhase.Code) screen.Blocks.Add(new CodeBlock("","",false,busy));
            else if(phase==JourneyPhase.Database) screen.Blocks.Add(new DatabaseBlock("127.0.0.1","3306","gerente",state.SourceStore.ToString(),""));
            else if(phase==JourneyPhase.Uncertain) screen.Blocks.Add(new NoticeBlock("O resultado da tentativa original ainda não foi confirmado. Consulte o progresso; não repita a operação.",NoticeTone.Warning));
            else if(phase==JourneyPhase.Complete) screen.Blocks.Add(new SuccessBlock("Serviço, acesso ao banco sob a conta real e confirmações da central foram verificados."));
            else if(state!=null&&state.Device!=Guid.Empty) screen.Blocks.Add(new DetailsBlock("Destino confirmado",new DetailRow("Rede",state.TenantLabel),new DetailRow("Loja",state.StoreLabel),new DetailRow("Filial no ERP",state.SourceStore.ToString())));
            else screen.Blocks.Add(new ParagraphBlock("Conferindo pacote e eventual instalação incompleta, sem substituir uma identidade existente."));
            if(phase==JourneyPhase.Identities) screen.Blocks.Add(new RowsBlock("Contas dos serviços",new DisplayRow("Atualizador","LocalSystem",RowState.Information),new DisplayRow("Agente",@"NT SERVICE\CRMFAgent",RowState.Information)));
            if(phase==JourneyPhase.Database) screen.Actions.Add(new ScreenAction("test-database","Testar conexão",!busy));
            bool inspect=state==null||phase==JourneyPhase.Uncertain||phase==JourneyPhase.Interrupted;
            if(phase!=JourneyPhase.Complete) screen.Actions.Add(new ScreenAction(inspect?"inspect":"continue",busy?"Aguarde...":inspect?"Consultar progresso":"Continuar",!busy,true));
            if(phase==JourneyPhase.Interrupted&&state.Next==JourneyOperation.Resume) screen.Actions.Add(new ScreenAction("resume","Retomar instalação",!busy));
            view.Bind(screen,false);view.IsEnabled=!busy;
        }
    }
}
