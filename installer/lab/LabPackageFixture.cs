// Read-only LAB build fixture, NOT included in installer SOURCES/resources.
using System;
using System.Reflection;
namespace CRMF.Installer {
 internal static class LabPackageFixture {
  static int Main(string[] args){
   if(args.Length!=1)return 2;
   var method=typeof(JourneyLabFiles).GetMethod("MachineMatches",BindingFlags.NonPublic|BindingFlags.Static);
   if(method==null||!((bool)method.Invoke(null,null)))return 3;
   byte[] plan=JourneyPackagePlan.Compose(JourneyPackageData.Origin,JourneyPackageData.Version,JourneyPackageData.UpdaterHash,JourneyPackageData.AgentHash,args[0],JourneyPackageData.MSIHash,JourneyPackagePlan.ProgramData,JourneyPackagePlan.ProgramFiles);
   using(var stdout=Console.OpenStandardOutput())stdout.Write(plan,0,plan.Length);
   return 0;
  }
 }
}
