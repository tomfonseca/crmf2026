// Explicit synthetic authority + Go wire fixture ONLY. No operational admission.
using System;
using System.IO;
using System.Security;
using System.Text;
using System.Threading.Tasks;
using CRMF.Installer;

internal static class JourneyWorkerBridgeTests
{
 static void Check(bool ok,string label){if(!ok)throw new Exception(label);}
 sealed class Authority:IJourneyWorkerAuthority {
  public string Executable{get;set;}public string TemporaryDirectory{get;set;}public string PackagePlan{get;set;}
  internal int Acquired,Closed;internal bool Refuse,FailClose;
  public IDisposable Acquire(){Acquired++;if(Refuse)throw new InvalidDataException();return new Hold(this);}
  sealed class Hold:IDisposable{readonly Authority owner;internal Hold(Authority o){owner=o;}public void Dispose(){if(owner.FailClose)throw new InvalidDataException();owner.Closed++;}}
 }
 static SecureString Secret(){var s=new SecureString();foreach(char c in "ABCD2345")s.AppendChar(c);s.MakeReadOnly();return s;}
 static void Case(string name,Action body){body();Console.WriteLine("PASS "+name);}
 static string fixture,root;static int number;
 static Authority Make(int delay){string plan=Path.Combine(root,"fixture-"+(++number)+".json");File.WriteAllText(plan,"{\"delay_ms\":"+delay+"}",new UTF8Encoding(false));return new Authority{Executable=fixture,TemporaryDirectory=root,PackagePlan=plan};}
 static JourneySnapshot Invoke(JourneyWorkerBackend b,JourneyOperation op,SecureString s=null,DatabaseFields f=null){return b.ExecuteAsync(op,f,s).GetAwaiter().GetResult();}
 static void WaitForClose(Authority a){for(int i=0;i<1000&&a.Closed==0;i++)System.Threading.Thread.Sleep(10);Check(a.Closed==1,"original guard never released after real exit");}
 static int Main(string[] args){try{fixture=Path.GetFullPath(args[0]);root=Path.GetFullPath(args[1]);Directory.CreateDirectory(root);
 Case("EmptyPublisherPinFailsBeforeFileAccess",delegate{foreach(string pin in new[]{"",new string('0',64),new string('A',64)}){bool refused=false;try{using(JourneyPublisher.Acquire("not-a-path",pin)){} }catch(InvalidDataException){refused=true;}Check(refused,"invalid source pin admitted or touched filesystem");}});
 Case("NativePipePairCode",delegate{var a=Make(0);var b=new JourneyWorkerBackend(new JourneyNativeWorker(a,new JourneyWorkerCodec()));using(var s=Secret()){var r=Invoke(b,JourneyOperation.Pair,s);Check(r.Phase==JourneyPhase.Code&&r.OriginalActorQuiescent,"native pairing frame failed");}Check(a.Acquired==1&&a.Closed==1,"guard lifetime");});
 Case("NativePipeDatabasePassword",delegate{var a=Make(0);var b=new JourneyWorkerBackend(new JourneyNativeWorker(a,new JourneyWorkerCodec()));using(var s=Secret()){var r=Invoke(b,JourneyOperation.TestDatabase,s,new DatabaseFields("127.0.0.1","3306","gerente","synthetic_reader"));Check(r.Phase==JourneyPhase.Code&&r.OriginalActorQuiescent,"native database frame failed");}});
 Case("TimeoutObservesOriginalNoReplay",delegate{var a=Make(350);var b=new JourneyWorkerBackend(new JourneyNativeWorker(a,new JourneyWorkerCodec(),1));var r=Invoke(b,JourneyOperation.Inspect);Check(r.Phase==JourneyPhase.Uncertain&&!r.OriginalActorQuiescent,"timeout became exit proof");r=Invoke(b,JourneyOperation.Resume);Check(!r.OriginalActorQuiescent,"resume launched after uncertain timeout");WaitForClose(a);r=Invoke(b,JourneyOperation.Inspect);Check(r.Phase==JourneyPhase.Code&&a.Acquired==1,"inspection started another child");});
 Case("AdmissionFailureNoChild",delegate{var a=Make(0);a.Refuse=true;var r=Invoke(new JourneyWorkerBackend(new JourneyNativeWorker(a,new JourneyWorkerCodec())),JourneyOperation.Inspect);Check(r.Phase==JourneyPhase.Uncertain&&!r.OriginalActorQuiescent&&a.Closed==0,"admission failure fabricated live child/success");});
 Case("GuardCloseFailureQuarantinesOriginal",delegate{var a=Make(0);a.FailClose=true;var b=new JourneyWorkerBackend(new JourneyNativeWorker(a,new JourneyWorkerCodec()));var r=Invoke(b,JourneyOperation.Inspect);Check(r.Phase==JourneyPhase.Uncertain&&!r.OriginalActorQuiescent,"failed close released original guards");r=Invoke(b,JourneyOperation.Inspect);Check(!r.OriginalActorQuiescent&&a.Acquired==1,"failed close replayed original");});
 Case("StrictWireRejectsAuthorityForgery",delegate{var c=new JourneyWorkerCodec();string good="{\"protocol\":\"installer-journey/v1\",\"phase\":\"Code\",\"next\":\"Prevalidate\",\"device\":\"00000000-0000-0000-0000-000000000000\",\"tenant\":\"00000000-0000-0000-0000-000000000000\",\"store\":\"00000000-0000-0000-0000-000000000000\",\"source_store\":0,\"tenant_label\":\"\",\"store_label\":\"\",\"updater_receipt\":false,\"database_reachable\":false,\"actual_account_verified\":false,\"agent_presence_confirmed\":false,\"original_actors_quiescent\":true}";
 Check(c.Decode(Encoding.UTF8.GetBytes(good),true).Phase==JourneyPhase.Code,"valid response refused");
 string olderWriterUnknown=good.Replace("\"original_actors_quiescent\":true","\"original_actors_quiescent\":false");
 Check(!c.Decode(Encoding.UTF8.GetBytes(olderWriterUnknown),true).OriginalActorQuiescent,"inspector exit fabricated older actor quiescence");
 foreach(string bad in new[]{good.Replace("\"Code\"","null"),good.Replace("\"phase\":\"Code\"","\"phase\":\"Code\",\"phase\":\"Code\""),good.Replace("\"phase\"","\"Phase\""),good.Replace("\"source_store\":0","\"source_store\":0,\"original_actor_quiescent\":true"),good+"{}",good.Replace("\"Code\"","\"1\"")}){bool refused=false;try{c.Decode(Encoding.UTF8.GetBytes(bad),true);}catch(InvalidDataException){refused=true;}Check(refused,"invalid wire accepted");}
 bool unknownExit=false;try{c.Decode(Encoding.UTF8.GetBytes(good),false);}catch(InvalidDataException){unknownExit=true;}Check(unknownExit,"wire overrode missing native exit proof");});
 return 0;
 }catch{Console.Error.WriteLine("FAIL synthetic installer bridge fixture");return 1;}}
}
