// Production authority implementation; no injectable path/hash/publisher flag.
// Release use still requires native loader admission and positive trust tests.
using System;
using System.Collections.Generic;
using System.IO;
using System.Reflection;
using System.Security.Cryptography;
using System.Security.Principal;
using System.Text;

namespace CRMF.Installer
{
 internal sealed class JourneyPackageAuthority : IJourneyWorkerAuthority,IDisposable
 {
  readonly List<IDisposable> lifetime=new List<IDisposable>();
  readonly object sync=new object();bool disposeRequested,disposed,closeUncertain;int readers;
  string root,workspace;byte[] plan;
  public string Executable {get{return Path.Combine(workspace,"updater.exe");}}
  public string TemporaryDirectory {get{return Path.Combine(root,"temp");}}
  public string PackagePlan {get{return Path.Combine(workspace,"package.json");}}
  internal static JourneyPackageAuthority Open(){var authority=new JourneyPackageAuthority();try{authority.Initialize();return authority;}catch{authority.Dispose();throw;}}
  JourneyPackageAuthority(){}
  void Initialize(){
   string self=Assembly.GetExecutingAssembly().Location;
   // Empty/unconfigured pin rejects BEFORE any filesystem/staging/write.
   lifetime.Add(JourneyPublisher.Acquire(self,JourneyPackageData.PublisherPin));
   using(var identity=WindowsIdentity.GetCurrent())if(!new WindowsPrincipal(identity).IsInRole(WindowsBuiltInRole.Administrator))throw JourneyStageFiles.Unconfirmed();
   lifetime.AddRange(JourneyStageFiles.PinStage(self));root=Path.GetDirectoryName(Path.GetDirectoryName(self));
   string runtime=Path.GetDirectoryName(self);
   if(Path.GetFileName(self)!="CRMF-Setup-WPF-worker.exe"||Directory.GetFileSystemEntries(runtime).Length!=JourneyPackageData.RuntimeNames.Length+1)throw JourneyStageFiles.Unconfirmed();
   JourneyStageFiles.CheckFile((FileStream)lifetime[0],self);
   var runtimeFiles=new Dictionary<string,FileStream>();runtimeFiles.Add(Path.GetFileName(self),(FileStream)lifetime[0]);
   for(int i=0;i<JourneyPackageData.RuntimeNames.Length;i++){string name=JourneyPackageData.RuntimeNames[i];var file=Guard(Path.Combine(runtime,name),JourneyPackageData.RuntimeHashes[i],false);lifetime.Add(file);runtimeFiles.Add(name,file);}
   var sizes=new long[8];var hashes=new string[8];for(int i=0;i<8;i++){FileStream file;if(!runtimeFiles.TryGetValue(JourneyStageEvidence.Names[i],out file))throw JourneyStageFiles.Unconfirmed();sizes[i]=file.Length;file.Position=0;hashes[i]=Digest(file);file.Position=0;}
   string report=JourneyStageEvidence.Report(sizes,hashes);
   lifetime.Add(JourneyStageEvidence.Guard(Path.Combine(JourneyPackagePlan.ProgramData,"CRMF-Loader-Admission-v1.json"),JourneyStageEvidence.Admission(Path.GetFileName(root),report)));
   lifetime.Add(JourneyStageEvidence.Guard(Path.Combine(root,"stage-intent.json"),JourneyStageEvidence.Sealed(report)));
   lifetime.Add(JourneyStageEvidence.Guard(Path.Combine(root,"stage-sealed.json"),JourneyStageEvidence.Sealed(report)));
   lifetime.Add(JourneyStageEvidence.Guard(Path.Combine(root,"handoff-intent.json"),Encoding.UTF8.GetBytes("{\"schema_version\":1,\"operation\":\"start_original_worker\"}\n")));
   // Exclusive UI session, independent of each worker's durable native actor
   // lease. Existing marker permits observation/resumption, never worker replay.
   string lease=Path.Combine(TemporaryDirectory,"journey-ui.lock");FileStream session;
   if(File.Exists(lease))session=JourneyStageFiles.ExclusiveExisting(lease);else{session=JourneyStageFiles.NewFile(lease);lifetime.Add(session);byte[] marker=Encoding.ASCII.GetBytes("CRMF/journey-ui/v1\n");session.Write(marker,0,marker.Length);session.Flush(true);}
   if(!lifetime.Contains(session))lifetime.Add(session);JourneyStageFiles.CheckFile(session,lease);
   byte[] expected=Encoding.ASCII.GetBytes("CRMF/journey-ui/v1\n");if(session.Length!=expected.Length)throw JourneyStageFiles.Unconfirmed();session.Position=0;foreach(byte b in expected)if(session.ReadByte()!=b)throw JourneyStageFiles.Unconfirmed();
   workspace=Path.Combine(TemporaryDirectory,"journey-package");
   plan=JourneyPackagePlan.Compose(JourneyPackageData.Origin,JourneyPackageData.Version,JourneyPackageData.UpdaterHash,JourneyPackageData.AgentHash,Path.Combine(workspace,"files.msi"),JourneyPackageData.MSIHash,JourneyPackagePlan.ProgramData,JourneyPackagePlan.ProgramFiles);
   if(!Directory.Exists(workspace)){
    JourneyStageFiles.NewDirectory(workspace);lifetime.Add(JourneyStageFiles.PinDirectory(workspace,true));
    Extract("CRMF.updater.exe",Executable,JourneyPackageData.UpdaterHash);
    Extract("CRMF.files.msi",Path.Combine(workspace,"files.msi"),JourneyPackageData.MSIHash);
    using(var file=JourneyStageFiles.NewFile(PackagePlan)){file.Write(plan,0,plan.Length);file.Flush(true);}
   }else lifetime.Add(JourneyStageFiles.PinDirectory(workspace,true));
   using(Acquire()){} // A partial original workspace is not re-created/repaired.
  }
  static string Digest(Stream input){using(var sha=SHA256.Create())return BitConverter.ToString(sha.ComputeHash(input)).Replace("-","").ToLowerInvariant();}
  static FileStream Guard(string path,string hash,bool publisher){
   FileStream stream=publisher?JourneyPublisher.Acquire(path,JourneyPackageData.PublisherPin):JourneyStageFiles.ReadFile(path);bool ok=false;
   try{JourneyStageFiles.CheckFile(stream,path);if(stream.Length<1||stream.Length>64*1024*1024||Digest(stream)!=hash)throw JourneyStageFiles.Unconfirmed();stream.Position=0;ok=true;return stream;}finally{if(!ok)stream.Dispose();}
  }
  static void Extract(string resource,string path,string hash){using(var source=Assembly.GetExecutingAssembly().GetManifestResourceStream(resource)){
   if(source==null||source.Length<1||source.Length>64*1024*1024)throw JourneyStageFiles.Unconfirmed();
   using(var target=JourneyStageFiles.NewFile(path)){source.CopyTo(target);target.Flush(true);target.Position=0;if(Digest(target)!=hash)throw JourneyStageFiles.Unconfirmed();}
  }}
  public IDisposable Acquire(){lock(sync){if(disposeRequested||disposed)throw JourneyStageFiles.Unconfirmed();var guards=new List<IDisposable>();try{
   guards.Add(JourneyStageFiles.PinDirectory(workspace,true));
   if(Directory.GetFileSystemEntries(workspace).Length!=3)throw JourneyStageFiles.Unconfirmed();
   guards.Add(Guard(Executable,JourneyPackageData.UpdaterHash,true));guards.Add(Guard(Path.Combine(workspace,"files.msi"),JourneyPackageData.MSIHash,true));
   var configuration=JourneyStageFiles.ReadFile(PackagePlan);guards.Add(configuration);if(configuration.Length!=plan.Length)throw JourneyStageFiles.Unconfirmed();foreach(byte b in plan)if(configuration.ReadByte()!=b)throw JourneyStageFiles.Unconfirmed();readers++;return new Admission(this,guards);
  }catch{JourneyStageFiles.Close(guards);throw;}}}
  sealed class Admission:IDisposable {readonly JourneyPackageAuthority owner;readonly List<IDisposable> guards;bool closed,uncertain;internal Admission(JourneyPackageAuthority owner,List<IDisposable> values){this.owner=owner;guards=values;}public void Dispose(){lock(owner.sync){if(uncertain)throw JourneyStageFiles.Unconfirmed();if(closed)return;try{JourneyStageFiles.Close(guards);owner.readers--;if(owner.disposeRequested&&owner.readers==0)owner.Close();closed=true;}catch{uncertain=true;throw;}}}}
  void Close(){if(closeUncertain)throw JourneyStageFiles.Unconfirmed();try{JourneyStageFiles.Close(lifetime);disposed=true;}catch{closeUncertain=true;throw;}}
  public void Dispose(){lock(sync){if(closeUncertain)throw JourneyStageFiles.Unconfirmed();if(disposed)return;disposeRequested=true;if(readers==0)Close();}}
  // An original invocation's admission strongly retains this owner, the original
  // UI session lock and ALL parent guards even if the graphical host is closed.
 }
}
