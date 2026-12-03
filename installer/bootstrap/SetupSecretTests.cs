// Synthetic secrets only. Child commands are stateless protocol checks, never setup/pair.
using System;
using System.IO;
using System.Security;
using System.Threading;
using System.Threading.Tasks;

namespace CRMF.WpfSetup
{
    internal static class SetupSecretTests
    {
        sealed class BrokenStream : MemoryStream
        {
            public override void Write(byte[] buffer, int offset, int count)
            { if (Position >= 11) throw new IOException("Synthetic pipe failure"); base.Write(buffer, offset, count); }
        }
        static SecureString Secure(string text) { var value = new SecureString(); foreach (char c in text) value.AppendChar(c); value.MakeReadOnly(); return value; }
        static void Reject(Action action) { try { action(); } catch (InvalidDataException) { return; } throw new Exception("Secret guard missing"); }
#if CRMF_SETUP_TEST
        internal static int Probe(string mode)
        {
            // Read through EOF first: a parent that keeps stdin open cannot pass.
            using (var input = Console.OpenStandardInput()) input.CopyTo(Stream.Null);
            byte[] noise = new byte[4096];
            using (var output = Console.OpenStandardOutput())
            using (var error = Console.OpenStandardError())
                for (int i = 0; i < 128; i++) { output.Write(noise, 0, noise.Length); error.Write(noise, 0, noise.Length); }
            return mode == "nonzero" ? 23 : 0;
        }
#endif
        internal static string Run(string amd64, string x86)
        {
            int checks = 0;
            foreach (string value in new[] { "", "line\nbreak", "nul\0byte", new String('x', 1025), "\ud800" })
            {
                using (var secure = Secure(value))
                {
                    bool rejected = false;
                    try { using (var secret = SetupSecret.FromSecure(SetupAction.Configure, secure)) { } }
                    catch (ArgumentException) { rejected = true; }
                    catch (InvalidDataException) { rejected = true; }
                    if (!rejected) throw new Exception("Invalid input accepted"); checks++;
                }
            }
            using (var secure = Secure("ABCD1234"))
            using (var secret = SetupSecret.FromSecure(SetupAction.Pair, secure))
            using (var output = new MemoryStream())
            {
                Reject(delegate { secret.Validate(SetupAction.Configure); }); checks++;
                secret.WriteFrame(output, SetupAction.Pair);
                byte[] frame = output.ToArray();
                if (frame.Length != 19 || frame[0] != 67 || frame[8] != 2 || frame[9] != 0 || frame[10] != 8) throw new Exception("Frame mismatch");
                Array.Clear(frame, 0, frame.Length); checks++;
                Reject(delegate { secret.WriteFrame(output, SetupAction.Pair); }); checks++;
            }
            using (var secure = Secure("synthetic-password"))
            using (var secret = SetupSecret.FromSecure(SetupAction.Configure, secure))
            using (var broken = new BrokenStream())
            {
                bool rejected = false;
                try { secret.WriteFrame(broken, SetupAction.Configure); } catch (IOException) { rejected = true; }
                if (!rejected) throw new Exception("Broken pipe ignored"); checks++;
                Reject(delegate { secret.Validate(SetupAction.Configure); }); checks++;
            }
            using (var secure = Secure("ABCD1234"))
            using (var secret = SetupSecret.FromSecure(SetupAction.Pair, secure))
            {
                int sent = 0, denied = 0;
                Action send = delegate { using (var output = new MemoryStream()) { try { secret.WriteFrame(output, SetupAction.Pair); Interlocked.Increment(ref sent); } catch (InvalidDataException) { Interlocked.Increment(ref denied); } } };
                Parallel.Invoke(send, send);
                if (sent != 1 || denied != 1) throw new Exception("Concurrent secret reuse"); checks++;
            }
            foreach (string agent in new[] { amd64, x86 })
            {
                foreach (string text in new[] { "synthetic-password", "synthetic-\u00e7-password", new String('x', 1024) })
                using (var secure = Secure(text))
                using (var secret = SetupSecret.FromSecure(SetupAction.Configure, secure))
                {
                    if (SetupSecretTransport.Run(agent, "setup-input-check --purpose configure", SetupAction.Configure, secret) != 0) throw new Exception("Password protocol contract failed"); checks++;
                }
                using (var secure = Secure("ABCD1234"))
                using (var secret = SetupSecret.FromSecure(SetupAction.Pair, secure))
                {
                    if (SetupSecretTransport.Run(agent, "setup-input-check --purpose pair", SetupAction.Pair, secret) != 0) throw new Exception("Pair protocol contract failed"); checks++;
                }
                using (var secure = Secure("ABCD1234"))
                using (var secret = SetupSecret.FromSecure(SetupAction.Configure, secure))
                {
                    if (SetupSecretTransport.Run(agent, "setup-input-check --purpose pair", SetupAction.Configure, secret) == 0) throw new Exception("Purpose substitution accepted"); checks++;
                }
            }
#if CRMF_SETUP_TEST
            checks += SetupHandleTests.Run();
            foreach (string mode in new[] { "success", "nonzero" })
            using (var secure = Secure("synthetic-password"))
            using (var secret = SetupSecret.FromSecure(SetupAction.Configure, secure))
            {
                string fixture = System.Reflection.Assembly.GetExecutingAssembly().Location;
                int exit = SetupSecretTransport.Run(fixture, "--transport-probe " + mode, SetupAction.Configure, secret);
                if (exit != (mode == "nonzero" ? 23 : 0)) throw new Exception("Child exit/output/EOF contract failed"); checks++;
                Reject(delegate { secret.Validate(SetupAction.Configure); }); checks++;
            }
            using (var secure = Secure("synthetic-password"))
            using (var secret = SetupSecret.FromSecure(SetupAction.Configure, secure))
            {
                bool rejected = false;
                try { SetupSecretTransport.Run(Path.Combine(Path.GetTempPath(), Guid.NewGuid().ToString("N"), "absent.exe"), "", SetupAction.Configure, secret); }
                catch (InvalidDataException) { rejected = true; }
                if (!rejected) throw new Exception("Missing child accepted"); checks++;
                Reject(delegate { secret.Validate(SetupAction.Configure); }); checks++;
            }
#endif
            return "{\"secret_channel_checks\":" + checks + ",\"parent_pointer_bytes\":" + IntPtr.Size + ",\"native_effects_called\":false,\"synthetic_secrets_only\":true}";
        }
    }
}
