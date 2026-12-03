// Read-only regression helper. Actual managed production KnownFolder composer;
// no elevation, stage, product files, services, installation or network access.
using System;
using CRMF.Installer;
internal static class KnownFoldersFixture
{
 static int Main(){try{
  Console.WriteLine(JourneyPackagePlan.ProgramData);
  Console.WriteLine(JourneyPackagePlan.ProgramFiles);
  return 0;
 }catch(Exception e){Console.Error.WriteLine(e.GetType().FullName);return 1;}}
}
