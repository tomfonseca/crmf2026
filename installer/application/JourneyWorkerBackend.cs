// Operational UI adapter. The admitted host supplies one CLOSED worker authority;
// never a UI path/command. No timer, fallback/simulation or automatic retry.
using System;
using System.IO;
using System.Security;
using System.Threading.Tasks;

namespace CRMF.Installer
{
    // A package lease is retained by the host, not represented by a bool/hash in
    // a JSON request. Its implementation must admit the original signed worker
    // and keep protected ancestry/file guards until the ORIGINAL child exits.
    public interface IJourneyWorkerAuthority
    {
        IDisposable Acquire();
        string Executable { get; }
        string TemporaryDirectory { get; }
        string PackagePlan { get; }
    }
    public sealed class JourneyWorkerReply
    {
        public readonly JourneySnapshot Snapshot;
        public readonly bool OriginalActorExited;
        public JourneyWorkerReply(JourneySnapshot snapshot,bool originalActorExited) { Snapshot=snapshot;OriginalActorExited=originalActorExited; }
    }
    public interface IJourneyWorkerInvocation
    {
        Task<JourneyWorkerReply> ObserveAsync();
    }
    public interface IJourneyWorkerLauncher
    {
        // A launcher may throw ONLY if it positively proves no child was created.
        // Otherwise it must retain an invocation that ObserveAsync reconciles.
        IJourneyWorkerInvocation Begin(JourneyOperation operation,DatabaseFields fields,SecureString secret);
    }
    public sealed class JourneyWorkerBackend : IJourneyBackend
    {
        readonly IJourneyWorkerLauncher launcher;
        readonly object sync=new object();
        IJourneyWorkerInvocation original;
        JourneySnapshot last;
        bool busy,blocked;
        public JourneyWorkerBackend(IJourneyWorkerLauncher launcher) { if(launcher==null)throw new ArgumentNullException("launcher");this.launcher=launcher; }
        public async Task<JourneySnapshot> ExecuteAsync(JourneyOperation operation,DatabaseFields fields,SecureString secret)
        {
            IJourneyWorkerInvocation actor;
            lock(sync) {
                if(busy)throw new InvalidOperationException("Original operation active");
                if((original!=null||blocked)&&operation!=JourneyOperation.Inspect) return Uncertain(false);
                busy=true;
                try {
                    // Inspection while a prior call is uncertain observes THAT
                    // invocation. It never starts another worker, including Resume.
                    if(original==null)original=launcher.Begin(operation,fields,secret);
                    actor=original;
                    if(actor==null)throw new InvalidDataException();
                } catch {busy=false;blocked=true;throw;}
            }
            try {
                JourneyWorkerReply reply=await actor.ObserveAsync();
                lock(sync) {
                    if(reply==null||!reply.OriginalActorExited) return Uncertain(false);
                    // Exit is handle-based launcher evidence, not a wire bool.
                    original=null;
                    if(reply.Snapshot==null||!reply.Snapshot.Valid()) return Uncertain(false);
                    // Current inspector exit does NOT prove an older session's
                    // writer quiescent. Need admitted native actor-lease proof too.
                    var next=reply.Snapshot;
                    if(last!=null&&last.Device!=Guid.Empty&&(next.Device!=last.Device||next.Tenant!=last.Tenant||next.Store!=last.Store||next.SourceStore!=last.SourceStore))return Uncertain(false);
                    last=next;blocked=!next.OriginalActorQuiescent;return next;
                }
            } catch {
                // Unknown process/I/O outcome retains original actor and guards.
                lock(sync) {return Uncertain(false);}
            } finally {lock(sync){busy=false;}}
        }
        JourneySnapshot Uncertain(bool exited) {
            blocked=true;
            return new JourneySnapshot(JourneyPhase.Uncertain,JourneyOperation.Inspect,last==null?Guid.Empty:last.Device,last==null?Guid.Empty:last.Tenant,last==null?Guid.Empty:last.Store,last==null?0:last.SourceStore,last==null?"":last.TenantLabel,last==null?"":last.StoreLabel,originalActorQuiescent:exited);
        }
    }
}
