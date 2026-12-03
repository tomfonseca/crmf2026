// Native stdio adapter. Admission is a retained package capability, NEVER an
// editable path/hash/flag. Host still owns source-pin/WinTrust and ancestry gates.
using System;
using System.Collections.Generic;
using System.IO;
using System.Security;
using System.Threading.Tasks;
using CRMF.WpfSetup;

namespace CRMF.Installer
{
    public interface IJourneyWorkerCodec
    {
        byte[] Encode(JourneyOperation operation,DatabaseFields fields);
        JourneySnapshot Decode(byte[] publicOutput,bool handleConfirmedExit);
    }
    public sealed class JourneyNativeWorker : IJourneyWorkerLauncher
    {
        readonly IJourneyWorkerAuthority authority;
        readonly IJourneyWorkerCodec codec;
        readonly int observationMilliseconds;
        public JourneyNativeWorker(IJourneyWorkerAuthority authority,IJourneyWorkerCodec codec,int observationMilliseconds=120000) {
            if(authority==null||codec==null||observationMilliseconds<1||observationMilliseconds>120000)throw new ArgumentException();
            this.authority=authority;this.codec=codec;this.observationMilliseconds=observationMilliseconds;
        }
        public IJourneyWorkerInvocation Begin(JourneyOperation operation,DatabaseFields fields,SecureString secret) {
            if(!Enum.IsDefined(typeof(JourneyOperation),operation))throw new ArgumentException();
            bool pair=operation==JourneyOperation.Prevalidate||operation==JourneyOperation.Pair;
            bool password=operation==JourneyOperation.TestDatabase||operation==JourneyOperation.ProtectAgent;
            if((pair||password)!=(secret!=null))throw new InvalidDataException("Worker input unavailable");
            byte[] request=codec.Encode(operation,fields);
            if(request==null||request.Length==0||request.Length>8192)throw new InvalidDataException();
            SetupSecret framed=null;
            try {
                if(secret!=null)framed=SetupSecret.FromSecure(pair?SetupAction.Pair:SetupAction.Configure,secret);
                // Invocation/Task allocated before launching: all later errors
                // retain this ORIGINAL actor; Begin never loses a running child.
                var actor=new Invocation(authority,codec,request,framed,pair,observationMilliseconds);
                framed=null;return actor;
            } finally {if(framed!=null)framed.Dispose();}
        }
        sealed class Invocation : IJourneyWorkerInvocation
        {
            // Retention independent of UI awaiting/cancellation/timeout.
            static readonly object rootsLock=new object();
            static readonly HashSet<Invocation> roots=new HashSet<Invocation>();
            readonly Task<JourneyWorkerReply> completion;
            readonly int budget;
            SetupChildProcess heldChild;
            IDisposable heldAdmission;
            bool released;
            internal Invocation(IJourneyWorkerAuthority authority,IJourneyWorkerCodec codec,byte[] request,SetupSecret secret,bool pair,int budget) {
                this.budget=budget;
                lock(rootsLock)roots.Add(this);
                completion=Task.Run(delegate {return Run(authority,codec,request,secret,pair);});
            }
            public async Task<JourneyWorkerReply> ObserveAsync() {
                // Observe SAME task after uncertainty; no cancel/kill/relaunch.
                var done=await Task.WhenAny(completion,Task.Delay(budget));
                if(done!=completion)return new JourneyWorkerReply(null,false);
                var reply=await completion;
                GC.KeepAlive(heldChild);GC.KeepAlive(heldAdmission);
                return released?reply:new JourneyWorkerReply(null,false);
            }
            JourneyWorkerReply Run(IJourneyWorkerAuthority authority,IJourneyWorkerCodec codec,byte[] request,SetupSecret secret,bool pair) {
                IDisposable admission=null;SetupChildProcess child=null;bool exited=false,noChild=true;
                byte[] output=null;
                try {
                    admission=authority.Acquire();heldAdmission=admission;if(admission==null)throw new InvalidDataException();
                    string plan=authority.PackagePlan;
                    if(String.IsNullOrEmpty(plan)||!Path.IsPathRooted(plan)||Path.GetFullPath(plan)!=plan||plan.IndexOfAny(new[]{'"','\0','\r','\n'})>=0)throw new InvalidDataException();
                    child=SetupChildProcess.Start(authority.Executable,"bootstrap-journey-step --package \""+plan+"\"",authority.TemporaryDirectory);heldChild=child;noChild=false;
                    var stdout=Task.Run(delegate {return ReadOutput(child.Output,true);});
                    var stderr=Task.Run(delegate {ReadOutput(child.Error,false);});
                    // An input exception is NOT process-exit proof. Still wait for
                    // original child/drains before releasing authority/handles.
                    bool inputOK=false;
                    try {
                        using(var input=child.Input) {
                            byte[] header={67,82,77,70,74,78,89,49,(byte)(request.Length>>8),(byte)request.Length};
                            input.Write(header,0,header.Length);input.Write(request,0,request.Length);
                            if(secret!=null)secret.WriteFrame(input,pair?SetupAction.Pair:SetupAction.Configure);
                        }
                        inputOK=true;
                    } catch {try{child.Input.Dispose();}catch{}}
                    finally {Array.Clear(request,0,request.Length);if(secret!=null)secret.Dispose();}
                    while(!child.WaitForExit(1000)) { }
                    exited=true;
                    Task.WaitAll(stdout,stderr);output=stdout.Result;
                    if(!inputOK||child.ExitCode!=0||output==null)return new JourneyWorkerReply(null,true);
                    return new JourneyWorkerReply(codec.Decode(output,true),true);
                } catch {return new JourneyWorkerReply(null,exited||noChild);}
                finally {
                    Array.Clear(request,0,request.Length);if(secret!=null)secret.Dispose();if(output!=null)Array.Clear(output,0,output.Length);
                    // Native wait failure => rooted/quarantined original actor;
                    // guard/child remain live, no disposal pretending quiescence.
                    if(exited||noChild) {
                        bool closed=true;
                        try {if(child!=null)child.Dispose();}catch{closed=false;}
                        try {if(admission!=null)admission.Dispose();}catch{closed=false;}
                        if(closed) {heldChild=null;heldAdmission=null;released=true;lock(rootsLock)roots.Remove(this);}
                        // Keep fields rooted after failed wait/close. Merely
                        // retaining a completed Task would NOT retain locals.
                    }
                }
            }
            static byte[] ReadOutput(Stream stream,bool capture) {
                byte[] buffer=new byte[4096];MemoryStream output=capture?new MemoryStream():null;bool exceeded=false;
                try {
                    int count;while((count=stream.Read(buffer,0,buffer.Length))!=0) {
                        if(output!=null&&!exceeded) {if(output.Length+count>32768){exceeded=true;byte[] held=output.GetBuffer();Array.Clear(held,0,held.Length);}else output.Write(buffer,0,count);}
                        Array.Clear(buffer,0,buffer.Length);
                    }
                    return output==null||exceeded?null:output.ToArray();
                } finally {Array.Clear(buffer,0,buffer.Length);if(output!=null){byte[] held=output.GetBuffer();Array.Clear(held,0,held.Length);output.Dispose();}}
            }
        }
    }
}
