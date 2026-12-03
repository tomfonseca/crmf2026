// Canonical PUBLIC plan composer. Paths come from Windows known-folder APIs,
// never environment/UI. Values/digests originate in signed embedded metadata.
using System;
using System.Globalization;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;

namespace CRMF.Installer
{
 internal static class JourneyPackagePlan
 {
  [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
  [DllImport("shell32.dll",ExactSpelling=true)]static extern int SHGetKnownFolderPath(ref Guid id,uint flags,IntPtr token,out IntPtr path);
  internal static string KnownFolder(string value){Guid id=new Guid(value);IntPtr pointer;int status=SHGetKnownFolderPath(ref id,0x400,IntPtr.Zero,out pointer);try{if(status!=0||pointer==IntPtr.Zero)throw new InvalidDataException();string path=Marshal.PtrToStringUni(pointer);if(String.IsNullOrEmpty(path)||!Path.IsPathRooted(path)||Path.GetFullPath(path)!=path||path.StartsWith(@"\\",StringComparison.Ordinal))throw new InvalidDataException();return path;}finally{if(pointer!=IntPtr.Zero)Marshal.FreeCoTaskMem(pointer);}}
  internal static string ProgramData {get{return KnownFolder("62AB5D82-FDC1-4DC3-A9DD-070D1D495D97");}}
  internal static string ProgramFiles {get{return KnownFolder("905E63B6-C1BF-494E-B29C-65B732D3D21A");}}
  internal static string Quote(string value){if(value==null)throw new InvalidDataException();var b=new StringBuilder("\"");foreach(char c in value){switch(c){case '"':b.Append("\\\"");break;case '\\':b.Append("\\\\");break;case '<':b.Append("\\u003c");break;case '>':b.Append("\\u003e");break;case '&':b.Append("\\u0026");break;default:if(c<32||Char.IsSurrogate(c))throw new InvalidDataException();b.Append(c);break;}}return b.Append('"').ToString();}
  static void Hash(string s){if(s==null||s.Length!=64)throw new InvalidDataException();foreach(char c in s)if(!(c>='0'&&c<='9'||c>='a'&&c<='f'))throw new InvalidDataException();}
  internal static byte[] Compose(string origin,string version,string updaterHash,string agentHash,string msi,string msiHash,string programData,string programFiles){
   Uri u;if(!Uri.TryCreate(origin,UriKind.Absolute,out u)||u.Scheme!="https"||u.UserInfo!=""||u.Query!=""||u.Fragment!=""||origin!=u.GetLeftPart(UriPartial.Authority))throw new InvalidDataException();
   string[] parts=version.Split('.');if(parts.Length!=3)throw new InvalidDataException();foreach(string part in parts){ushort n;if(!UInt16.TryParse(part,NumberStyles.None,CultureInfo.InvariantCulture,out n)||n.ToString(CultureInfo.InvariantCulture)!=part)throw new InvalidDataException();}
   Hash(updaterHash);Hash(agentHash);Hash(msiHash);
   foreach(string path in new[]{msi,programData,programFiles})if(!Path.IsPathRooted(path)||Path.GetFullPath(path)!=path||path.StartsWith(@"\\",StringComparison.Ordinal)||path.IndexOfAny(new[]{'\0','\r','\n','"'})>=0)throw new InvalidDataException();
   string files=Path.Combine(programFiles,"CRMF");
   string updater="{\"service\":\"CRMFUpdater\",\"executable\":"+Quote(Path.Combine(files,"updater.exe"))+",\"state_root\":"+Quote(Path.Combine(programData,"CRMF-Updater"))+",\"executable_sha256\":"+Quote(updaterHash)+",\"service_sid_type\":0}";
   string agent="{\"service\":\"CRMFAgent\",\"executable\":"+Quote(Path.Combine(files,"versions",version,"agent.exe"))+",\"state_root\":"+Quote(Path.Combine(programData,"CRMF"))+",\"executable_sha256\":"+Quote(agentHash)+",\"service_sid_type\":1}";
   string json="{\"protocol\":\"installer-package/v1\",\"origin\":"+Quote(origin)+",\"version\":"+Quote(version)+",\"actor_root\":"+Quote(Path.Combine(programData,"CRMF-Installer-Journey"))+",\"updater\":"+updater+",\"agent\":"+agent+",\"msi\":"+Quote(msi)+",\"msi_sha256\":"+Quote(msiHash)+"}";
   return new UTF8Encoding(false,true).GetBytes(json);
  }
 }
}
