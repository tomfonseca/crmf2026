// Pure preflight. A report is an observation, never authority to configure/reset.
using System;
using System.Collections.Generic;

namespace CRMF.WpfSetup
{
    internal sealed class InstallationFacts
    {
        internal bool InspectionComplete, PathsNotRedirected, ExpectedArchitecture, SameVersion;
        internal bool AgentHashMatches, UpdaterHashMatches, ProductInstalled;
        internal bool ServiceExists, ServiceStopped, ServiceManual, ServiceAccountMatches, ServiceImageMatches;
        internal bool OriginalStateAbsent, OtherArchitectureAbsent, JournalConsistent;
    }
    internal static class InstallationAssessment
    {
        internal static string[] Issues(InstallationFacts facts)
        {
            if (facts == null) return new[] { "inspection_unconfirmed" };
            var issues = new List<string>();
            if (!facts.InspectionComplete) issues.Add("inspection_unconfirmed");
            if (!facts.PathsNotRedirected) issues.Add("path_unconfirmed");
            if (!facts.ExpectedArchitecture) issues.Add("architecture_unconfirmed");
            if (!facts.SameVersion) issues.Add("version_unconfirmed");
            if (!facts.AgentHashMatches) issues.Add("agent_integrity_unconfirmed");
            if (!facts.UpdaterHashMatches) issues.Add("updater_integrity_unconfirmed");
            if (!facts.ProductInstalled) issues.Add("msi_product_unconfirmed");
            if (!facts.ServiceExists) issues.Add("service_unconfirmed");
            if (!facts.ServiceStopped) issues.Add("service_stopped_unconfirmed");
            if (!facts.ServiceManual) issues.Add("service_manual_unconfirmed");
            if (!facts.ServiceAccountMatches) issues.Add("service_account_unconfirmed");
            if (!facts.ServiceImageMatches) issues.Add("service_image_unconfirmed");
            if (!facts.OriginalStateAbsent) issues.Add("agent_state_absence_unconfirmed_preserve_original_identity");
            if (!facts.OtherArchitectureAbsent) issues.Add("other_installation_absence_unconfirmed");
            if (!facts.JournalConsistent) issues.Add("journal_unconfirmed_preserve_original_attempt");
            return issues.ToArray();
        }
        internal static bool Compatible(InstallationFacts facts) { return Issues(facts).Length == 0; }
        internal static bool PEArchitectureMatches(byte[] prefix, string architecture)
        {
            if (prefix == null || prefix.Length < 64 || prefix[0] != 0x4d || prefix[1] != 0x5a) return false;
            uint offset = (uint)prefix[60] | ((uint)prefix[61] << 8) | ((uint)prefix[62] << 16) | ((uint)prefix[63] << 24);
            if (offset < 64 || offset > 1024 * 1024 || offset + 6 > prefix.Length) return false;
            int index = (int)offset;
            if (prefix[index] != 0x50 || prefix[index + 1] != 0x45 || prefix[index + 2] != 0 || prefix[index + 3] != 0) return false;
            int machine = prefix[index + 4] | prefix[index + 5] << 8;
            return architecture == "amd64" ? machine == 0x8664 : architecture == "386" && machine == 0x014c;
        }
    }
}
