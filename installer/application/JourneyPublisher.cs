// Same primary-signer/leaf-DER policy as internal/setuppublisher. No trust-store
// changes, subject/SPKI/PKCS#7 fallback or unsigned/LAB admission. Empty pin fails
// BEFORE path resolution. Pin is generated from reviewed source, not argv/env.
using System;
using System.IO;
using System.Runtime.InteropServices;
using System.Security.Cryptography;

namespace CRMF.Installer
{
 internal static class JourneyPublisher
 {
  [StructLayout(LayoutKind.Sequential,CharSet=CharSet.Unicode)]struct FileInfo {internal uint Size;[MarshalAs(UnmanagedType.LPWStr)]internal string Path;internal IntPtr Handle,Subject;}
  [StructLayout(LayoutKind.Sequential)]struct Settings{internal uint Size,Index,Flags,SecondaryCount,VerifiedIndex;internal IntPtr Policy;}
  [StructLayout(LayoutKind.Sequential)]struct Data{internal uint Size;internal IntPtr Policy,SIP;internal uint UI,Revocation,Choice;internal IntPtr File;internal uint Action;internal IntPtr State,URL;internal uint Flags,Context;internal IntPtr Signatures;}
  [StructLayout(LayoutKind.Sequential)]struct FileTime{internal uint Low,High;}
  [StructLayout(LayoutKind.Sequential)]struct Signer{internal uint Size;internal FileTime Time;internal uint Count;internal IntPtr Certificates;internal uint Type;internal IntPtr Info;internal uint Error,CounterCount;internal IntPtr Counters,Chain;}
  [StructLayout(LayoutKind.Sequential)]struct Certificate{internal uint Size;internal IntPtr Context;internal uint Commercial,Root,SelfSigned,Test,RevokedReason,Confidence,Error;internal IntPtr TrustList;internal uint ListSigner;internal IntPtr CTL;internal uint CTLError,Cyclic;internal IntPtr ChainElement;}
  [StructLayout(LayoutKind.Sequential)]struct CertContext{internal uint Encoding;internal IntPtr Encoded;internal uint Length;internal IntPtr Info,Store;}
  [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
  [DllImport("wintrust.dll",ExactSpelling=true)]static extern int WinVerifyTrust(IntPtr window,ref Guid action,ref Data data);
  [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
  [DllImport("wintrust.dll",ExactSpelling=true)]static extern IntPtr WTHelperProvDataFromStateData(IntPtr state);
  [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
  [DllImport("wintrust.dll",ExactSpelling=true)]static extern IntPtr WTHelperGetProvSignerFromChain(IntPtr provider,uint index,bool counter,uint counterIndex);
  static InvalidDataException Bad(){return new InvalidDataException("Setup publisher unconfirmed");}
  internal static FileStream Acquire(string path,string sourceCompiledPin){
   // Call sites pass ONLY generated readonly package constant, never input.
   if(sourceCompiledPin==null||sourceCompiledPin.Length!=64||sourceCompiledPin.Trim('0')=="")throw Bad();
   foreach(char c in sourceCompiledPin)if(!((c>='0'&&c<='9')||(c>='a'&&c<='f')))throw Bad();
   if(String.IsNullOrEmpty(path)||!Path.IsPathRooted(path)||Path.GetFullPath(path)!=path||path.StartsWith(@"\\",StringComparison.Ordinal))throw Bad();
   var stream=new FileStream(path,FileMode.Open,FileAccess.Read,FileShare.Read);
   bool ok=false;try{if((File.GetAttributes(path)&FileAttributes.ReparsePoint)!=0||stream.Length<1||stream.Length>192*1024*1024)throw Bad();Verify(stream,path,sourceCompiledPin);ok=true;return stream;}finally{if(!ok)stream.Dispose();}
  }
  static void Verify(FileStream stream,string path,string pin){
   FileInfo file=new FileInfo{Size=(uint)Marshal.SizeOf(typeof(FileInfo)),Path=path,Handle=stream.SafeFileHandle.DangerousGetHandle()};
   Settings settings=new Settings{Size=(uint)Marshal.SizeOf(typeof(Settings)),Index=0,Flags=1};
   IntPtr fp=Marshal.AllocHGlobal(Marshal.SizeOf(file)),sp=IntPtr.Zero;bool fileReady=false;
   var action=new Guid("00AAC56B-CD44-11d0-8CC2-00C04FC295EE");var data=new Data();bool verified=false,closed=false;
   try{
    Marshal.StructureToPtr(file,fp,false);fileReady=true;sp=Marshal.AllocHGlobal(Marshal.SizeOf(settings));Marshal.StructureToPtr(settings,sp,false);
    data=new Data{Size=(uint)Marshal.SizeOf(typeof(Data)),UI=2,Revocation=1,Choice=1,File=fp,Action=1,Flags=0x3080,Signatures=sp};
    if(WinVerifyTrust(new IntPtr(-1),ref action,ref data)!=0||data.State==IntPtr.Zero)throw Bad();
    settings=(Settings)Marshal.PtrToStructure(sp,typeof(Settings));if(settings.VerifiedIndex!=0)throw Bad();
    IntPtr provider=WTHelperProvDataFromStateData(data.State);if(provider==IntPtr.Zero)throw Bad();
    IntPtr signerPointer=WTHelperGetProvSignerFromChain(provider,0,false,0);if(signerPointer==IntPtr.Zero)throw Bad();
    Signer signer=(Signer)Marshal.PtrToStructure(signerPointer,typeof(Signer));if(signer.Size!=Marshal.SizeOf(typeof(Signer))||signer.Type!=0||signer.Error!=0||signer.Count==0||signer.Count>32||signer.Certificates==IntPtr.Zero)throw Bad();
    Certificate cert=(Certificate)Marshal.PtrToStructure(signer.Certificates,typeof(Certificate));if(cert.Size!=Marshal.SizeOf(typeof(Certificate))||cert.Error!=0||cert.RevokedReason!=0||cert.Cyclic!=0||cert.Context==IntPtr.Zero)throw Bad();
    CertContext leaf=(CertContext)Marshal.PtrToStructure(cert.Context,typeof(CertContext));if((leaf.Encoding&1)==0||leaf.Length==0||leaf.Length>65536||leaf.Encoded==IntPtr.Zero)throw Bad();
    byte[] der=new byte[leaf.Length];try{Marshal.Copy(leaf.Encoded,der,0,der.Length);using(var sha=SHA256.Create()){string actual=BitConverter.ToString(sha.ComputeHash(der)).Replace("-","").ToLowerInvariant();if(actual!=pin)throw Bad();}}finally{Array.Clear(der,0,der.Length);}
    verified=true;
   }finally{
    try{if(data.Size!=0){data.Action=2;closed=WinVerifyTrust(new IntPtr(-1),ref action,ref data)==0;}}finally{if(fileReady)Marshal.DestroyStructure(fp,typeof(FileInfo));Marshal.FreeHGlobal(fp);if(sp!=IntPtr.Zero)Marshal.FreeHGlobal(sp);GC.KeepAlive(stream);}
   }
   if(!verified||!closed)throw Bad();
  }
 }
}
