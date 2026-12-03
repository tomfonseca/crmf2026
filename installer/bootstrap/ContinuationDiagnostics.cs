// Standalone operator-run READ-ONLY tool. No operational bootstrap is linked.
using System;
using System.Collections.Generic;
using System.IO;
using System.Reflection;
using System.Security.Principal;
using System.Text;
using System.Text.RegularExpressions;
using System.Windows.Forms;

namespace CRMF.WpfSetup
{
    internal static class ContinuationDiagnostics
    {
        [STAThread] static int Main(string[] args)
        {
            try
            {
                Setup.Initialize();
                if (args.Length == 1 && args[0] == "--self-test")
                {
                    foreach (var arch in new[] { "amd64", "386" })
                    {
                        foreach (var kind in new[] { "agent", "updater", "msi" })
                            if (!Regex.IsMatch(Setup.Value(Setup.Metadata, arch + "_" + kind + "_sha256"), "^[a-f0-9]{64}$")) return 1;
                        Guid product;
                        if (!Guid.TryParseExact(Setup.Value(Setup.Metadata, arch + "_product_code"), "B", out product) || product == Guid.Empty) return 1;
                    }
                    Console.WriteLine("{\"metadata_verified\":true,\"host_inspected\":false,\"configuration_authorized\":false}"); return 0;
                }
                if (args.Length != 0) return 2;
                if (!new WindowsPrincipal(WindowsIdentity.GetCurrent()).IsInRole(WindowsBuiltInRole.Administrator))
                    throw new InvalidOperationException("Diagnóstico administrativo não confirmado; nenhuma permissão será alterada.");
                var facts = NativeInstallationProbe.Read();
                string[] issues = InstallationAssessment.Issues(facts);
                var observations = new Dictionary<string, object>();
                foreach (var field in typeof(InstallationFacts).GetFields(BindingFlags.Instance | BindingFlags.NonPublic)) observations[field.Name] = field.GetValue(facts);
                var report = new Dictionary<string, object> {
                    {"mode","read-only-continuation-preflight"}, {"at",DateTime.UtcNow.ToString("o")},
                    {"version",Setup.Value(Setup.Metadata,"version")}, {"arch",Setup.Architecture},
                    {"observations",observations}, {"issues",issues}, {"compatible_files_only",issues.Length == 0},
                    {"configuration_authorized",false}, {"production_approved",false}, {"signature_trust_evaluated",false},
                    {"installation_or_repair_called",false}, {"service_changed",false}, {"acl_changed",false},
                    {"agent_executed",false}, {"agent_state_contents_read",false}, {"erp_contacted",false},
                    {"original_installation_journal_modified",false}, {"effective_virtual_account_acl_accepted",false}
                };
                string path = Path.Combine(AppDomain.CurrentDomain.BaseDirectory, "continuacao-diagnostico-" + DateTime.UtcNow.ToString("yyyyMMddTHHmmssZ") + "-" + Guid.NewGuid().ToString("N") + ".json");
                using (var file = new FileStream(path, FileMode.CreateNew, FileAccess.Write, FileShare.None))
                {
                    byte[] bytes = Encoding.UTF8.GetBytes(Setup.Json.Serialize(report));
                    file.Write(bytes, 0, bytes.Length); file.Flush(true);
                }
                string state = issues.Length == 0 ? "Comparação de arquivos/serviço compatível. Assinatura/custódia não homologadas. Isso NÃO autoriza configurar ou iniciar o agente." : "Continuação bloqueada ou não confirmada. Preserve a instalação original.";
                MessageBox.Show(state + "\n\nRelatório: " + path + "\n\nNenhum instalador/agente foi executado. Nenhum serviço ou ACL foi alterado. Não repita instaladores antigos. Informe: diagnóstico de continuação concluído.", "CRMF · Diagnóstico somente leitura", MessageBoxButtons.OK, MessageBoxIcon.Information);
                return facts.InspectionComplete ? 0 : 1;
            }
            catch
            {
                if (args.Length == 0) MessageBox.Show("Diagnóstico não confirmado. Nada foi configurado ou iniciado. Preserve os arquivos e informe esta mensagem; não altere permissões nem repita instaladores.", "CRMF · Diagnóstico somente leitura", MessageBoxButtons.OK, MessageBoxIcon.Warning);
                return 1;
            }
        }
    }
}
