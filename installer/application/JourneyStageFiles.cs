// Windows protected-stage primitives. No staging-root selector, ACL retrofit,
// deletion or process control. Host requires ORIGINAL native staging layout.
using System;
using System.Collections.Generic;
using System.IO;
using System.Runtime.InteropServices;
using System.Security.AccessControl;
using Microsoft.Win32.SafeHandles;

namespace CRMF.Installer
{
 internal static class JourneyStageFiles
 {
  static readonly List<List<IDisposable>> quarantine=new List<List<IDisposable>>();
  internal const string PrivateSD="O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)";
  [StructLayout(LayoutKind.Sequential)]struct Times{internal uint Low,High;}
  [StructLayout(LayoutKind.Sequential)]struct Info{internal uint Attributes;internal Times Created,Accessed,Written;internal uint Volume,SizeHigh,SizeLow,Links,IndexHigh,IndexLow;}
  [StructLayout(LayoutKind.Sequential)]struct Attributes{internal int Length;internal IntPtr Descriptor;[MarshalAs(UnmanagedType.Bool)]internal bool Inherit;}
  [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
  [DllImport("kernel32.dll",CharSet=CharSet.Unicode,ExactSpelling=true,SetLastError=true)]static extern SafeFileHandle CreateFileW(string path,uint access,uint share,IntPtr security,uint disposition,uint flags,IntPtr template);
  [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
  [DllImport("kernel32.dll",CharSet=CharSet.Unicode,ExactSpelling=true,SetLastError=true)]static extern bool CreateDirectoryW(string path,ref Attributes security);
  [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
  [DllImport("kernel32.dll",ExactSpelling=true,SetLastError=true)]static extern bool GetFileInformationByHandle(SafeFileHandle file,out Info info);
  internal static InvalidDataException Unconfirmed(){return new InvalidDataException("Protected package unconfirmed; preserve original stage");}
  internal static bool TrustedDescriptor(RawSecurityDescriptor sd,bool own){return TrustedDescriptorMode(sd,own,false);}
  internal static bool TrustedDescriptorMode(RawSecurityDescriptor sd,bool own,bool anchoredProgramData){
   if(sd==null||sd.Owner==null||sd.DiscretionaryAcl==null||sd.DiscretionaryAcl.Count==0||sd.DiscretionaryAcl.Count>64)return false;
   Func<string,bool> trusted=delegate(string sid){return sid=="S-1-5-18"||sid=="S-1-5-32-544"||!own&&sid=="S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464";};
   if(!trusted(sd.Owner.Value)||own&&((sd.ControlFlags&ControlFlags.DiscretionaryAclProtected)==0||sd.DiscretionaryAcl.Count!=2))return false;
   bool system=false,admin=false;
   foreach(GenericAce generic in sd.DiscretionaryAcl){var ace=generic as CommonAce;if(ace==null||ace.AceQualifier!=AceQualifier.AccessAllowed||ace.IsCallback)return false;
    if(!own&&(ace.AceFlags&AceFlags.InheritOnly)!=0)continue;
    string sid=ace.SecurityIdentifier.Value;
    if(own){if(!trusted(sid)||ace.AccessMask!=0x1f01ff||(ace.AceFlags&~(AceFlags.ContainerInherit|AceFlags.ObjectInherit))!=0)return false;if(sid=="S-1-5-18"){if(system)return false;system=true;}else if(sid=="S-1-5-32-544"){if(admin)return false;admin=true;}else return false;}
    else {uint danger=0x500d0152u;if(anchoredProgramData)danger&=~0x112u;if(!trusted(sid)&&(unchecked((uint)ace.AccessMask)&danger)!=0)return false;}
   }
   return !own||system&&admin;
  }
  static void Security(string path,bool directory,bool own){Security(path,directory,own,false);}
  static void Security(string path,bool directory,bool own,bool anchoredProgramData){byte[] bytes=(directory?(FileSystemSecurity)new DirectoryInfo(path).GetAccessControl(AccessControlSections.Owner|AccessControlSections.Access):new FileInfo(path).GetAccessControl(AccessControlSections.Owner|AccessControlSections.Access)).GetSecurityDescriptorBinaryForm();if(!TrustedDescriptorMode(new RawSecurityDescriptor(bytes,0),own,anchoredProgramData))throw Unconfirmed();}
  static SafeFileHandle PinDirectoryMetadata(string path){
   var handle=CreateFileW(path,0x20081,1,IntPtr.Zero,3,0x02200000,IntPtr.Zero);bool ok=false;
   try{Info info;if(handle.IsInvalid||!GetFileInformationByHandle(handle,out info)||(info.Attributes&0x410)!=0x10)throw Unconfirmed();ok=true;return handle;}finally{if(!ok)handle.Dispose();}
  }
  internal static SafeFileHandle PinDirectory(string path,bool own){var handle=PinDirectoryMetadata(path);try{Security(path,true,own);return handle;}catch{handle.Dispose();throw;}}
  // Fixed OS namespace only. Retain ancestry and an OS-owned child BEFORE
  // admitting ProgramData's ordinary create/metadata ACE. Never change an ACL,
  // create a sentinel, traverse Microsoft, or use a recorded boolean as custody.
  internal static List<IDisposable> PinProgramDataParents(){
   var guards=new List<IDisposable>();try{
    string pd=JourneyPackagePlan.ProgramData,volume=Path.GetPathRoot(pd);var drive=new DriveInfo(volume);if(drive.DriveType!=DriveType.Fixed||drive.DriveFormat!="NTFS")throw Unconfirmed();
    string current=volume;guards.Add(PinDirectory(current,false));
    foreach(string part in pd.Substring(volume.Length).Split(Path.DirectorySeparatorChar)){if(part.Length==0)continue;current=Path.Combine(current,part);guards.Add(string.Equals(current,pd,StringComparison.OrdinalIgnoreCase)?PinDirectoryMetadata(current):PinDirectory(current,false));}
    string anchor=Path.Combine(pd,"Microsoft");guards.Add(PinDirectoryMetadata(anchor));
    var owner=new DirectoryInfo(anchor).GetAccessControl(AccessControlSections.Owner).GetOwner(typeof(System.Security.Principal.SecurityIdentifier)).Value;
    if(owner!="S-1-5-18"&&owner!="S-1-5-32-544"&&owner!="S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464")throw Unconfirmed();
    Security(pd,true,false,true);return guards;
   }catch{Close(guards);throw;}
  }
  internal static void CheckFile(FileStream stream,string path){Info info;if(!GetFileInformationByHandle(stream.SafeFileHandle,out info)||(info.Attributes&0x410)!=0||info.Links!=1||info.SizeHigh!=0)throw Unconfirmed();Security(path,false,true);}
  internal static void NewDirectory(string path){var sd=new RawSecurityDescriptor(PrivateSD);byte[] bytes=new byte[sd.BinaryLength];sd.GetBinaryForm(bytes,0);var pin=GCHandle.Alloc(bytes,GCHandleType.Pinned);try{var attributes=new Attributes{Length=Marshal.SizeOf(typeof(Attributes)),Descriptor=pin.AddrOfPinnedObject(),Inherit=false};if(!CreateDirectoryW(path,ref attributes))throw Unconfirmed();}finally{pin.Free();}}
  internal static FileStream NewFile(string path){var sd=new FileSecurity();sd.SetSecurityDescriptorSddlForm("O:BAD:P(A;;FA;;;SY)(A;;FA;;;BA)");return new FileStream(path,FileMode.CreateNew,FileSystemRights.Read|FileSystemRights.Write,FileShare.None,4096,FileOptions.None,sd);}
  internal static FileStream ReadFile(string path){return Existing(path,false);}
  internal static FileStream ExclusiveExisting(string path){return Existing(path,true);}
  static FileStream Existing(string path,bool write){var handle=CreateFileW(path,write?0xc0020000u:0x80020000u,write?0u:1u,IntPtr.Zero,3,0x00200000,IntPtr.Zero);if(handle.IsInvalid){handle.Dispose();throw Unconfirmed();}FileStream stream=null;try{stream=new FileStream(handle,write?FileAccess.ReadWrite:FileAccess.Read);CheckFile(stream,path);return stream;}catch{if(stream!=null)stream.Dispose();else handle.Dispose();throw;}}
  internal static List<IDisposable> PinStage(string assemblyPath){
   string runtime=Path.GetDirectoryName(assemblyPath),stage=Path.GetDirectoryName(runtime),pd=JourneyPackagePlan.ProgramData;
   string name=Path.GetFileName(stage),prefix="CRMF-Loader-Stage-";
   if(Path.GetFileName(runtime)!="runtime"||Path.GetDirectoryName(stage)!=pd||!name.StartsWith(prefix,StringComparison.Ordinal)||name.Length!=prefix.Length+32)throw Unconfirmed();
   foreach(char c in name.Substring(prefix.Length))if(!(c>='0'&&c<='9'||c>='a'&&c<='f'))throw Unconfirmed();
   var guards=new List<IDisposable>();try{
    guards.AddRange(PinProgramDataParents());
    guards.Add(PinDirectory(stage,true));guards.Add(PinDirectory(runtime,true));guards.Add(PinDirectory(Path.Combine(stage,"temp"),true));return guards;
   }catch{Close(guards);throw;}
  }
  internal static void Close(List<IDisposable> guards){bool bad=false;for(int i=guards.Count-1;i>=0;i--)try{guards[i].Dispose();}catch{bad=true;}if(bad){lock(quarantine)quarantine.Add(guards);throw Unconfirmed();}guards.Clear();}
 }
}
