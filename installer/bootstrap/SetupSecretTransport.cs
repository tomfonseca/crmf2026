// Caller must verify the distribution and exact child binary before Run.
// No named/public endpoint. Only three explicit stdio handles enter the child.
using System;
using System.IO;
using System.Threading.Tasks;

namespace CRMF.WpfSetup
{
    internal static class SetupSecretTransport
    {
        static void Discard(Stream input)
        {
            byte[] buffer = new byte[4096];
            try { while (input.Read(buffer, 0, buffer.Length) != 0) { } }
            finally { Array.Clear(buffer, 0, buffer.Length); }
        }
        internal static int Run(string executable, string nonsecretArguments, SetupAction action, SetupSecret secret)
        {
            if (secret == null) throw new InvalidDataException("Setup input required");
            secret.Validate(action);
            try
            {
                using (var process = SetupChildProcess.Start(executable, nonsecretArguments))
                {
                    var outputStream = process.Output;
                    var errorStream = process.Error;
                    var stdout = Task.Run(delegate { Discard(outputStream); });
                    var stderr = Task.Run(delegate { Discard(errorStream); });
                    // Write binary bytes directly, never StreamWriter text/preamble. Closing
                    // this stream supplies the required EOF, even after a partial-frame error.
                    using (var pipe = process.Input) secret.WriteFrame(pipe, action);
                    if (!process.WaitForExit(120000) || !Task.WaitAll(new[] { stdout, stderr }, 5000))
                        throw new InvalidDataException("Setup outcome unconfirmed; preserve original state, do not retry");
                    return process.ExitCode;
                }
            }
            finally { secret.Dispose(); }
            // Never kill/restart a child after an uncertain write or fall back to console.
        }
    }
}
