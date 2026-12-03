// LAB SOURCE PROJECTION ONLY. Not Authenticode or publisher authentication.
// Loaded only by build_installer_journey_lab.py, never by production SOURCES.
// The native loader pins the full bundle BEFORE CLR. Callers additionally check
// closed layout, protected descriptors, single links and compiled payload hashes.
using System;
using System.IO;
using System.Text;
using System.Security.Cryptography;
using Microsoft.Win32;
namespace CRMF.Installer {
 internal static class JourneyLabFiles {
  const string MachineSHA256="__LAB_MACHINE_SHA256__";
  static bool MachineMatches(){using(var root=RegistryKey.OpenBaseKey(RegistryHive.LocalMachine,RegistryView.Registry64))using(var key=root.OpenSubKey(@"SOFTWARE\Microsoft\Cryptography",false)){
   if(key==null||key.GetValueKind("MachineGuid")!=RegistryValueKind.String)return false;var value=key.GetValue("MachineGuid") as string;if(value==null||value.Length<32||value.Length>64)return false;
   using(var sha=SHA256.Create())return BitConverter.ToString(sha.ComputeHash(Encoding.UTF8.GetBytes(value.Trim().ToLowerInvariant()))).Replace("-","").ToLowerInvariant()==MachineSHA256;
  }}
  internal static FileStream Acquire(string path,string unusedProductionPin){
   if(unusedProductionPin!=""||!MachineMatches()||String.IsNullOrEmpty(path)||!Path.IsPathRooted(path)||Path.GetFullPath(path)!=path||path.StartsWith(@"\\",StringComparison.Ordinal))throw JourneyStageFiles.Unconfirmed();
   var file=new FileStream(path,FileMode.Open,FileAccess.Read,FileShare.Read);bool ok=false;
   try{JourneyStageFiles.CheckFile(file,path);if(file.Length<1||file.Length>192*1024*1024)throw JourneyStageFiles.Unconfirmed();ok=true;return file;}finally{if(!ok)file.Dispose();}
  }
 }
}
