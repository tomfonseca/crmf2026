// Operator-run diagnostics only: reads the preserved local installation attempt.
// NEVER installs, repairs, deletes, changes ACLs, starts a service or contacts ERP.
using System;using System.Collections.Generic;using System.IO;using System.Reflection;using System.Runtime.InteropServices;using System.Security.Cryptography;using System.Security.Principal;using System.Text;using System.Text.RegularExpressions;using System.Web.Script.Serialization;using System.Windows.Forms;using Microsoft.Win32;
internal static class InstallTestDiagnostics {
 static readonly JavaScriptSerializer Json=new JavaScriptSerializer{MaxJsonLength=16384,RecursionLimit=8};
 [DefaultDllImportSearchPaths(DllImportSearchPath.System32)][DllImport("msi.dll",CharSet=CharSet.Unicode,ExactSpelling=true)]static extern uint MsiVerifyPackageW(string path);
 [DefaultDllImportSearchPaths(DllImportSearchPath.System32)][DllImport("msi.dll",CharSet=CharSet.Unicode,ExactSpelling=true)]static extern uint MsiOpenDatabaseW(string path,IntPtr mode,out uint handle);
 [DefaultDllImportSearchPaths(DllImportSearchPath.System32)][DllImport("msi.dll",CharSet=CharSet.Unicode,ExactSpelling=true)]static extern uint MsiDatabaseOpenViewW(uint database,string query,out uint view);
 [DefaultDllImportSearchPaths(DllImportSearchPath.System32)][DllImport("msi.dll",ExactSpelling=true)]static extern uint MsiViewExecute(uint view,uint record);
 [DefaultDllImportSearchPaths(DllImportSearchPath.System32)][DllImport("msi.dll",ExactSpelling=true)]static extern uint MsiViewFetch(uint view,out uint record);
 [DefaultDllImportSearchPaths(DllImportSearchPath.System32)][DllImport("msi.dll",CharSet=CharSet.Unicode,ExactSpelling=true)]static extern uint MsiRecordGetStringW(uint record,uint field,StringBuilder value,ref uint length);
 [DefaultDllImportSearchPaths(DllImportSearchPath.System32)][DllImport("msi.dll",ExactSpelling=true)]static extern uint MsiCloseHandle(uint handle);
 [DefaultDllImportSearchPaths(DllImportSearchPath.System32)][DllImport("msi.dll",CharSet=CharSet.Unicode,ExactSpelling=true)]static extern int MsiQueryProductStateW(string product);
 static bool Exists(string path){try{File.GetAttributes(path);return true;}catch(FileNotFoundException){return false;}catch(DirectoryNotFoundException){return false;}}
 static void NoReparse(string path){for(var d=new DirectoryInfo(path);d!=null;d=d.Parent)if(Exists(d.FullName)&&(File.GetAttributes(d.FullName)&FileAttributes.ReparsePoint)!=0)throw new InvalidDataException("Caminho redirecionado; nenhuma leitura de conteúdo autorizada.");}
 static object Fields(string path,string[] names){NoReparse(path);if(new FileInfo(path).Length>8192)throw new InvalidDataException("Journal excedeu o limite.");var data=Json.DeserializeObject(File.ReadAllText(path,Encoding.UTF8)) as Dictionary<string,object>;if(data==null)throw new InvalidDataException();var result=new Dictionary<string,object>();foreach(var name in names)if(data.ContainsKey(name))result[name]=data[name];return result;}
 static string ProductCode(string path){
  uint db,view=0,record=0;if(MsiOpenDatabaseW(path,IntPtr.Zero,out db)!=0)throw new InvalidDataException("Banco MSI não abriu em modo somente leitura.");
  try{if(MsiDatabaseOpenViewW(db,"SELECT `Value` FROM `Property` WHERE `Property`='ProductCode'",out view)!=0||MsiViewExecute(view,0)!=0||MsiViewFetch(view,out record)!=0)throw new InvalidDataException("ProductCode não confirmado.");var text=new StringBuilder(128);uint length=127;if(MsiRecordGetStringW(record,1,text,ref length)!=0)throw new InvalidDataException();Guid id;if(!Guid.TryParseExact(text.ToString(),"B",out id))throw new InvalidDataException();return text.ToString();}
  finally{if(record!=0)MsiCloseHandle(record);if(view!=0)MsiCloseHandle(view);MsiCloseHandle(db);}
 }
 [STAThread]static int Main(string[] args){
  Dictionary<string,object> expected;using(var s=Assembly.GetExecutingAssembly().GetManifestResourceStream("expected.json"))using(var r=new StreamReader(s))expected=Json.DeserializeObject(r.ReadToEnd()) as Dictionary<string,object>;
  if(args.Length==1&&args[0]=="--self-test"){foreach(var arch in new[]{"amd64","386"})if(!Regex.IsMatch((string)expected[arch],"^[a-f0-9]{64}$"))return 1;Console.WriteLine("{\"diagnostic_metadata\":true,\"host_inspected\":false}");return 0;}if(args.Length!=0)return 2;
  var result=new Dictionary<string,object>{{"mode","read-only-installation-diagnostics"},{"at",DateTime.UtcNow.ToString("o")},{"installation_or_repair_called",false},{"acl_changed",false},{"service_started",false},{"erp_contacted",false}};
  try{
   if(!new WindowsPrincipal(WindowsIdentity.GetCurrent()).IsInRole(WindowsBuiltInRole.Administrator))throw new InvalidDataException("Elevação administrativa não confirmada.");
   string data=Environment.GetFolderPath(Environment.SpecialFolder.CommonApplicationData),root=Path.Combine(data,"CRMF-InstallTest");NoReparse(data);NoReparse(root);
   result["journal_exists"]=Exists(root);result["original_state_exists"]=Exists(Path.Combine(data,"CRMF"));result["binaries_exist"]=Exists(Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles),"CRMF"));
   string other=Environment.GetFolderPath(Environment.SpecialFolder.ProgramFilesX86);result["other_binaries_exist"]=other!=""&&Exists(Path.Combine(other,"CRMF"));
   using(var key=Registry.LocalMachine.OpenSubKey(@"SYSTEM\CurrentControlSet\Services\CRMFAgent"))result["service_exists"]=key!=null;
   var attempts=new List<object>();result["attempts"]=attempts;
   if(Exists(root)){
    result["journal_sddl"]=Directory.GetAccessControl(root).GetSecurityDescriptorSddlForm(System.Security.AccessControl.AccessControlSections.Access|System.Security.AccessControl.AccessControlSections.Owner);
    result["root_entries"]=Array.ConvertAll(Directory.GetFileSystemEntries(root),Path.GetFileName);
    foreach(var dir in Directory.GetDirectories(root)){
     NoReparse(dir);if(!Regex.IsMatch(Path.GetFileName(dir),"^[a-f0-9]{32}$"))throw new InvalidDataException("Diretório de tentativa inesperado; preservar.");
     var a=new Dictionary<string,object>{{"directory",dir},{"entries",Array.ConvertAll(Directory.GetFileSystemEntries(dir),Path.GetFileName)}};attempts.Add(a);
     a["attempt"]=Fields(Path.Combine(dir,"attempt.json"),new[]{"mode","arch","version","at","service_start_allowed"});
     if(Exists(Path.Combine(dir,"msi-result.json")))a["msi_result"]=Fields(Path.Combine(dir,"msi-result.json"),new[]{"exit_code"});
     string msi=Path.Combine(dir,"agent.msi");NoReparse(msi);
     using(var file=new FileStream(msi,FileMode.Open,FileAccess.Read,FileShare.Read)){
      using(var hash=SHA256.Create())a["msi_sha256"]=BitConverter.ToString(hash.ComputeHash(file)).Replace("-","").ToLowerInvariant();
      string arch=Environment.Is64BitOperatingSystem?"amd64":"386";bool matched=(string)a["msi_sha256"]==(string)expected[arch];a["expected_payload"]=matched;
      if(matched){a["msi_verify_code"]=MsiVerifyPackageW(msi);string product=ProductCode(msi);a["product_code"]=product;a["product_state"]=MsiQueryProductStateW(product);}
     }
    }
   }
  }catch(Exception e){result["diagnostic_error"]=e.GetType().Name+": "+e.Message;}
  try{
   string output=Path.Combine(AppDomain.CurrentDomain.BaseDirectory,"diagnostico-"+DateTime.UtcNow.ToString("yyyyMMddTHHmmssZ")+"-"+Guid.NewGuid().ToString("N")+".json");
   using(var f=new FileStream(output,FileMode.CreateNew,FileAccess.Write,FileShare.None)){byte[] bytes=Encoding.UTF8.GetBytes(Json.Serialize(result));f.Write(bytes,0,bytes.Length);f.Flush(true);}
   MessageBox.Show("Diagnóstico salvo, sem reinstalar, limpar, alterar permissões ou iniciar serviço.\n\n"+output+"\n\nFeche esta janela e informe no chat: diagnóstico concluído. Não execute novamente o instalador.","CRMF — diagnóstico somente leitura");return result.ContainsKey("diagnostic_error")?1:0;
  }catch{MessageBox.Show("Não foi possível salvar o relatório. Nada foi reinstalado ou reparado. Informe esta mensagem.","CRMF");return 1;}
 }
}
