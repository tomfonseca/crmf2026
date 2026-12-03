// Read-only installation preflight. No process execution, DPAPI or agent-state reads.
using System;
using System.Collections.Generic;
using System.IO;
using System.Runtime.InteropServices;
using System.Security.AccessControl;
using System.Security.Principal;
using System.ServiceProcess;
using System.Text;
using System.Text.RegularExpressions;
using Microsoft.Win32;

namespace CRMF.WpfSetup
{
    internal static class NativeInstallationProbe
    {
        [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
        [DllImport("msi.dll", CharSet = CharSet.Unicode, ExactSpelling = true)]
        static extern int MsiQueryProductStateW(string product);
        [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
        [DllImport("msi.dll", CharSet = CharSet.Unicode, ExactSpelling = true)]
        static extern uint MsiGetProductInfoW(string product, string property, StringBuilder value, ref uint length);
        static bool Exists(string path)
        {
            try { File.GetAttributes(path); return true; }
            catch (FileNotFoundException) { return false; }
            catch (DirectoryNotFoundException) { return false; }
        }
        static void NoReparse(string path)
        {
            if (!Path.IsPathRooted(path) || path.StartsWith(@"\\") || path.IndexOf(':', 2) >= 0) throw new InvalidDataException();
            var drive = new DriveInfo(Path.GetPathRoot(path));
            if (drive.DriveType != DriveType.Fixed || !String.Equals(drive.DriveFormat, "NTFS", StringComparison.OrdinalIgnoreCase)) throw new InvalidDataException();
            for (var item = new DirectoryInfo(path); item != null; item = item.Parent)
                if (Exists(item.FullName) && (File.GetAttributes(item.FullName) & FileAttributes.ReparsePoint) != 0) throw new InvalidDataException();
        }
        static string HashFile(string path)
        {
            NoReparse(path);
            using (var file = new FileStream(path, FileMode.Open, FileAccess.Read, FileShare.Read))
            {
                if (file.Length <= 0 || file.Length > 64 * 1024 * 1024) throw new InvalidDataException();
                return Setup.Hash(file);
            }
        }
        static bool MachineMatches(string path, string arch)
        {
            NoReparse(path);
            using (var file = new FileStream(path, FileMode.Open, FileAccess.Read, FileShare.Read))
            {
                byte[] prefix = new byte[1024 * 1024 + 6]; int count = 0, read;
                while (count < prefix.Length && (read = file.Read(prefix, count, prefix.Length - count)) > 0) count += read;
                if (count != prefix.Length) Array.Resize(ref prefix, count);
                return InstallationAssessment.PEArchitectureMatches(prefix, arch);
            }
        }
        static void PrivateAcl(string path, bool directory)
        {
            FileSystemSecurity acl = directory ? (FileSystemSecurity)Directory.GetAccessControl(path) : File.GetAccessControl(path);
            string owner = ((SecurityIdentifier)acl.GetOwner(typeof(SecurityIdentifier))).Value;
            if (owner != "S-1-5-18" && owner != "S-1-5-32-544") throw new InvalidDataException();
            if (directory && !acl.AreAccessRulesProtected) throw new InvalidDataException();
            var allowed = new HashSet<string>(StringComparer.Ordinal);
            foreach (FileSystemAccessRule rule in acl.GetAccessRules(true, true, typeof(SecurityIdentifier)))
            {
                string sid = ((SecurityIdentifier)rule.IdentityReference).Value;
                if (rule.AccessControlType != AccessControlType.Allow || (sid != "S-1-5-18" && sid != "S-1-5-32-544") ||
                    (rule.FileSystemRights & FileSystemRights.FullControl) != FileSystemRights.FullControl) throw new InvalidDataException();
                allowed.Add(sid);
            }
            if (allowed.Count != 2) throw new InvalidDataException();
        }
        static Dictionary<string, object> Journal(string path)
        {
            NoReparse(path); PrivateAcl(path, false);
            using (var stream = new FileStream(path, FileMode.Open, FileAccess.Read, FileShare.Read))
            {
                if (stream.Length > 8192) throw new InvalidDataException();
                using (var reader = new StreamReader(stream, new UTF8Encoding(false, true))) return Setup.Object(reader.ReadToEnd());
            }
        }
        static void Entries(string path, HashSet<string> expected)
        {
            var actual = new HashSet<string>(StringComparer.Ordinal);
            foreach (string entry in Directory.EnumerateFileSystemEntries(path))
            {
                if (!actual.Add(Path.GetFileName(entry)) || actual.Count > 70) throw new InvalidDataException();
            }
            if (!actual.SetEquals(expected)) throw new InvalidDataException();
        }
        static bool LabJournal(string parent, string arch)
        {
            string root = Path.Combine(parent, "CRMF-InstallTest");
            if (!Exists(root)) return true;
            object raw;
            if (!Setup.Metadata.TryGetValue("continuation_baseline", out raw)) return false;
            var pin = raw as Dictionary<string, object>;
            if (pin == null || pin.Count != 4) return false;
            string id = Setup.Value(pin, "attempt_id");
            if (!Regex.IsMatch(id, "^[a-f0-9]{32}$") || Setup.Value(pin, "arch") != arch || Setup.Value(pin, "product_code") != Setup.Value(Setup.Metadata, arch + "_product_code")) return false;
            string work = Path.Combine(root, id);
            NoReparse(root); NoReparse(work); PrivateAcl(root, true); PrivateAcl(work, true);
            Entries(root, new HashSet<string>(new[] { id, "attempt.lock", "resume-1619.lock" }, StringComparer.Ordinal));
            var files = new HashSet<string>(new[] { "agent.msi", "attempt.json", "msi-result.json", "resume-1619-attempt.json", "resume-1619-result.json" }, StringComparer.Ordinal);
            int reports = 0, count = 0;
            foreach (var path in Directory.EnumerateFileSystemEntries(work))
            {
                if (++count > 70) return false;
                if (Regex.IsMatch(Path.GetFileName(path), "^verified-[a-f0-9]{32}\\.json$"))
                {
                    if (++reports > 64) return false;
                    var verified = Journal(path);
                    if (verified.Count != 9 || !(verified["files_hash_verified"] is bool) || !(bool)verified["files_hash_verified"] ||
                        Setup.Value(verified, "service") != "CRMFAgent" || Setup.Value(verified, "state") != "Stopped" ||
                        Setup.Value(verified, "start") != "Manual" || Setup.Value(verified, "account") != @"NT SERVICE\CRMFAgent" ||
                        !(verified["erp_configured"] is bool) || (bool)verified["erp_configured"] ||
                        !(verified["paired"] is bool) || (bool)verified["paired"] ||
                        !(verified["production_approved"] is bool) || (bool)verified["production_approved"] ||
                        Setup.Value(verified, "agent_sddl").Length == 0) return false;
                    files.Add(Path.GetFileName(path));
                }
            }
            if (reports == 0) return false;
            Entries(work, files);
            NoReparse(Path.Combine(root, "attempt.lock")); NoReparse(Path.Combine(root, "resume-1619.lock"));
            PrivateAcl(Path.Combine(root, "attempt.lock"), false); PrivateAcl(Path.Combine(root, "resume-1619.lock"), false);
            using (var original = new FileStream(Path.Combine(root, "attempt.lock"), FileMode.Open, FileAccess.Read, FileShare.Read))
            using (var resumed = new FileStream(Path.Combine(root, "resume-1619.lock"), FileMode.Open, FileAccess.Read, FileShare.Read))
            {
                if (original.Length != 0 || resumed.Length != 0) return false;
                var attempt = Journal(Path.Combine(work, "attempt.json"));
                var first = Journal(Path.Combine(work, "msi-result.json"));
                var intent = Journal(Path.Combine(work, "resume-1619-attempt.json"));
                var result = Journal(Path.Combine(work, "resume-1619-result.json"));
                return attempt.Count == 5 && Setup.Value(attempt, "mode") == "local-installation-test" && Setup.Value(attempt, "arch") == arch &&
                    Setup.Value(attempt, "version") == Setup.Value(Setup.Metadata, "version") && Setup.Value(attempt, "at") == Setup.Value(pin, "prior_at") &&
                    attempt["service_start_allowed"] is bool && !(bool)attempt["service_start_allowed"] &&
                    first.Count == 1 && first["exit_code"] is int && (int)first["exit_code"] == 1619 &&
                    intent.Count == 6 && Setup.Value(intent, "mode") == "explicit-1619-continuation" && Setup.Value(intent, "original_attempt") == id &&
                    Setup.Value(intent, "at").Length >= 20 && Setup.Value(intent, "at").Length <= 40 &&
                    intent["prior_exit"] is int && (int)intent["prior_exit"] == 1619 &&
                    Setup.Value(intent, "msi_sha256") == Setup.Value(Setup.Metadata, arch + "_msi_sha256") &&
                    intent["service_start_allowed"] is bool && !(bool)intent["service_start_allowed"] &&
                    result.Count == 1 && result["exit_code"] is int && (int)result["exit_code"] == 0 &&
                    HashFile(Path.Combine(work, "agent.msi")) == Setup.Value(Setup.Metadata, arch + "_msi_sha256");
            }
        }
        internal static InstallationFacts Read(string ownScratch = null)
        {
            var facts = new InstallationFacts();
            try
            {
                string arch = Environment.Is64BitOperatingSystem ? "amd64" : "386";
                string program = Environment.GetFolderPath(Environment.SpecialFolder.ProgramFiles);
                string parent = Environment.GetFolderPath(Environment.SpecialFolder.CommonApplicationData);
                string root = Path.Combine(parent, "CRMF");
                string binary = Path.Combine(program, "CRMF");
                string agent = Path.Combine(binary, "versions", Setup.Value(Setup.Metadata, "version"), "agent.exe");
                foreach (string path in new[] { program, parent, root, binary, agent, Path.Combine(binary, "updater.exe") }) NoReparse(path);
                facts.PathsNotRedirected = true;
                facts.ExpectedArchitecture = arch == Setup.Architecture && MachineMatches(agent, arch) && MachineMatches(Path.Combine(binary, "updater.exe"), arch);
                facts.OriginalStateAbsent = !Exists(root);
                // Never open config.json, secrets.bin, state.db or spool to guess/adopt state.
                string other = Environment.GetFolderPath(Environment.SpecialFolder.ProgramFilesX86);
                if (other != "") NoReparse(other);
                facts.OtherArchitectureAbsent = other == "" || String.Equals(other, program, StringComparison.OrdinalIgnoreCase) || !Exists(Path.Combine(other, "CRMF"));
                facts.AgentHashMatches = HashFile(agent) == Setup.Value(Setup.Metadata, arch + "_agent_sha256");
                facts.UpdaterHashMatches = HashFile(Path.Combine(binary, "updater.exe")) == Setup.Value(Setup.Metadata, arch + "_updater_sha256");
                string product = Setup.Value(Setup.Metadata, arch + "_product_code"); Guid productId;
                if (!Guid.TryParseExact(product, "B", out productId) || productId == Guid.Empty) return facts;
                facts.ProductInstalled = MsiQueryProductStateW(product) == 5;
                var text = new StringBuilder(128); uint length = 127;
                facts.SameVersion = MsiGetProductInfoW(product, "VersionString", text, ref length) == 0 && text.ToString() == Setup.Value(Setup.Metadata, "version");
                using (var key = Registry.LocalMachine.OpenSubKey(@"SYSTEM\CurrentControlSet\Services\CRMFAgent", false))
                {
                    facts.ServiceExists = key != null;
                    if (key != null)
                    {
                        facts.ServiceManual = key.GetValue("Start") is int && (int)key.GetValue("Start") == 3;
                        facts.ServiceAccountMatches = String.Equals(key.GetValue("ObjectName") as string, @"NT SERVICE\CRMFAgent", StringComparison.OrdinalIgnoreCase);
                        string expected = "\"" + agent + "\" service --state \"" + root + "\"";
                        facts.ServiceImageMatches = String.Equals(key.GetValue("ImagePath") as string, expected, StringComparison.OrdinalIgnoreCase);
                    }
                }
                if (facts.ServiceExists) using (var service = new ServiceController("CRMFAgent")) { service.Refresh(); facts.ServiceStopped = service.Status == ServiceControllerStatus.Stopped; }
                facts.JournalConsistent = LabJournal(parent, arch);
                // Another bootstrap attempt, including incomplete configuration, cannot be adopted.
                foreach (string entry in Directory.EnumerateFileSystemEntries(parent, "CRMF-Setup-*"))
                    if (ownScratch == null || !String.Equals(entry, ownScratch, StringComparison.OrdinalIgnoreCase)) facts.JournalConsistent = false;
                facts.InspectionComplete = true;
            }
            catch { facts.InspectionComplete = false; }
            return facts;
        }
    }
}
