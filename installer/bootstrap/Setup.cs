using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Drawing;
using System.Globalization;
using System.IO;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Security.AccessControl;
using System.Security.Cryptography;
using System.Security.Principal;
using System.ServiceProcess;
using System.Text;
using System.Text.RegularExpressions;
using System.Threading.Tasks;
using System.Web.Script.Serialization;
using System.Windows.Forms;
using Microsoft.Win32;

// Offline bootstrap: payloads are embedded, never downloaded or executed from a
// profile URL. Secrets are requested only by the native agent without echo.
internal static partial class Setup {
 static void White(string raw,ref int p){while(p<raw.Length&&" \r\n\t".IndexOf(raw[p])>=0)p++;}
 static string Quoted(string raw,ref int p){
  if(p>=raw.Length||raw[p]!='\"')throw new InvalidDataException();int begin=p++;
  while(p<raw.Length){char c=raw[p++];if(c=='\"')return Json.Deserialize<string>(raw.Substring(begin,p-begin));if(c<32)throw new InvalidDataException();if(c==92){if(p>=raw.Length)throw new InvalidDataException();char escape=raw[p++];if(escape=='u'){for(int n=0;n<4;n++){if(p>=raw.Length||!Uri.IsHexDigit(raw[p++]))throw new InvalidDataException();}}else if("\"\\\\/bfnrt".IndexOf(escape)<0)throw new InvalidDataException();}}
  throw new InvalidDataException();
 }
 static void FlatProfile(string raw){
  int p=0;White(raw,ref p);if(p>=raw.Length||raw[p++]!='{')throw new InvalidDataException();White(raw,ref p);var names=new HashSet<string>(StringComparer.Ordinal);
  while(p<raw.Length&&raw[p]!='}'){
   string key=Quoted(raw,ref p);if(!names.Add(key))throw new InvalidDataException();White(raw,ref p);if(p>=raw.Length||raw[p++]!=':')throw new InvalidDataException();White(raw,ref p);
   if(p<raw.Length&&raw[p]=='\"')Quoted(raw,ref p);else {int begin=p;while(p<raw.Length&&raw[p]>='0'&&raw[p]<='9')p++;if(p==begin||(p-begin>1&&raw[begin]=='0'))throw new InvalidDataException();}
   White(raw,ref p);if(p>=raw.Length)throw new InvalidDataException();if(raw[p]=='}')break;if(raw[p++]!=',')throw new InvalidDataException();White(raw,ref p);if(p>=raw.Length||raw[p]=='}')throw new InvalidDataException();
  }
  if(p>=raw.Length||raw[p++]!='}')throw new InvalidDataException();White(raw,ref p);if(p!=raw.Length)throw new InvalidDataException();
 }
 internal static Dictionary<string,object> Profile(string raw) {
  if(Encoding.UTF8.GetByteCount(raw)>8192)throw new InvalidDataException();FlatProfile(raw);var d=Object(raw);
  string[] keys={"schema_version","expected_device_id","expected_tenant_id","expected_store_id","device_name","store_name","network_name","origin","timezone","erp","interval_seconds"};
  bool bound=d.ContainsKey("source_store"), download=d.ContainsKey("download_url");
  if(d.Count!=keys.Length+(bound?1:0)+(download?1:0))throw new InvalidDataException();foreach(var k in keys)if(!d.ContainsKey(k))throw new InvalidDataException();
  if(bound&&(!(d["source_store"] is int)||(int)d["source_store"]<1))throw new InvalidDataException();
  if(!(d["schema_version"] is int)||(int)d["schema_version"]!=(bound?2:1)||!(d["interval_seconds"] is int)||(int)d["interval_seconds"]<60||(int)d["interval_seconds"]>86400)throw new InvalidDataException();
  foreach(var k in new[]{"expected_device_id","expected_tenant_id","expected_store_id"}){var v=Value(d,k);Guid id;if(!Guid.TryParseExact(v,"D",out id)||id==Guid.Empty||v!=id.ToString())throw new InvalidDataException();}
  foreach(var k in new[]{"device_name","store_name","network_name"}){var v=Value(d,k);if(v.Length==0||v.Length>200||v.Trim()!=v||Regex.IsMatch(v,@"[\p{Cc}]"))throw new InvalidDataException();}
  foreach(var k in new[]{"origin","download_url"}){if(k=="download_url"&&!download)continue;Uri u;var v=Value(d,k);if(!Uri.TryCreate(v,UriKind.Absolute,out u)||u.Scheme!="https"||u.UserInfo!=""||u.Query!=""||u.Fragment!=""||v.Contains("\\")||Regex.IsMatch(v,@"[\p{Cc}]"))throw new InvalidDataException();if(k=="origin"&&v!=u.GetLeftPart(UriPartial.Authority))throw new InvalidDataException();}
  if(Value(d,"origin")!=Value(Metadata,"origin"))throw new InvalidDataException();
  if(Value(d,"erp")!="linx_big"||Value(d,"timezone")!="America/Sao_Paulo")throw new InvalidDataException();return d;
 }
 internal static Dictionary<string,object> ManagedProfile(Dictionary<string,object> profile,string address,int port,string username,int filial){
  if(profile.ContainsKey("source_store")&&(!(profile["source_store"] is int)||(int)profile["source_store"]!=filial))throw new InvalidDataException("Source differs from reserved profile; preserve original binding");
  if(address=="localhost")address="127.0.0.1";System.Net.IPAddress ip;
  if(!System.Net.IPAddress.TryParse(address,out ip)||!System.Net.IPAddress.IsLoopback(ip)||port<1||port>65535||filial<1)throw new InvalidDataException();
  if(!Regex.IsMatch(username,@"^[A-Za-z][A-Za-z0-9_]{0,31}$")||Regex.IsMatch(username,@"^(root|mysql|mariadb|admin)$",RegexOptions.IgnoreCase))throw new InvalidDataException();
  return new Dictionary<string,object>{{"origin",profile["origin"]},{"expected_device_id",profile["expected_device_id"]},{"expected_tenant_id",profile["expected_tenant_id"]},{"expected_store_id",profile["expected_store_id"]},{"source",new Dictionary<string,object>{{"host",ip.ToString()},{"port",port},{"database","gerente"},{"user",username},{"source_store",filial},{"timezone",profile["timezone"]}}},{"interval_seconds",profile["interval_seconds"]}};
 }
 [STAThread] static int Main(string[] args) {
  try {
   Initialize();
   if(args.Length==1&&args[0]=="--self-test")return SelfTest();
   if(args.Length!=0)return 2;
   Application.EnableVisualStyles();Application.SetCompatibleTextRenderingDefault(false);
   if(Environment.OSVersion.Version.Major<10){MessageBox.Show("É necessário Windows 10 ou Windows Server 2016 ou posterior.","CRMF");return 2;}
   Application.Run(new Wizard());return 0;
  } catch { if(args.Length==0)MessageBox.Show("Pacote não confirmado. Preserve qualquer instalação existente.","CRMF",MessageBoxButtons.OK,MessageBoxIcon.Error);return 1; }
 }
 internal static int SelfTest() {
  if(!Regex.IsMatch(Value(Metadata,"version"),@"^\d+\.\d+\.\d+$"))return 1;
  foreach(var arch in new[]{"amd64","386"})using(var s=Resource(arch+".msi"))if(Hash(s)!=Value(Metadata,arch+"_msi_sha256"))return 1;
  string profile="{\"schema_version\":1,\"expected_device_id\":\"11111111-1111-4111-8111-111111111111\",\"expected_tenant_id\":\"22222222-2222-4222-8222-222222222222\",\"expected_store_id\":\"33333333-3333-4333-8333-333333333333\",\"device_name\":\"Synthetic server\",\"store_name\":\"Synthetic store\",\"network_name\":\"Synthetic network\",\"origin\":\"https://ingest.synthetic.invalid\",\"download_url\":\"https://qg.synthetic.invalid/setup.exe\",\"timezone\":\"America/Sao_Paulo\",\"erp\":\"linx_big\",\"interval_seconds\":5400}";
  profile=profile.Replace("https://ingest.synthetic.invalid",Value(Metadata,"origin"));
  Profile(profile);bool rejected=false;try{Profile(profile.Replace(Value(Metadata,"origin"),"http://ingest.synthetic.invalid"));}catch{rejected=true;}if(!rejected)return 1;
  rejected=false;try{Profile(profile.Replace("linx_big","unsupported"));}catch{rejected=true;}if(!rejected)return 1;
  rejected=false;try{Profile(profile.Replace("\"schema_version\":1","\"schema_version\":1,\"schema_version\":1"));}catch{rejected=true;}if(!rejected)return 1;
  var managed=ManagedProfile(Profile(profile),"127.0.0.1",3306,"synthetic_reader",1);
  if(managed.Count!=6||managed.ContainsKey("schema_version")||managed.ContainsKey("connector_version"))return 1;
  Console.WriteLine(Json.Serialize(managed));
  return 0;
 }
 internal static bool Trusted(string path) {
  var info=new WinTrustFile {Size=(uint)Marshal.SizeOf(typeof(WinTrustFile)),Path=path};IntPtr ptr=Marshal.AllocHGlobal(Marshal.SizeOf(info));
  try {Marshal.StructureToPtr(info,ptr,false);var data=new WinTrustData {Size=(uint)Marshal.SizeOf(typeof(WinTrustData)),UI=2,Revocation=1,Choice=1,File=ptr,Action=1,Flags=0x80};Guid action=new Guid("00AAC56B-CD44-11d0-8CC2-00C04FC295EE");int status=WinVerifyTrust(IntPtr.Zero,ref action,ref data);data.Action=2;WinVerifyTrust(IntPtr.Zero,ref action,ref data);return status==0;}
  finally {Marshal.DestroyStructure(ptr,typeof(WinTrustFile));Marshal.FreeHGlobal(ptr);}
 }
 [StructLayout(LayoutKind.Sequential,CharSet=CharSet.Unicode)] struct WinTrustFile {public uint Size;[MarshalAs(UnmanagedType.LPWStr)]public string Path;public IntPtr Handle,Subject;}
 [StructLayout(LayoutKind.Sequential)] struct WinTrustData {public uint Size;public IntPtr Policy,SIP;public uint UI,Revocation,Choice;public IntPtr File;public uint Action;public IntPtr State,URL;public uint Flags,Context;public IntPtr SignatureSettings;}
 [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
 [DllImport("wintrust.dll",ExactSpelling=true,PreserveSig=true)] static extern int WinVerifyTrust(IntPtr window,ref Guid action,ref WinTrustData data);
}
internal sealed class Wizard:Form {
 readonly Button load=new Button(),install=new Button(),configure=new Button(),pair=new Button(),start=new Button();
 readonly Label binding=new Label(),status=new Label();readonly TextBox host=new TextBox(),user=new TextBox();readonly NumericUpDown port=new NumericUpDown(),filial=new NumericUpDown();
 Dictionary<string,object> profile;bool busy;int stage;string scratch;
 readonly string root=Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.CommonApplicationData),"CRMF");
 string Agent {get{return Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles),"CRMF","versions",Setup.Value(Setup.Metadata,"version"),"agent.exe");}}
 bool Signed {get{object value;return Setup.Metadata.TryGetValue("signed",out value)&&value is bool&&(bool)value;}}
 internal Wizard() {
  Text="CRMF — Instalar, configurar e ativar";ClientSize=new Size(760,640);MinimumSize=new Size(640,640);StartPosition=FormStartPosition.CenterScreen;AutoScaleMode=AutoScaleMode.Dpi;
  var layout=new TableLayoutPanel{Dock=DockStyle.Fill,Padding=new Padding(20),ColumnCount=2,AutoScroll=true};layout.ColumnStyles.Add(new ColumnStyle(SizeType.Absolute,190));layout.ColumnStyles.Add(new ColumnStyle(SizeType.Percent,100));Controls.Add(layout);
  Add(layout,"Perfil do dispositivo",load);load.Text="Carregar perfil JSON recebido do QG";load.AutoSize=true;load.Click+=delegate{LoadProfile();};
  binding.Text="Selecione o perfil não secreto do dispositivo cadastrado no QG.";binding.AutoSize=true;binding.MaximumSize=new Size(490,0);Add(layout,"Destino esperado",binding);
  host.Text="127.0.0.1";port.Minimum=1;port.Maximum=65535;port.Value=3306;user.Text="crmf_agent_reader";filial.Minimum=1;filial.Maximum=int.MaxValue;
  Add(layout,"Endereço local do ERP",host);Add(layout,"Porta",port);Add(layout,"Banco",new Label{Text="gerente · Linx Big",AutoSize=true});Add(layout,"Usuário dedicado somente leitura",user);Add(layout,"Filial autorizada no ERP",filial);
  Add(layout,"Credenciais",new Label{Text="Senha do ERP e código serão solicitados sem eco pelo agente. Nunca são enviados como parâmetros do instalador.",AutoSize=true,MaximumSize=new Size(490,0)});
  install.Text="1. Instalar";configure.Text="2. Testar conexão e salvar";pair.Text="3. Parear dispositivo";start.Text="4. Ativar serviço Windows";
  foreach(var b in new[]{install,configure,pair,start}){b.AutoSize=true;Add(layout,"",b);}
  install.Click+=async delegate{await Work(Install);};configure.Click+=async delegate{await Work(Configure);};pair.Click+=async delegate{await Work(Pair);};start.Click+=async delegate{await Work(StartAgent);};
  status.AutoSize=true;status.MaximumSize=new Size(490,0);Add(layout,"Estado",status);
  if(Directory.Exists(root)||File.Exists(root)||Registry.GetValue(@"HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Services\CRMFAgent","ImagePath",null)!=null){stage=5;status.Text="Instalação existente detectada. Nada foi alterado. Preserve identidade, configuração e fila; use diagnóstico assistido.";}
  else status.Text=Signed?"Instalação não inicia coleta. Confirme rede, loja, dispositivo e filial antes de ativar.":"PACOTE DE LABORATÓRIO SEM ASSINATURA DE PRODUÇÃO. Instalação bloqueada.";
  FormClosing+=delegate(object sender,FormClosingEventArgs e){if(busy){e.Cancel=true;MessageBox.Show("Aguarde a operação e a janela do agente. Não repita uma operação incerta.","CRMF");}};Buttons();
 }
 static void Add(TableLayoutPanel l,string name,Control value){int row=l.RowCount++;l.RowStyles.Add(new RowStyle(SizeType.AutoSize));l.Controls.Add(new Label{Text=name,AutoSize=true,Padding=new Padding(0,8,0,8)},0,row);value.Margin=new Padding(0,6,0,6);value.Anchor=AnchorStyles.Left|AnchorStyles.Right;l.Controls.Add(value,1,row);}
 void Buttons(){load.Enabled=!busy&&stage==0;install.Enabled=!busy&&stage==0&&profile!=null&&Signed;configure.Enabled=!busy&&stage==1;pair.Enabled=!busy&&stage==2;start.Enabled=!busy&&stage==3;foreach(Control c in new Control[]{host,port,user,filial})c.Enabled=!busy&&stage<=1;}
 void LoadProfile(){using(var dialog=new System.Windows.Forms.OpenFileDialog{Filter="Perfil CRMF (*.json)|*.json",CheckFileExists=true,Multiselect=false})if(dialog.ShowDialog()==DialogResult.OK)try{var info=new FileInfo(dialog.FileName);if(info.Length>8192)throw new InvalidDataException();profile=Setup.Profile(File.ReadAllText(dialog.FileName,Encoding.UTF8));binding.Text=Setup.Value(profile,"network_name")+" / "+Setup.Value(profile,"store_name")+" / "+Setup.Value(profile,"device_name")+"\n"+Setup.Value(profile,"origin")+"\nDispositivo: "+Setup.Value(profile,"expected_device_id");Buttons();}catch{profile=null;binding.Text="Perfil inválido. Obtenha o arquivo original pelo QG.";Buttons();}}
 async Task Work(Action action){if(busy)return;busy=true;Buttons();status.Text="Operação em andamento. Responda à janela protegida do agente quando solicitada.";try{await Task.Run(action);}catch{stage=5;status.Text="Operação não confirmada. Preserve instalação, identidade e fila. Consulte o estado; não reinstale nem repita o pareamento.";}finally{busy=false;Buttons();}}
 void Report(string value){Invoke(new Action(delegate{status.Text=value;}));}
 static int Run(string executable,string arguments){using(var p=Process.Start(new ProcessStartInfo(executable,arguments){UseShellExecute=true,WorkingDirectory=Path.GetDirectoryName(executable)})){p.WaitForExit();return p.ExitCode;}}
 string Scratch(){if(scratch!=null)return scratch;var parent=Environment.GetFolderPath(Environment.SpecialFolder.CommonApplicationData);string path=Path.Combine(parent,"CRMF-Setup-"+Guid.NewGuid().ToString("N"));var security=new DirectorySecurity();security.SetAccessRuleProtection(true,false);foreach(var sid in new[]{WellKnownSidType.LocalSystemSid,WellKnownSidType.BuiltinAdministratorsSid})security.AddAccessRule(new FileSystemAccessRule(new SecurityIdentifier(sid,null),FileSystemRights.FullControl,InheritanceFlags.ContainerInherit|InheritanceFlags.ObjectInherit,PropagationFlags.None,AccessControlType.Allow));Directory.CreateDirectory(path,security);scratch=path;return path;}
 void Install(){
  if(!Signed||!new WindowsPrincipal(WindowsIdentity.GetCurrent()).IsInRole(WindowsBuiltInRole.Administrator)||!Setup.Trusted(Assembly.GetExecutingAssembly().Location))throw new InvalidDataException();
  if(Directory.Exists(root)||File.Exists(root))throw new InvalidDataException();
  string msi=Path.Combine(Scratch(),"agent.msi");using(var source=Setup.Resource(Setup.Architecture+".msi"))using(var guard=MsiPayload.ExtractVerified(source,msi,Setup.Value(Setup.Metadata,Setup.Architecture+"_msi_sha256"))){if(!Setup.Trusted(msi))throw new InvalidDataException();int code=Run(Path.Combine(Environment.SystemDirectory,"msiexec.exe"),"/i \""+msi+"\" /passive /norestart");if(code!=0)throw new InvalidDataException();}
  CheckAgent();stage=1;Report("Arquivos e serviço instalados. Nenhuma coleta foi iniciada. Teste a conexão com o usuário dedicado de somente leitura.");
 }
 void CheckAgent(){
  if(!File.Exists(Agent)||!Setup.Trusted(Agent))throw new InvalidDataException();using(var f=File.OpenRead(Agent))if(Setup.Hash(f)!=Setup.Value(Setup.Metadata,Setup.Architecture+"_agent_sha256"))throw new InvalidDataException();
  string expected="\""+Agent+"\" service --state \""+root+"\"";var image=Registry.GetValue(@"HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Services\CRMFAgent","ImagePath",null) as string;if(!String.Equals(image,expected,StringComparison.OrdinalIgnoreCase))throw new InvalidDataException();
 }
 void Configure(){
  CheckAgent();if(profile==null||Directory.Exists(root)||File.Exists(root))throw new InvalidDataException();
  Dictionary<string,object> managed=null;
  Invoke(new Action(delegate{
   managed=Setup.ManagedProfile(profile,host.Text.Trim(),(int)port.Value,user.Text.Trim(),(int)filial.Value);
  }));
  string path=Path.Combine(Scratch(),"managed-profile.json");using(var output=new FileStream(path,FileMode.CreateNew,FileAccess.Write,FileShare.None))using(var writer=new StreamWriter(output,new UTF8Encoding(false)))writer.Write(Setup.Json.Serialize(managed));
  if(Run(Agent,"setup-init --state \""+root+"\" --profile \""+path+"\"")!=0)throw new InvalidDataException();stage=2;Report("Conexão somente leitura validada e identidade protegida persistida. Pareie com o código do mesmo dispositivo.");
 }
 void Pair(){CheckAgent();if(Run(Agent,"pair --state \""+root+"\"")!=0)throw new InvalidDataException();stage=3;Report("Pareamento confirmado com a identidade esperada. Ative o serviço para iniciar a presença autenticada.");}
 void StartAgent(){
  CheckAgent();using(var service=new ServiceController("CRMFAgent")){service.Refresh();if(service.Status!=ServiceControllerStatus.Stopped)throw new InvalidDataException();
   // Only change startup after confirmed configuration and pairing. No reboot.
   int code=Run(Path.Combine(Environment.SystemDirectory,"sc.exe"),"config CRMFAgent start= auto");if(code!=0)throw new InvalidDataException();service.Start();service.WaitForStatus(ServiceControllerStatus.Running,TimeSpan.FromSeconds(60));}
  stage=4;Report("Serviço Windows ativo e configurado para os próximos inícios. Presença e pareamento não confirmam coleta nem processamento de vendas.");
 }
}
