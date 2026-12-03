using System;
using System.IO;
using System.Security.Cryptography;

// Shared extraction seam for both bootstraps. The returned guard pins the
// verified source against write/delete while Windows Installer reads it.
internal static class MsiPayload {
 internal static FileStream ExtractVerified(Stream source,string path,string expectedHash){
  // A writable handle, even when sharing reads, causes native MSI error 1619.
  // Close it before native readers; retain only a non-writable immutable guard.
  using(var output=new FileStream(path,FileMode.CreateNew,FileAccess.Write,FileShare.None)){source.CopyTo(output);output.Flush(true);}
  var guard=new FileStream(path,FileMode.Open,FileAccess.Read,FileShare.Read);
  try {
   using(var hash=SHA256.Create())if(BitConverter.ToString(hash.ComputeHash(guard)).Replace("-","").ToLowerInvariant()!=expectedHash)throw new InvalidDataException("Integridade do MSI não confirmada.");
   guard.Position=0;return guard;
  }catch{guard.Dispose();throw;}
 }
}
