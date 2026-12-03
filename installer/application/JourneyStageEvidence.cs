// Canonical original native-loader evidence. Evidence binds the admitted bytes
// and stage; it is NOT publisher identity, writer quiescence or replay authority.
using System;
using System.Globalization;
using System.IO;
using System.Security.Cryptography;
using System.Text;

namespace CRMF.Installer
{
 internal static class JourneyStageEvidence
 {
  internal static readonly string[] Names={"CRMF-Setup-WPF-worker.exe","CRMF-Setup-WPF-worker.exe.config","Wpf.Ui.dll","Wpf.Ui.Abstractions.dll","System.Memory.dll","System.Buffers.dll","System.Numerics.Vectors.dll","System.Runtime.CompilerServices.Unsafe.dll"};
  internal static string Fingerprint(long[] sizes,string[] hashes){
   if(sizes==null||hashes==null||sizes.Length!=8||hashes.Length!=8)throw JourneyStageFiles.Unconfirmed();long total=0;var rows=new StringBuilder("CRMF-WPF-EMBEDDED-BUNDLE/v1\0");
   for(int i=0;i<8;i++){string hash=hashes[i];if(sizes[i]<1||sizes[i]>64*1024*1024||hash==null||hash.Length!=64)throw JourneyStageFiles.Unconfirmed();foreach(char c in hash)if(!(c>='0'&&c<='9'||c>='a'&&c<='f'))throw JourneyStageFiles.Unconfirmed();total+=sizes[i];rows.Append(Names[i]).Append('\0').Append(sizes[i].ToString(CultureInfo.InvariantCulture)).Append('\0').Append(hash).Append('\n');}
   if(total>128*1024*1024)throw JourneyStageFiles.Unconfirmed();using(var sha=SHA256.Create())return BitConverter.ToString(sha.ComputeHash(Encoding.UTF8.GetBytes(rows.ToString()))).Replace("-","").ToLowerInvariant();
  }
  internal static string Report(long[] sizes,string[] hashes){string digest=Fingerprint(sizes,hashes);long total=0;foreach(long size in sizes)total+=size;return "{\"files\":8,\"bytes\":"+total.ToString(CultureInfo.InvariantCulture)+",\"bundle_sha256\":"+JourneyPackagePlan.Quote(digest)+"}";}
  internal static byte[] Admission(string stage,string report){return Encoding.UTF8.GetBytes("{\"schema_version\":1,\"attempt_directory\":"+JourneyPackagePlan.Quote(stage)+",\"bundle\":"+report+"}\n");}
  internal static byte[] Sealed(string report){return Encoding.UTF8.GetBytes("{\"schema_version\":1,\"bundle\":"+report+"}\n");}
  internal static FileStream Guard(string path,byte[] expected){
   if(expected==null||expected.Length>4096)throw JourneyStageFiles.Unconfirmed();var file=JourneyStageFiles.ReadFile(path);bool ok=false;try{if(file.Length!=expected.Length)throw JourneyStageFiles.Unconfirmed();foreach(byte b in expected)if(file.ReadByte()!=b)throw JourneyStageFiles.Unconfirmed();ok=true;return file;}finally{if(!ok)file.Dispose();}
  }
 }
}
