// Source fixture: synthetic metadata/retention plus read-only OS parent custody.
// Never invokes a default host/worker, creates staging or performs SCM/MSI/ERP/central effects.
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Reflection;
using System.Security.AccessControl;
using System.Security.Cryptography;
using System.Text;

namespace CRMF.Installer
{
 internal static class JourneyPackageTests
 {
  static void Check(bool ok){if(!ok)throw new InvalidDataException("Fixture assertion failed");}
  static void Reject(Action action){bool rejected=false;try{action();}catch(InvalidDataException){rejected=true;}Check(rejected);}
  sealed class Guard:IDisposable{internal int Closes;internal bool Fail;public void Dispose(){Closes++;if(Fail)throw new InvalidDataException();}}
  internal static int Main(string[] args){try{
   string hash=new String('a',64),msi=@"C:\ProgramData\CRMF-Loader-Stage-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\temp\journey-package\files.msi";
   byte[] body=JourneyPackagePlan.Compose("https://central.example.test","1.4.3",hash,hash,msi,hash,@"C:\ProgramData",@"C:\Program Files");
   var info=new ProcessStartInfo(args[0]){UseShellExecute=false,CreateNoWindow=true,RedirectStandardInput=true,RedirectStandardOutput=true,RedirectStandardError=true};
   using(var child=Process.Start(info)){child.StandardInput.BaseStream.Write(body,0,body.Length);child.StandardInput.Close();string output=child.StandardOutput.ReadToEnd();child.StandardError.ReadToEnd();Check(child.WaitForExit(15000)&&child.ExitCode==0&&output.Trim()=="canonical-public-plan/v1");}
   Console.WriteLine("PASS canonical C# plan matches typed Go bytes and validation");
   var sizes=new long[8];var hashes=new string[8];for(int i=0;i<8;i++){byte[] bytes=Encoding.ASCII.GetBytes(new String('a',i+1));sizes[i]=bytes.Length;using(var sha=SHA256.Create())hashes[i]=BitConverter.ToString(sha.ComputeHash(bytes)).Replace("-","").ToLowerInvariant();}
   var goldenInfo=new ProcessStartInfo(args[0],"--bundle-golden"){UseShellExecute=false,CreateNoWindow=true,RedirectStandardOutput=true,RedirectStandardError=true};
   using(var golden=Process.Start(goldenInfo)){string report=golden.StandardOutput.ReadToEnd();golden.StandardError.ReadToEnd();Check(golden.WaitForExit(15000)&&golden.ExitCode==0&&report==JourneyStageEvidence.Report(sizes,hashes)+"\n");}
   Check(Encoding.UTF8.GetString(JourneyStageEvidence.Admission("CRMF-Loader-Stage-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",JourneyStageEvidence.Report(sizes,hashes))).StartsWith("{\"schema_version\":1,\"attempt_directory\":\"CRMF-Loader-Stage-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"bundle\":",StringComparison.Ordinal));
   Console.WriteLine("PASS original native bundle fingerprint matches setupbundle.Verify");
   foreach(string origin in new[]{"http://central.example.test","https://central.example.test/","https://name:password@central.example.test","https://central.example.test/a","https://central.example.test?x=1","https://central.example.test#fragment"}){string value=origin;Reject(delegate{JourneyPackagePlan.Compose(value,"1.4.3",hash,hash,msi,hash,@"C:\ProgramData",@"C:\Program Files");});}
   foreach(string version in new[]{"dev","1.2","01.2.3","1.2.65536","1.2.3.4"}){string value=version;Reject(delegate{JourneyPackagePlan.Compose("https://central.example.test",value,hash,hash,msi,hash,@"C:\ProgramData",@"C:\Program Files");});}
   Reject(delegate{JourneyPackagePlan.Compose("https://central.example.test","1.4.3",hash.ToUpperInvariant(),hash,msi,hash,@"C:\ProgramData",@"C:\Program Files");});
   Console.WriteLine("PASS closed public origin/version/digest validation");
   Check(JourneyStageFiles.TrustedDescriptor(new RawSecurityDescriptor(JourneyStageFiles.PrivateSD),true));
   foreach(string sd in new[]{"O:BAD:P", "O:BAD:P(A;;FA;;;SY)","O:BAD:P(A;;FA;;;SY)(A;;FA;;;WD)","O:BAD:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FR;;;AU)","O:BAD:P(A;;FA;;;SY)(A;;FA;;;SY)","O:BAD:P(A;;FR;;;SY)(A;;FA;;;BA)","O:BAD:P(D;;FA;;;SY)(A;;FA;;;BA)","O:BAD:P(A;IO;FA;;;SY)(A;;FA;;;BA)"})Check(!JourneyStageFiles.TrustedDescriptor(new RawSecurityDescriptor(sd),true));
   Check(JourneyStageFiles.TrustedDescriptor(new RawSecurityDescriptor("O:BAD:(A;;FA;;;BA)(A;;FR;;;BU)"),false));
   Check(!JourneyStageFiles.TrustedDescriptor(new RawSecurityDescriptor("O:BAD:(A;;FA;;;BA)(A;;GW;;;BU)"),false));
   foreach(uint extra in new uint[]{0,0x10000,0x40000,0x80000,0x40,0x40000000,0x10000000}){
    var descriptor=new RawSecurityDescriptor("O:SYD:(A;;FA;;;SY)(A;;FA;;;BA)(A;;0x"+(0x116u|extra).ToString("x")+";;;BU)");
    Check(!JourneyStageFiles.TrustedDescriptor(descriptor,false));Check(!JourneyStageFiles.TrustedDescriptorMode(descriptor,true,true));
    Check(JourneyStageFiles.TrustedDescriptorMode(descriptor,false,true)==(extra==0));
   }
   var osParents=JourneyStageFiles.PinProgramDataParents();Check(osParents.Count>=3);JourneyStageFiles.Close(osParents);Check(osParents.Count==0);
   Console.WriteLine("PASS private/machine ACL fences and read-only anchored OS ProgramData custody");
   Check(JourneyPackagePlan.ProgramData.Length>3&&JourneyPackagePlan.ProgramFiles.Length>3);
   Console.WriteLine("PASS OS known folders queried without environment paths");
   Check(JourneyPackageData.PublisherPin=="");Reject(delegate{using(JourneyPackageAuthority.Open()){} });
   Check(JourneyEntry.ExitStatus(null,false)==73);
   var codeState=new JourneySnapshot(JourneyPhase.Code,JourneyOperation.Prevalidate,Guid.Empty,Guid.Empty,Guid.Empty,0,"","");
   Check(JourneyEntry.ExitStatus(codeState,false)==72&&JourneyEntry.ExitStatus(codeState,true)==73);
   var id=Guid.NewGuid();var incomplete=new JourneySnapshot(JourneyPhase.Complete,JourneyOperation.Inspect,id,id,id,4,"","");
   Check(JourneyEntry.ExitStatus(incomplete,false)==73);
   var complete=new JourneySnapshot(JourneyPhase.Complete,JourneyOperation.Inspect,id,id,id,4,"","",true,true,true,true,true);
   Check(JourneyEntry.ExitStatus(complete,false)==0);
   Console.WriteLine("PASS publisher refuses before staging and graphical pause/completion/unknown exits stay distinct");
   int runs=0,reports=0;
   Check(JourneyEntry.OpenAndRun<Guard>(delegate{throw new InvalidDataException();},delegate(Guard g){runs++;return 0;},delegate{reports++;})==74&&runs==0&&reports==1);
   Check(JourneyEntry.OpenAndRun<Guard>(delegate{return null;},delegate(Guard g){runs++;return 0;},delegate{reports++;})==74&&runs==0&&reports==2);
   var runGuard=new Guard();Check(JourneyEntry.OpenAndRun(delegate{return runGuard;},delegate(Guard g){runs++;throw new InvalidDataException();},delegate{reports++;})==58&&runs==1&&runGuard.Closes==1&&reports==3);
   var closeGuard=new Guard{Fail=true};Check(JourneyEntry.OpenAndRun(delegate{return closeGuard;},delegate(Guard g){runs++;return 0;},delegate{reports++;})==58&&runs==2&&closeGuard.Closes==1&&reports==4);
   var goodGuard=new Guard();Check(JourneyEntry.OpenAndRun(delegate{return goodGuard;},delegate(Guard g){runs++;return 72;},delegate{reports++;})==72&&runs==3&&goodGuard.Closes==1&&reports==4);
   var reservedGuard=new Guard();Check(JourneyEntry.OpenAndRun(delegate{return reservedGuard;},delegate(Guard g){return 74;},delegate{reports++;})==58&&reservedGuard.Closes==1&&reports==5);
   Console.WriteLine("PASS pre-backend initialization failure is distinct from later run/close failures");
   var authority=(JourneyPackageAuthority)Activator.CreateInstance(typeof(JourneyPackageAuthority),true);
   var flags=BindingFlags.Instance|BindingFlags.NonPublic;var lifetime=(List<IDisposable>)typeof(JourneyPackageAuthority).GetField("lifetime",flags).GetValue(authority);var ownerGuard=new Guard();lifetime.Add(ownerGuard);
   typeof(JourneyPackageAuthority).GetField("readers",flags).SetValue(authority,1);var childGuard=new Guard();
   Type admissionType=typeof(JourneyPackageAuthority).GetNestedType("Admission",BindingFlags.NonPublic);
   var admission=(IDisposable)Activator.CreateInstance(admissionType,flags,null,new object[]{authority,new List<IDisposable>{childGuard}},null);
   authority.Dispose();Check(ownerGuard.Closes==0);Reject(delegate{authority.Acquire();});admission.Dispose();Check(ownerGuard.Closes==1&&childGuard.Closes==1);authority.Dispose();admission.Dispose();Check(ownerGuard.Closes==1&&childGuard.Closes==1);
   Console.WriteLine("PASS original invocation retains full host custody after UI dispose");
   var uncertainOwner=(JourneyPackageAuthority)Activator.CreateInstance(typeof(JourneyPackageAuthority),true);var failing=new Guard{Fail=true};((List<IDisposable>)typeof(JourneyPackageAuthority).GetField("lifetime",flags).GetValue(uncertainOwner)).Add(failing);typeof(JourneyPackageAuthority).GetField("readers",flags).SetValue(uncertainOwner,1);
   var uncertainAdmission=(IDisposable)Activator.CreateInstance(admissionType,flags,null,new object[]{uncertainOwner,new List<IDisposable>{new Guard()}},null);uncertainOwner.Dispose();Reject(delegate{uncertainAdmission.Dispose();});Reject(delegate{uncertainAdmission.Dispose();});Reject(delegate{uncertainOwner.Dispose();});Check(failing.Closes==1&&(int)typeof(JourneyPackageAuthority).GetField("readers",flags).GetValue(uncertainOwner)==0);
   Console.WriteLine("PASS unknown close stays fenced without second release/counter decrement");
   return 0;
  }catch(Exception e){Console.WriteLine("FAIL "+e.GetType().Name);return 1;}}
 }
}
