// Read-only regression: native MSI verification, never msiexec/install/actions.
using System;using System.IO;using System.Runtime.InteropServices;using System.Security.Cryptography;
internal static class MsiPayloadReadTest {
 [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
 [DllImport("msi.dll",CharSet=CharSet.Unicode,ExactSpelling=true)]static extern uint MsiVerifyPackageW(string path);
 static int Main(string[] args){
  string source=Path.GetFullPath(args[0]),directory=Path.GetFullPath(args[1]);Directory.CreateDirectory(directory);
  string expected;using(var file=File.OpenRead(source))using(var h=SHA256.Create())expected=BitConverter.ToString(h.ComputeHash(file)).Replace("-","").ToLowerInvariant();
  uint baseline=MsiVerifyPackageW(source),guarded;
  using(var input=File.OpenRead(source))using(var guard=MsiPayload.ExtractVerified(input,Path.Combine(directory,"guarded.msi"),expected))guarded=MsiVerifyPackageW(guard.Name);
  bool rejected=false;try{using(var input=File.OpenRead(source))using(var guard=MsiPayload.ExtractVerified(input,Path.Combine(directory,"bad.msi"),new string('0',64))){} }catch(InvalidDataException){rejected=true;}
  Console.WriteLine("{\"baseline\":"+baseline+",\"guard_held\":"+guarded+",\"corrupt_hash_rejected\":"+rejected.ToString().ToLowerInvariant()+",\"installation_called\":false}");
  return baseline==0&&guarded==0&&rejected?0:1;
 }
}
