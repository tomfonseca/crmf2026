// Synthetic-only checks. No NativeSetupEffects, SCM, MSI, DPAPI, ERP or network.
using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Threading;

namespace CRMF.WpfSetup
{
    internal static class SetupFlowTests
    {
        sealed class MemoryEffects : ISetupEffects
        {
            internal readonly List<SetupAction> Calls = new List<SetupAction>();
            internal SetupAction? Fail;
            internal Action During;
            internal InstallationFacts Continuation;
            public void Perform(SetupAction action, Dictionary<string, object> managed, SetupSecret secret)
            {
                Calls.Add(action);
                if (action == SetupAction.ContinueExisting && !InstallationAssessment.Compatible(Continuation)) throw new InvalidDataException("Synthetic incompatible installation");
                if (action == SetupAction.Configure)
                {
                    Check(managed != null && managed.Count == 6, "Actual managed profile");
                    Check(!managed.ContainsKey("password") && !managed.ContainsKey("code"), "No secrets");
                }
                if (During != null) During();
                if (Fail == action) throw new IOException("Synthetic uncertain effect");
            }
        }
        static int checks;
        static readonly SourceInput Input = new SourceInput("127.0.0.1", 3306, "synthetic_reader", 1);
        static void Check(bool condition, string message) { if (!condition) throw new Exception(message); checks++; }
        static void Reject(Action action)
        {
            bool rejected = false;
            try { action(); }
            catch (InvalidOperationException) { rejected = true; }
            catch (InvalidDataException) { rejected = true; }
            Check(rejected, "Operation should have been rejected");
        }
        static string Profile()
        {
            return Setup.Json.Serialize(new Dictionary<string, object> {
                {"schema_version",1}, {"expected_device_id","11111111-1111-4111-8111-111111111111"},
                {"expected_tenant_id","22222222-2222-4222-8222-222222222222"}, {"expected_store_id","33333333-3333-4333-8333-333333333333"},
                {"device_name","Synthetic device"}, {"store_name","Synthetic store"}, {"network_name","Synthetic network"},
                {"origin",Setup.Value(Setup.Metadata,"origin")}, {"download_url","https://qg.synthetic.invalid/setup.exe"},
                {"timezone","America/Sao_Paulo"}, {"erp","linx_big"}, {"interval_seconds",5400}
            });
        }
        static SetupSecret SyntheticSecret(SetupAction action)
        {
            using (var secure = new System.Security.SecureString())
            {
                foreach (char value in action == SetupAction.Pair ? "ABCD1234" : "synthetic-password") secure.AppendChar(value);
                return SetupSecret.FromSecure(action, secure);
            }
        }
        static SetupFlow Ready(MemoryEffects effects, bool graphical = false)
        { var flow = new SetupFlow(true, false, effects, graphical); flow.LoadProfile(Profile()); return flow; }
        static SetupFlow At(int steps, MemoryEffects effects, bool graphical = false)
        {
            var flow = Ready(effects, graphical);
            for (int i = 0; i < steps; i++)
            {
                var action = (SetupAction)i;
                using (var secret = graphical && (i == 1 || i == 2) ? SyntheticSecret(action) : null) flow.Execute(action, Input, true, secret);
            }
            return flow;
        }
        static InstallationFacts CompatibleFacts()
        {
            var facts = new InstallationFacts();
            foreach (var field in typeof(InstallationFacts).GetFields(System.Reflection.BindingFlags.Instance | System.Reflection.BindingFlags.NonPublic)) field.SetValue(facts, true);
            return facts;
        }
        internal static int Run()
        {
            checks = 0;
            {
                var bound = Setup.Object(Profile()); bound["schema_version"] = 2; bound["source_store"] = 17;
                var parsed = Setup.Profile(Setup.Json.Serialize(bound));
                Check(parsed.ContainsKey("source_store"), "Bound profile preserves ERP key");
                Reject(delegate { Setup.ManagedProfile(parsed, "127.0.0.1", 3306, "synthetic_reader", 18); });
                Setup.ManagedProfile(parsed, "127.0.0.1", 3306, "synthetic_reader", 17); checks++;
                bound["schema_version"] = 1; Reject(delegate { Setup.Profile(Setup.Json.Serialize(bound)); });
                bound["schema_version"] = 2; bound.Remove("source_store"); Reject(delegate { Setup.Profile(Setup.Json.Serialize(bound)); });
                foreach (object value in new object[] { 0, -1, "17", null, 2147483648L }) {
                    bound["source_store"] = value; Reject(delegate { Setup.Profile(Setup.Json.Serialize(bound)); });
                }
            }
            foreach (bool graphical in new[] { false, true })
            {
                var effects = new MemoryEffects();
                var flow = new SetupFlow(true, false, effects, graphical, true); flow.LoadProfile(Profile());
                flow.Execute(SetupAction.Install, null, false);
                using (var secret = graphical ? SyntheticSecret(SetupAction.Configure) : null) flow.Execute(SetupAction.TestConnection, Input, false, secret);
                Check(flow.Stage == SetupStage.Installed && !flow.Can(SetupAction.Pair), "Test cannot save identity or enable pairing");
                Check(effects.Calls.SequenceEqual(new[] { SetupAction.Install, SetupAction.TestConnection }), "Test-only effect");
                using (var secret = graphical ? SyntheticSecret(SetupAction.Configure) : null) flow.Execute(SetupAction.Configure, Input, false, secret);
                Check(flow.Stage == SetupStage.Configured, "Save remains separate after test");
                var unsupported = At(1, new MemoryEffects(), graphical);
                Reject(delegate { unsupported.Execute(SetupAction.TestConnection, Input, false); });
            }
            var factFields = typeof(InstallationFacts).GetFields(System.Reflection.BindingFlags.Instance | System.Reflection.BindingFlags.NonPublic);
            Check(factFields.Length == 15, "All continuation gates covered");
            for (int mask = 0; mask < (1 << factFields.Length); mask++)
            {
                var facts = new InstallationFacts();
                for (int bit = 0; bit < factFields.Length; bit++) factFields[bit].SetValue(facts, (mask & (1 << bit)) != 0);
                Check(InstallationAssessment.Compatible(facts) == (mask == (1 << factFields.Length) - 1), "Continuation needs every positive gate");
            }
            Check(!InstallationAssessment.Compatible(null), "Unknown is not compatible");
            byte[] pe = new byte[134]; pe[0] = 0x4d; pe[1] = 0x5a; pe[60] = 128; pe[128] = 0x50; pe[129] = 0x45; pe[132] = 0x64; pe[133] = 0x86;
            Check(InstallationAssessment.PEArchitectureMatches(pe, "amd64"), "AMD64 PE accepted");
            Check(!InstallationAssessment.PEArchitectureMatches(pe, "386"), "Cross architecture blocked");
            Check(!InstallationAssessment.PEArchitectureMatches(pe, "arm64"), "Unsupported architecture blocked");
            Check(!InstallationAssessment.PEArchitectureMatches(null, "amd64"), "Missing header blocked");
            Check(!InstallationAssessment.PEArchitectureMatches(new byte[64], "amd64"), "Invalid DOS header blocked");
            pe[132] = 0x4c; pe[133] = 0x01;
            Check(InstallationAssessment.PEArchitectureMatches(pe, "386"), "I386 PE accepted");
            Check(!InstallationAssessment.PEArchitectureMatches(pe, "amd64"), "I386 is not AMD64");
            pe[61] = 0xff; pe[62] = 0xff; pe[63] = 0xff;
            Check(!InstallationAssessment.PEArchitectureMatches(pe, "386"), "Out of bounds PE header blocked");
            pe[61] = pe[62] = pe[63] = 0; pe[60] = 32;
            Check(!InstallationAssessment.PEArchitectureMatches(pe, "386"), "PE cannot overlap DOS header");
            foreach (bool existing in new[] { false, true })
            {
                var effects = new MemoryEffects(); var flow = new SetupFlow(false, existing, effects);
                foreach (SetupAction action in Enum.GetValues(typeof(SetupAction)))
                { Check(!flow.Can(action), "Unsigned/existing gate"); Reject(delegate { flow.Execute(action, Input, true); }); }
                Check(effects.Calls.Count == 0, "No effects on gated flow");
            }
            {
                var effects = new MemoryEffects(); var flow = new SetupFlow(true, true, effects);
                Check(!flow.Can(SetupAction.ContinueExisting), "Existing requires selected profile");
                flow.LoadProfile(Profile());
                foreach (var action in new[] { SetupAction.Install, SetupAction.Configure, SetupAction.Pair, SetupAction.Activate }) Reject(delegate { flow.Execute(action, Input, true); });
                Check(effects.Calls.Count == 0, "Existing is not adoption authority");
                Reject(delegate { flow.Execute(SetupAction.ContinueExisting, null, false); });
                Check(flow.Stage == SetupStage.Unconfirmed && effects.Calls.Count == 1, "Failed live inspection cannot advance");
            }
            {
                var effects = new MemoryEffects { Continuation = CompatibleFacts() };
                var flow = new SetupFlow(true, true, effects); flow.LoadProfile(Profile());
                flow.Execute(SetupAction.ContinueExisting, null, false);
                Check(flow.Stage == SetupStage.Installed && !flow.Can(SetupAction.Install), "Continue skips MSI installation");
                Reject(delegate { flow.LoadProfile(Profile()); });
                flow.Execute(SetupAction.Configure, Input, false);
                flow.Execute(SetupAction.Pair, null, true); flow.Execute(SetupAction.Activate, null, false);
                Check(effects.Calls.SequenceEqual(new[] { SetupAction.ContinueExisting, SetupAction.Configure, SetupAction.Pair, SetupAction.Activate }), "No reinstall during continuation");
            }
            {
                var effects = new MemoryEffects(); var flow = new SetupFlow(true, false, effects);
                Reject(delegate { flow.Execute(SetupAction.Install, null, false); });
                flow.LoadProfile(Profile());
                var copy = flow.Profile; copy["expected_device_id"] = "forged";
                Check((string)flow.Profile["expected_device_id"] != "forged", "Profile defensive copy");
                Reject(delegate { flow.LoadProfile("{}"); });
                Check(flow.Profile == null && !flow.Can(SetupAction.Install), "Invalid replacement clears old profile");
                flow.LoadProfile(Profile()); flow.ClearProfile(); Check(!flow.Can(SetupAction.Install), "Read failure cannot retain old authorization");
            }
            {
                var effects = new MemoryEffects(); var flow = Ready(effects);
                foreach (var action in new[] { SetupAction.Configure, SetupAction.Pair, SetupAction.Activate }) Reject(delegate { flow.Execute(action, Input, true); });
                Check(effects.Calls.Count == 0, "No out-of-order effects");
                flow.Execute(SetupAction.Install, null, false);
                Reject(delegate { flow.LoadProfile(Profile()); });
                Reject(delegate { flow.Execute(SetupAction.Configure, new SourceInput("192.0.2.1", 3306, "root", 1), true); });
                Check(flow.Stage == SetupStage.Installed && effects.Calls.Count == 1, "Invalid input is not uncertain write");
                flow.Execute(SetupAction.Configure, Input, false);
                Check(effects.Calls.SequenceEqual(new[] { SetupAction.Install, SetupAction.Configure }), "Diagnosis does not pair");
                Reject(delegate { flow.Execute(SetupAction.Pair, null, false); });
                flow.Execute(SetupAction.Pair, null, true); flow.Execute(SetupAction.Activate, null, false);
                Check(flow.Stage == SetupStage.Complete && effects.Calls.Count == 4, "Ordered success");
                foreach (SetupAction action in Enum.GetValues(typeof(SetupAction))) Reject(delegate { flow.Execute(action, Input, true); });
            }
            for (int failed = 0; failed < 4; failed++)
            {
                var effects = new MemoryEffects(); var flow = At(failed, effects); effects.Fail = (SetupAction)failed;
                bool threw = false; try { flow.Execute((SetupAction)failed, Input, true); } catch (IOException) { threw = true; }
                Check(threw && flow.Stage == SetupStage.Unconfirmed && !flow.Busy, "Uncertain freezes progression");
                int calls = effects.Calls.Count;
                foreach (SetupAction action in Enum.GetValues(typeof(SetupAction))) Reject(delegate { flow.Execute(action, Input, true); });
                Reject(delegate { flow.LoadProfile(Profile()); });
                Check(calls == effects.Calls.Count && flow.Profile != null, "Original profile preserved, no retry");
            }
            {
                var effects = new MemoryEffects(); var flow = Ready(effects);
                using (var entered = new ManualResetEventSlim(false)) using (var leave = new ManualResetEventSlim(false))
                {
                    effects.During = delegate { entered.Set(); if (!leave.Wait(TimeSpan.FromSeconds(10))) throw new TimeoutException(); };
                    var operation = Task.Run(delegate { flow.Execute(SetupAction.Install, null, false); });
                    try
                    {
                        Check(entered.Wait(TimeSpan.FromSeconds(10)) && flow.Busy, "Busy observable");
                        Reject(delegate { flow.Execute(SetupAction.Install, null, false); });
                        Reject(delegate { flow.LoadProfile(Profile()); });
                    }
                    finally { leave.Set(); }
                    operation.GetAwaiter().GetResult();
                    Check(effects.Calls.Count == 1 && flow.Stage == SetupStage.Installed, "No concurrent duplicate write");
                }
            }
            {
                var effects = new MemoryEffects(); var flow = At(1, effects, true);
                Reject(delegate { flow.Execute(SetupAction.Configure, Input, false); });
                using (var wrong = SyntheticSecret(SetupAction.Pair)) Reject(delegate { flow.Execute(SetupAction.Configure, Input, false, wrong); });
                Check(effects.Calls.Count == 1 && flow.Stage == SetupStage.Installed, "Invalid secret cannot start an effect");
                using (var password = SyntheticSecret(SetupAction.Configure)) flow.Execute(SetupAction.Configure, Input, false, password);
                using (var pairing = SyntheticSecret(SetupAction.Pair))
                {
                    Reject(delegate { flow.Execute(SetupAction.Pair, null, false, pairing); });
                    Check(effects.Calls.Count == 2, "Secret does not bypass destination confirmation");
                    effects.Fail = SetupAction.Pair;
                    try { flow.Execute(SetupAction.Pair, null, true, pairing); } catch (IOException) { }
                    Check(flow.Stage == SetupStage.Unconfirmed, "Pipe effect uncertainty is terminal");
                    Reject(delegate { flow.Execute(SetupAction.Pair, null, true, pairing); });
                }
            }
            var app = Program.Application();
            foreach (bool graphical in new[] { false, true })
            for (int scene = 0; scene < 9; scene++) for (int theme = 0; theme < 2; theme++)
            {
                var effects = new MemoryEffects(); SetupFlow flow;
                if (scene < 5) flow = At(scene, effects, graphical);
                else if (scene == 5)
                {
                    flow = Ready(effects, graphical); effects.Fail = SetupAction.Install;
                    try { flow.Execute(SetupAction.Install, null, false); } catch (IOException) { }
                }
                else if (scene == 8) { effects.Continuation = CompatibleFacts(); flow = new SetupFlow(true, true, effects, graphical); flow.LoadProfile(Profile()); }
                else flow = new SetupFlow(false, scene == 7, effects, graphical);
                var window = new WpfWizard(flow, true) { ShowInTaskbar = false };
                window.TestTheme(theme); window.Show();
                Dispatcher.CurrentDispatcher.Invoke(DispatcherPriority.ApplicationIdle, new Action(delegate { }));
                window.Validate(); Check(true, "WPF state/theme layout");
                window.ValidateIntroduction(); Check(true, "Welcome/prerequisites never invoke effects"); window.Close();
            }
            app.Shutdown(); return checks;
        }
    }
}
