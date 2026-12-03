// Separate, explicitly unsigned LAB entry point. No configuration, pairing,
// credentials, agent execution, service start, network or production trust override.
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Drawing;
using System.IO;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Text.RegularExpressions;
using System.Security.AccessControl;
using System.Security.Cryptography;
using System.Security.Principal;
using System.ServiceProcess;
using System.Text;
using System.Threading.Tasks;
using System.Web.Script.Serialization;
using System.Windows.Forms;
using Microsoft.Win32;

internal static class LocalInstallTest {
 internal static readonly JavaScriptSerializer Json=new JavaScriptSerializer{MaxJsonLength=16384,RecursionLimit=8};
 internal static Dictionary<string,object> Meta;
 internal static string Arch { get { return Environment.Is64BitOperatingSystem?"amd64":"386"; } }
 internal static string Value(string key){return (string)Meta[key];}
 internal static Stream Resource(string name){var s=Assembly.GetExecutingAssembly().GetManifestResourceStream(name);if(s==null)throw new InvalidDataException();return s;}
 internal static string Hash(Stream s){using(var h=SHA256.Create())return BitConverter.ToString(h.ComputeHash(s)).Replace("-","").ToLowerInvariant();}
 internal static bool Fresh(bool service,bool state,bool binaries,bool otherBinaries,bool journal){return !(service||state||binaries||otherBinaries||journal);}
 internal static bool CanResume(bool service,bool state,bool binaries,bool other,bool matches,int prior,int verified,int product){return !(service||state||binaries||other)&&matches&&prior==1619&&verified==0&&product==-1;}
 [DefaultDllImportSearchPaths(DllImportSearchPath.System32)][DllImport("msi.dll",CharSet=CharSet.Unicode,ExactSpelling=true)]internal static extern uint MsiVerifyPackageW(string path);
 [DefaultDllImportSearchPaths(DllImportSearchPath.System32)][DllImport("msi.dll",CharSet=CharSet.Unicode,ExactSpelling=true)]internal static extern int MsiQueryProductStateW(string product);
 [STAThread] static int Main(string[] args){
  try {
   using(var s=Resource("test.json"))using(var reader=new StreamReader(s))Meta=(Dictionary<string,object>)Json.DeserializeObject(reader.ReadToEnd());
   if(Value("mode")!="local-installation-test"||(bool)Meta["signed"]||(bool)Meta["production_approved"])throw new InvalidDataException();
   if(args.Length==1&&args[0]=="--self-test"){
    foreach(var a in new[]{"amd64","386"})using(var s=Resource(a+".msi"))if(Hash(s)!=Value(a+"_msi_sha256"))return 1;
    for(int flags=0;flags<32;flags++)if(Fresh((flags&1)!=0,(flags&2)!=0,(flags&4)!=0,(flags&8)!=0,(flags&16)!=0)!=(flags==0))return 1;
    int cases=0;foreach(int prior in new[]{1619,0,1603})foreach(int verified in new[]{0,1619,1620})foreach(int product in new[]{-1,2,5})for(int flags=0;flags<32;flags++){bool matches=(flags&16)==0;bool actual=CanResume((flags&1)!=0,(flags&2)!=0,(flags&4)!=0,(flags&8)!=0,matches,prior,verified,product);if(actual!=(flags==0&&prior==1619&&verified==0&&product==-1))return 1;cases++;}
    Console.WriteLine("{\"embedded_msi_hashes\":true,\"fresh_install_guards\":32,\"resume_guard_cases\":"+cases+",\"installed\":false}");return 0;
   }
   if(args.Length!=0)return 2;
   if(Environment.OSVersion.Version.Major<10){MessageBox.Show("Requer Windows 10/11 ou Windows Server 2016 ou posterior.","CRMF — teste local");return 2;}
   Application.EnableVisualStyles();Application.SetCompatibleTextRenderingDefault(false);
   Application.Run(new InstallTestForm());return 0;
  } catch {if(args.Length==0)MessageBox.Show("Pacote não confirmado. Nada deve ser reinstalado ou apagado. Preserve o estado e informe o erro.","CRMF — teste local");return 1;}
 }
}
internal sealed class InstallTestForm:Form {
 readonly Button install=new Button(),check=new Button();readonly TextBox consent=new TextBox(),report=new TextBox();
 readonly string data=Environment.GetFolderPath(Environment.SpecialFolder.CommonApplicationData);
 readonly string program=Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles);
 readonly string otherProgram=Environment.GetFolderPath(Environment.SpecialFolder.ProgramFilesX86);
 bool busy,attempted,installed;string work;
 bool IsResume {get{return LocalInstallTest.Meta.ContainsKey("resume_1619");}}
 string Acknowledgement {get{return IsResume?"RETOMAR TESTE 1619":"INSTALAR TESTE LOCAL";}}
 Dictionary<string,object> ResumeSpec {get{return (Dictionary<string,object>)LocalInstallTest.Meta["resume_1619"];}}
 string StateRoot {get{return Path.Combine(data,"CRMF");}}
 string JournalRoot {get{return Path.Combine(data,"CRMF-InstallTest");}}
 string BinaryRoot {get{return Path.Combine(program,"CRMF");}}
 string AgentPath {get{return Path.Combine(BinaryRoot,"versions",LocalInstallTest.Value("version"),"agent.exe");}}
 internal InstallTestForm(){
  Text=IsResume?"CRMF — RETOMADA ASSISTIDA 1619 — NÃO É PRODUÇÃO":"CRMF — TESTE LOCAL DE INSTALAÇÃO — NÃO É PRODUÇÃO";ClientSize=new Size(780,620);MinimumSize=new Size(700,600);StartPosition=FormStartPosition.CenterScreen;AutoScaleMode=AutoScaleMode.Dpi;
  var layout=new TableLayoutPanel{Dock=DockStyle.Fill,Padding=new Padding(20),ColumnCount=1,RowCount=7};layout.ColumnStyles.Add(new ColumnStyle(SizeType.Percent,100));Controls.Add(layout);
  layout.Controls.Add(new Label{Text="LABORATÓRIO SEM ASSINATURA DIGITAL",ForeColor=Color.DarkRed,AutoSize=true,Font=new Font(SystemFonts.DefaultFont,FontStyle.Bold)});
  layout.Controls.Add(new Label{Text="Instala somente arquivos e CRMFAgent PARADO, com início Manual. Não configura ERP, não pede senhas, não pareia e não coleta. Não reinicia o Windows. Se houver instalação/dados anteriores, recusa prosseguir. Não desative proteções do Windows para executar este teste.",AutoSize=true,MaximumSize=new Size(720,0),Margin=new Padding(0,12,0,12)});
  layout.Controls.Add(new Label{Text="Após conferir o pacote e o aviso, digite: "+Acknowledgement,AutoSize=true});
  consent.Dock=DockStyle.Top;layout.Controls.Add(consent);
  install.Text=IsResume?"Retomar tentativa 1619 (serviço permanecerá parado)":"Instalar teste local (serviço permanecerá parado)";install.AutoSize=true;install.Enabled=false;layout.Controls.Add(install);
  check.Text="Conferir instalação desta execução";check.AutoSize=true;check.Enabled=false;layout.Controls.Add(check);
  report.Multiline=true;report.ReadOnly=true;report.ScrollBars=ScrollBars.Vertical;report.Dock=DockStyle.Fill;layout.Controls.Add(report);layout.RowStyles.Add(new RowStyle(SizeType.AutoSize));layout.RowStyles.Add(new RowStyle(SizeType.AutoSize));layout.RowStyles.Add(new RowStyle(SizeType.AutoSize));layout.RowStyles.Add(new RowStyle(SizeType.AutoSize));layout.RowStyles.Add(new RowStyle(SizeType.AutoSize));layout.RowStyles.Add(new RowStyle(SizeType.AutoSize));layout.RowStyles.Add(new RowStyle(SizeType.Percent,100));
  report.Text="Pacote "+LocalInstallTest.Value("version")+" / "+LocalInstallTest.Arch+". Ainda não foi instalado.\r\nEste teste NÃO valida DPAPI, credenciais, pareamento, coleta ou funcionamento após reboot.\r\n";
  if(IsResume)report.AppendText("RETOMADA ASSISTIDA: preserva o MSI e o journal originais; apenas uma nova chamada explícita após verificar 1619, ausência de instalação e pacote íntegro.\r\n");
  consent.TextChanged+=delegate{install.Enabled=!busy&&!attempted&&consent.Text==Acknowledgement;};
  install.Click+=async delegate{await Work(Install,true);};check.Click+=async delegate{await Work(Verify,false);};
  FormClosing+=delegate(object sender,FormClosingEventArgs e){if(busy){e.Cancel=true;MessageBox.Show("Aguarde a operação terminar. Não repita a instalação nem reinicie o PC.","CRMF");}};
 }
 static bool Exists(string path){try{File.GetAttributes(path);return true;}catch(FileNotFoundException){return false;}catch(DirectoryNotFoundException){return false;}}
 static void NoReparse(string path){for(var d=new DirectoryInfo(path);d!=null;d=d.Parent)if(Exists(d.FullName)&&(File.GetAttributes(d.FullName)&FileAttributes.ReparsePoint)!=0)throw new InvalidDataException("Caminho redirecionado; preserve e inspecione.");}
 static bool ServiceExists(){using(var key=Registry.LocalMachine.OpenSubKey(@"SYSTEM\CurrentControlSet\Services\CRMFAgent"))return key!=null;}
 void FreshInstall(){
  NoReparse(data);NoReparse(program);if(otherProgram!="")NoReparse(otherProgram);
  if(!LocalInstallTest.Fresh(ServiceExists(),Exists(StateRoot),Exists(BinaryRoot),otherProgram!=""&&Exists(Path.Combine(otherProgram,"CRMF")),Exists(JournalRoot)))throw new InvalidDataException("Instalação, dados ou tentativa anterior encontrados. Nada será adotado, apagado ou reparado. Preserve o estado.");
 }
 void Log(string text){Invoke(new Action(delegate{report.AppendText(text+"\r\n");}));}
 async Task Work(Action action,bool writing){
  if(busy)return;busy=true;if(writing)attempted=true;install.Enabled=false;check.Enabled=false;consent.Enabled=false;
  try{await Task.Run(action);}catch(Exception error){installed=false;Log("NÃO CONFIRMADO: "+error.Message+"\r\nPreserve os arquivos. Não reinstale, não inicie o serviço e não apague pastas. Envie o texto desta tela para orientação.");}
  finally{busy=false;check.Enabled=installed;}
 }
 static DirectorySecurity PrivateDirectory(){var security=new DirectorySecurity();security.SetAccessRuleProtection(true,false);foreach(var sid in new[]{WellKnownSidType.LocalSystemSid,WellKnownSidType.BuiltinAdministratorsSid})security.AddAccessRule(new FileSystemAccessRule(new SecurityIdentifier(sid,null),FileSystemRights.FullControl,InheritanceFlags.ContainerInherit|InheritanceFlags.ObjectInherit,PropagationFlags.None,AccessControlType.Allow));return security;}
 void Save(string name,object result){using(var f=new FileStream(Path.Combine(work,name),FileMode.CreateNew,FileAccess.Write,FileShare.None)){var bytes=Encoding.UTF8.GetBytes(LocalInstallTest.Json.Serialize(result));f.Write(bytes,0,bytes.Length);f.Flush(true);}}
 void Install(){
  if(!new WindowsPrincipal(WindowsIdentity.GetCurrent()).IsInRole(WindowsBuiltInRole.Administrator))throw new InvalidDataException("Elevação administrativa não confirmada.");
  if(IsResume){Resume1619();return;}
  FreshInstall();
  // Atomic fixed-name lock prevents concurrent installers and blind retries,
  // including a crash before msiexec. It intentionally survives uninstall.
  Directory.CreateDirectory(JournalRoot,PrivateDirectory());
  using(var gate=new FileStream(Path.Combine(JournalRoot,"attempt.lock"),FileMode.CreateNew,FileAccess.Write,FileShare.None)){
   gate.Flush(true);work=Path.Combine(JournalRoot,Guid.NewGuid().ToString("N"));Directory.CreateDirectory(work,PrivateDirectory());
   Save("attempt.json",new{mode="local-installation-test",arch=LocalInstallTest.Arch,version=LocalInstallTest.Value("version"),at=DateTime.UtcNow.ToString("o"),service_start_allowed=false});
   string path=Path.Combine(work,"agent.msi");
   using(var source=LocalInstallTest.Resource(LocalInstallTest.Arch+".msi"))using(var guard=MsiPayload.ExtractVerified(source,path,LocalInstallTest.Value(LocalInstallTest.Arch+"_msi_sha256"))){
    RunMsi(path,"msi-result.json");
   }
   Verify();installed=true;
  }
 }
 void RunMsi(string path,string resultName){
  // No credentials, transforms, network, start or reboot; no automatic retry.
  var info=new ProcessStartInfo(Path.Combine(Environment.SystemDirectory,"msiexec.exe"),"/i \""+path+"\" /passive /norestart REBOOT=ReallySuppress"){UseShellExecute=false,WorkingDirectory=work};
  using(var process=Process.Start(info)){process.WaitForExit();Save(resultName,new{exit_code=process.ExitCode});if(process.ExitCode!=0)throw new InvalidDataException("MSI retornou "+process.ExitCode+". Não reinicie nem repita; preserve o relatório.");}
 }
 static Dictionary<string,object> ReadJournal(string path){NoReparse(path);if(new FileInfo(path).Length>8192)throw new InvalidDataException("Journal inválido; preservar.");return (Dictionary<string,object>)LocalInstallTest.Json.DeserializeObject(File.ReadAllText(path,Encoding.UTF8));}
 static void ExactEntries(string directory,string[] expected){var actual=new HashSet<string>(Array.ConvertAll(Directory.GetFileSystemEntries(directory),Path.GetFileName),StringComparer.Ordinal);if(!actual.SetEquals(expected))throw new InvalidDataException("Tentativa mudou ou já houve retomada; preservar, sem repetição.");}
 void CleanHost(){
  NoReparse(data);NoReparse(program);if(otherProgram!="")NoReparse(otherProgram);
  if(!LocalInstallTest.Fresh(ServiceExists(),Exists(StateRoot),Exists(BinaryRoot),otherProgram!=""&&Exists(Path.Combine(otherProgram,"CRMF")),false))throw new InvalidDataException("Estado local divergiu do diagnóstico. Preservar; não retomar.");
 }
 void Resume1619(){
  var spec=ResumeSpec;string id=(string)spec["attempt_id"];
  if(!Regex.IsMatch(id,"^[a-f0-9]{32}$")||(string)spec["arch"]!=LocalInstallTest.Arch||(string)spec["version"]!=LocalInstallTest.Value("version"))throw new InvalidDataException("Retomada não pertence a este pacote/arquitetura.");
  Guid product;if(!Guid.TryParseExact((string)spec["product_code"],"B",out product))throw new InvalidDataException();
  CleanHost();NoReparse(JournalRoot);work=Path.Combine(JournalRoot,id);NoReparse(work);
  var acl=Directory.GetAccessControl(JournalRoot);string owner=((SecurityIdentifier)acl.GetOwner(typeof(SecurityIdentifier))).Value;
  if(!acl.AreAccessRulesProtected||(owner!="S-1-5-18"&&owner!="S-1-5-32-544"))throw new InvalidDataException("ACL ou proprietário do journal mudou; preservar.");
  var principals=new HashSet<string>(StringComparer.Ordinal);
  foreach(FileSystemAccessRule rule in acl.GetAccessRules(true,true,typeof(SecurityIdentifier))){string sid=((SecurityIdentifier)rule.IdentityReference).Value;if(rule.AccessControlType!=AccessControlType.Allow||(sid!="S-1-5-18"&&sid!="S-1-5-32-544")||(rule.FileSystemRights&FileSystemRights.FullControl)!=FileSystemRights.FullControl)throw new InvalidDataException("ACL do journal inesperada.");principals.Add(sid);}
  if(principals.Count!=2)throw new InvalidDataException("Journal não conserva ambos os principais privados.");
  ExactEntries(JournalRoot,new[]{id,"attempt.lock"});ExactEntries(work,new[]{"agent.msi","attempt.json","msi-result.json"});NoReparse(Path.Combine(JournalRoot,"attempt.lock"));
  using(var originalGate=new FileStream(Path.Combine(JournalRoot,"attempt.lock"),FileMode.Open,FileAccess.Read,FileShare.None)){
   if(originalGate.Length!=0)throw new InvalidDataException("Lock original inesperado.");
   var prior=ReadJournal(Path.Combine(work,"attempt.json"));var result=ReadJournal(Path.Combine(work,"msi-result.json"));
   bool bound=prior.Count==5&&(string)prior["mode"]=="local-installation-test"&&(string)prior["arch"]==LocalInstallTest.Arch&&(string)prior["version"]==LocalInstallTest.Value("version")&&(string)prior["at"]==(string)spec["prior_at"]&&prior["service_start_allowed"] is bool&&!(bool)prior["service_start_allowed"]&&result.Count==1&&result["exit_code"] is int;
   string path=Path.Combine(work,"agent.msi");NoReparse(path);
   using(var guard=new FileStream(path,FileMode.Open,FileAccess.Read,FileShare.Read)){
    bool matched=LocalInstallTest.Hash(guard)==LocalInstallTest.Value(LocalInstallTest.Arch+"_msi_sha256");
    if(!bound||!LocalInstallTest.CanResume(ServiceExists(),Exists(StateRoot),Exists(BinaryRoot),otherProgram!=""&&Exists(Path.Combine(otherProgram,"CRMF")),matched,(int)result["exit_code"],(int)LocalInstallTest.MsiVerifyPackageW(path),LocalInstallTest.MsiQueryProductStateW((string)spec["product_code"])))throw new InvalidDataException("Retomada não confirmada pelo estado atual. Preserve o journal.");
    // Append-only, one-use intent BEFORE any new call to Windows Installer.
    using(var claim=new FileStream(Path.Combine(JournalRoot,"resume-1619.lock"),FileMode.CreateNew,FileAccess.Write,FileShare.None)){
     claim.Flush(true);Save("resume-1619-attempt.json",new{mode="explicit-1619-continuation",original_attempt=id,prior_exit=1619,msi_sha256=LocalInstallTest.Value(LocalInstallTest.Arch+"_msi_sha256"),at=DateTime.UtcNow.ToString("o"),service_start_allowed=false});
     CleanHost();RunMsi(path,"resume-1619-result.json");Verify();installed=true;
    }
   }
  }
 }
 void CheckHash(string path,string key){NoReparse(path);using(var file=File.OpenRead(path))if(LocalInstallTest.Hash(file)!=LocalInstallTest.Value(LocalInstallTest.Arch+"_"+key+"_sha256"))throw new InvalidDataException("Integridade do binário instalado não confirmada.");}
 void Verify(){
  if(work==null)throw new InvalidDataException("Não há instalação confirmável nesta execução.");
  if(Exists(StateRoot))throw new InvalidDataException("Dados CRMF apareceram durante o teste; preserve-os e inspecione.");
  CheckHash(AgentPath,"agent");CheckHash(Path.Combine(BinaryRoot,"updater.exe"),"updater");
  using(var key=Registry.LocalMachine.OpenSubKey(@"SYSTEM\CurrentControlSet\Services\CRMFAgent")){
   string expected="\""+AgentPath+"\" service --state \""+StateRoot+"\"";
   if(key==null||(int)key.GetValue("Start",-1)!=3||!String.Equals(key.GetValue("ObjectName") as string,@"NT SERVICE\CRMFAgent",StringComparison.OrdinalIgnoreCase)||!String.Equals(key.GetValue("ImagePath") as string,expected,StringComparison.OrdinalIgnoreCase))throw new InvalidDataException("Registro do serviço não confirmado.");
  }
  using(var service=new ServiceController("CRMFAgent")){service.Refresh();if(service.Status!=ServiceControllerStatus.Stopped)throw new InvalidDataException("Serviço não está parado. Não manipule; preserve e informe.");}
  string reportName="verified-"+Guid.NewGuid().ToString("N")+".json";
  Save(reportName,new{files_hash_verified=true,service="CRMFAgent",state="Stopped",start="Manual",account=@"NT SERVICE\CRMFAgent",erp_configured=false,paired=false,production_approved=false,agent_sddl=File.GetAccessControl(AgentPath).GetSecurityDescriptorSddlForm(AccessControlSections.Access|AccessControlSections.Owner)});
  Log("CONFIRMADO: binários íntegros; serviço CRMFAgent PARADO, início Manual, conta virtual. Nenhum ERP configurado; nenhum pareamento/coleta.\r\nRelatório privado: "+work+"\r\nNão clique em Iniciar no serviço. Feche a janela e informe o resultado. A desinstalação será pelo aplicativo CRMF Agent LABORATORIO nas configurações do Windows.");
 }
}
