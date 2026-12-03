// Internal managed host, NOT the public/native distribution entry. Native
// loader must pin this EXE, config and dependencies before CLR is loaded.
using System;
using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;
using System.Windows;
using Wpf.Ui.Appearance;
using Wpf.Ui.Markup;

namespace CRMF.Installer
{
 internal static class JourneyEntry
 {
  [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
  [DllImport("user32.dll",CharSet=CharSet.Unicode,ExactSpelling=true)]static extern int MessageBoxW(IntPtr window,string text,string title,uint flags);
  [STAThread]internal static int Main(string[] args){
   // Read-only source inspection NEVER opens staging, launches WPF or workers.
   if(args.Length==1&&args[0]=="--inspect-source"){Console.WriteLine("installer-managed-host/v1; operational_admission=false; native_loader_integration=false");return 0;}
   if(args.Length!=0)return 64;
   return OpenAndRun(JourneyPackageAuthority.Open,Run,ReportFailure);
  }
  static void ReportFailure(){MessageBoxW(IntPtr.Zero,"Não foi possível confirmar o pacote original. Preserve os arquivos da instalação e contate o suporte.","Instalador CRM Farma",0x10);}
  // Internal composition seam only: production always supplies the fixed authority
  // factory and deferred WPF/backend runner. No runtime switch or command input.
  internal static int OpenAndRun<T>(Func<T> open,Func<T,int> run,Action report) where T:class,IDisposable {
   T authority;
   // Only this factory-failure branch can emit74: Run has not been invoked.
   try{authority=open();if(authority==null)throw new System.IO.InvalidDataException();}
   catch{report();return 74;}
   try{using(authority){int status=run(authority);if(status==74)throw new System.IO.InvalidDataException();return status;}}
   catch{report();return 58;}
  }
  [MethodImpl(MethodImplOptions.NoInlining)]static int Run(JourneyPackageAuthority authority){
   var app=new Application{ShutdownMode=ShutdownMode.OnMainWindowClose};
   app.Resources.MergedDictionaries.Add(new ThemesDictionary{Theme=ApplicationTheme.Light});app.Resources.MergedDictionaries.Add(new ControlsDictionary());
   ApplicationThemeManager.Apply(SystemParameters.HighContrast?ApplicationTheme.HighContrast:ApplicationTheme.Light,Wpf.Ui.Controls.WindowBackdropType.None,false);
   var backend=new JourneyWorkerBackend(new JourneyNativeWorker(authority,new JourneyWorkerCodec()));
   var window=new JourneyWindow(backend);app.Run(window);
   return ExitStatus(window.Controller.State,window.Controller.OutcomeUncertain);
  }
  internal static int ExitStatus(JourneySnapshot state,bool uncertain){
   if(state==null||!state.Valid()||uncertain||state.Phase==JourneyPhase.Uncertain)return 73;
   // Reserved native-host control status. NOT service/MSI/readiness success.
   // A retained original guardian must prove native tree quiescence before Next.
   return state.Phase==JourneyPhase.Complete?0:72;
  }
 }
}
