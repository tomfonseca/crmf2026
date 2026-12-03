// Explicit native effects. Never constructed/invoked by self-tests; no reset/adoption.
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Reflection;
using System.Security.AccessControl;
using System.Security.Principal;
using System.ServiceProcess;
using System.Text;
using System.Text.RegularExpressions;
using System.Threading;
using Microsoft.Win32;

namespace CRMF.WpfSetup
{
    internal sealed class NativeSetupEffects : ISetupEffects
    {
        string scratch;
        bool continuing;
        static string Parent { get { return Environment.GetFolderPath(Environment.SpecialFolder.CommonApplicationData); } }
        static string Root { get { return Path.Combine(Parent, "CRMF"); } }
        static string Agent { get { return Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles), "CRMF", "versions", Setup.Value(Setup.Metadata, "version"), "agent.exe"); } }
        internal static bool Approved
        {
            get { object value; return Setup.Metadata.TryGetValue("signed", out value) && value is bool && (bool)value; }
        }
        static bool Exists(string path)
        {
            try { File.GetAttributes(path); return true; }
            catch (FileNotFoundException) { return false; }
            catch (DirectoryNotFoundException) { return false; }
            // Access denied, invalid attributes and uncertain I/O are not absence.
        }
        internal static bool HasExisting()
        {
            if (Exists(Root) || Exists(Path.Combine(Parent, "CRMF-InstallTest")) ||
                Exists(Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles), "CRMF"))) return true;
            string other = Environment.GetFolderPath(Environment.SpecialFolder.ProgramFilesX86);
            if (other != "" && Exists(Path.Combine(other, "CRMF"))) return true;
            if (Registry.GetValue(@"HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Services\CRMFAgent", "ImagePath", null) != null) return true;
            // Earlier incomplete attempts also block a fresh install. Never remove them.
            using (var entries = Directory.EnumerateFileSystemEntries(Parent, "CRMF-Setup-*").GetEnumerator()) if (entries.MoveNext()) return true;
            return false;
        }
        static int Run(string executable, string arguments)
        {
            using (var process = Process.Start(new ProcessStartInfo(executable, arguments) { UseShellExecute = true, WorkingDirectory = Path.GetDirectoryName(executable) }))
            {
                if (process == null) throw new InvalidDataException();
                process.WaitForExit(); return process.ExitCode;
            }
        }
        static void Distribution()
        {
            if (!Approved || !new WindowsPrincipal(WindowsIdentity.GetCurrent()).IsInRole(WindowsBuiltInRole.Administrator) ||
                !Setup.Trusted(Assembly.GetExecutingAssembly().Location)) throw new InvalidDataException("Distribution not approved");
            var files = Setup.Metadata["ui_runtime_files"] as Dictionary<string, object>;
            if (files == null || files.Count != 6) throw new InvalidDataException();
            foreach (var pair in files)
            {
                if (Path.GetFileName(pair.Key) != pair.Key || !pair.Key.EndsWith(".dll", StringComparison.OrdinalIgnoreCase) ||
                    !(pair.Value is string) || !Regex.IsMatch((string)pair.Value, "^[0-9a-f]{64}$")) throw new InvalidDataException();
                string path = Path.Combine(Path.GetDirectoryName(Assembly.GetExecutingAssembly().Location), pair.Key);
                if ((File.GetAttributes(path) & FileAttributes.ReparsePoint) != 0) throw new InvalidDataException();
                using (var stream = File.OpenRead(path)) if (Setup.Hash(stream) != (string)pair.Value) throw new InvalidDataException();
            }
        }
        string Scratch()
        {
            if (scratch != null) return scratch;
            string path = Path.Combine(Parent, "CRMF-Setup-" + Guid.NewGuid().ToString("N"));
            var security = new DirectorySecurity(); security.SetAccessRuleProtection(true, false);
            foreach (var sid in new[] { WellKnownSidType.LocalSystemSid, WellKnownSidType.BuiltinAdministratorsSid })
                security.AddAccessRule(new FileSystemAccessRule(new SecurityIdentifier(sid, null), FileSystemRights.FullControl,
                    InheritanceFlags.ContainerInherit | InheritanceFlags.ObjectInherit, PropagationFlags.None, AccessControlType.Allow));
            Directory.CreateDirectory(path, security);
            // Durable CreateNew intent before any external write. Kept on failure/success.
            using (var stream = new FileStream(Path.Combine(path, "attempt.json"), FileMode.CreateNew, FileAccess.Write, FileShare.None))
            {
                byte[] bytes = Encoding.UTF8.GetBytes(Setup.Json.Serialize(new { schema_version = 1, operation = continuing ? "continue_installed" : "fresh_install", version = Setup.Value(Setup.Metadata, "version") }));
                stream.Write(bytes, 0, bytes.Length); stream.Flush(true);
            }
            scratch = path; return path;
        }
        static void CheckAgent()
        {
            if (!File.Exists(Agent) || !Setup.Trusted(Agent)) throw new InvalidDataException();
            using (var stream = File.OpenRead(Agent)) if (Setup.Hash(stream) != Setup.Value(Setup.Metadata, Setup.Architecture + "_agent_sha256")) throw new InvalidDataException();
            string expected = "\"" + Agent + "\" service --state \"" + Root + "\"";
            var image = Registry.GetValue(@"HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Services\CRMFAgent", "ImagePath", null) as string;
            if (!String.Equals(image, expected, StringComparison.OrdinalIgnoreCase)) throw new InvalidDataException();
        }
        public void Perform(SetupAction action, Dictionary<string, object> managed, SetupSecret secret)
        {
            string inputMode = Setup.Value(Setup.Metadata, "setup_secret_input");
            if (inputMode != "terminal" && inputMode != "pipe-v1") throw new InvalidDataException();
            bool pipeMode = inputMode == "pipe-v1";
            object channelApproved;
            if (pipeMode && (!Setup.Metadata.TryGetValue("setup_secret_channel_approved", out channelApproved) || !(channelApproved is bool) || !(bool)channelApproved))
                throw new InvalidDataException("Setup input channel not accepted for operational use");
            bool sensitive = action == SetupAction.Configure || action == SetupAction.TestConnection || action == SetupAction.Pair;
            if (pipeMode && sensitive) { if (secret == null) throw new InvalidDataException(); secret.Validate(action == SetupAction.TestConnection ? SetupAction.Configure : action); }
            else if (secret != null) throw new InvalidDataException();
            object testSupported;
            if (action == SetupAction.TestConnection && (!Setup.Metadata.TryGetValue("connection_test_supported", out testSupported) || !(testSupported is bool) || !(bool)testSupported)) throw new InvalidDataException("Packaged agent lacks isolated diagnosis contract");
            Distribution();
            using (var mutex = new Mutex(false, @"Global\CRMF-Setup-Wpf"))
            {
                bool owned = false;
                try
                {
                    owned = mutex.WaitOne(0);
                    if (!owned) throw new InvalidOperationException("Another setup operation is active");
                    PerformExclusive(action, managed, secret);
                }
                finally { if (owned) mutex.ReleaseMutex(); }
            }
        }
        void PerformExclusive(SetupAction action, Dictionary<string, object> managed, SetupSecret secret)
        {
            switch (action)
            {
                case SetupAction.ContinueExisting:
                    if (scratch != null || !InstallationAssessment.Compatible(NativeInstallationProbe.Read()))
                        throw new InvalidDataException("Continuation incompatible; preserve original installation");
                    CheckAgent();
                    if (!Setup.Trusted(Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles), "CRMF", "updater.exe"))) throw new InvalidDataException();
                    // Admission is read-only. Closing here leaves no new attempt/journal.
                    continuing = true;
                    break;
                case SetupAction.Install:
                    if (HasExisting()) throw new InvalidDataException("Existing state; preserve original installation");
                    string msi = Path.Combine(Scratch(), "agent.msi");
                    using (var source = Setup.Resource(Setup.Architecture + ".msi"))
                    using (var guard = MsiPayload.ExtractVerified(source, msi, Setup.Value(Setup.Metadata, Setup.Architecture + "_msi_sha256")))
                    {
                        if (!Setup.Trusted(msi)) throw new InvalidDataException();
                        if (Run(Path.Combine(Environment.SystemDirectory, "msiexec.exe"), "/i \"" + msi + "\" /passive /norestart") != 0) throw new InvalidDataException();
                    }
                    CheckAgent(); break;
                case SetupAction.TestConnection:
                case SetupAction.Configure:
                    CheckAgent();
                    if (managed == null || Exists(Root) || (!continuing && scratch == null)) throw new InvalidDataException();
                    if (continuing && !InstallationAssessment.Compatible(NativeInstallationProbe.Read(scratch)))
                        throw new InvalidDataException("Continuation state changed; preserve original installation");
                    // Claim durably only immediately before configuration, not during inspection.
                    if (continuing && scratch == null) Scratch();
                    string path = Path.Combine(scratch, action == SetupAction.TestConnection ? "diagnostic-profile-" + Guid.NewGuid().ToString("N") + ".json" : "managed-profile.json");
                    using (var output = new FileStream(path, FileMode.CreateNew, FileAccess.Write, FileShare.None))
                    using (var writer = new StreamWriter(output, new UTF8Encoding(false))) writer.Write(Setup.Json.Serialize(managed));
                    string configureArgs = (action == SetupAction.TestConnection ? "setup-diagnose" : "setup-init") + " --state \"" + Root + "\" --profile \"" + path + "\"";
                    if ((secret == null ? Run(Agent, configureArgs) : SetupSecretTransport.Run(Agent, configureArgs + " --setup-input pipe-v1", SetupAction.Configure, secret)) != 0) throw new InvalidDataException();
                    break;
                case SetupAction.Pair:
                    CheckAgent();
                    string pairArgs = "pair --state \"" + Root + "\"";
                    if ((secret == null ? Run(Agent, pairArgs) : SetupSecretTransport.Run(Agent, pairArgs + " --setup-input pipe-v1", action, secret)) != 0) throw new InvalidDataException();
                    break;
                case SetupAction.Activate:
                    CheckAgent();
                    if (managed != null)
                    {
                        if (managed.Count != 2) throw new InvalidDataException();
                        string day = Setup.Value(managed, "cycle_day"), track = Setup.Value(managed, "cycle_track");
                        DateTime parsed;
                        if (!DateTime.TryParseExact(day, "yyyy-MM-dd", System.Globalization.CultureInfo.InvariantCulture, System.Globalization.DateTimeStyles.None, out parsed) || parsed.Year < 2000 || parsed.Year > 2100 || (track != "hot" && track != "cold")) throw new InvalidDataException();
                        // The explicit opt-in is consumed once before SCM activation.
                        // Failure preserves its original journal, never re-arms it.
                        if (Run(Agent, "cycle-arm --state \"" + Root + "\" --day " + day + " --track " + track + " --connector linxbig-sold-map-v1") != 0) throw new InvalidDataException();
                    }
                    using (var service = new ServiceController("CRMFAgent"))
                    {
                        service.Refresh(); if (service.Status != ServiceControllerStatus.Stopped) throw new InvalidDataException();
                        if (Run(Path.Combine(Environment.SystemDirectory, "sc.exe"), "config CRMFAgent start= auto") != 0) throw new InvalidDataException();
                        service.Start(); service.WaitForStatus(ServiceControllerStatus.Running, TimeSpan.FromSeconds(60));
                    }
                    break;
                default: throw new InvalidOperationException();
            }
        }
    }
}
