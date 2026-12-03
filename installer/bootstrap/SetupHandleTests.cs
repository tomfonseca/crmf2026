// Synthetic Windows inheritance regression. Entire fixture excluded from release.
#if CRMF_SETUP_TEST
using System;
using System.IO;
using System.Runtime.InteropServices;
using System.Security;
using System.Text;
using Microsoft.Win32.SafeHandles;

namespace CRMF.WpfSetup
{
    internal static class SetupHandleTests
    {
        static readonly byte[] Marker = Encoding.ASCII.GetBytes("CRMF_SYNTHETIC_AMBIENT_HANDLE_v1");
        [StructLayout(LayoutKind.Sequential)]
        struct Security { internal int size; internal IntPtr descriptor; internal int inherit; }
        [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
        struct Startup
        {
            internal int cb; internal IntPtr reserved, desktop, title;
            internal int x, y, xSize, ySize, xCount, yCount, fill, flags;
            internal short show, reservedBytes; internal IntPtr reservedData, stdin, stdout, stderr;
        }
        [StructLayout(LayoutKind.Sequential)]
        struct ProcessInfo { internal IntPtr process, thread; internal uint processId, threadId; }
        [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
        [DllImport("kernel32.dll", ExactSpelling = true, SetLastError = true)]
        static extern bool CreatePipe(out SafeFileHandle read, out SafeFileHandle write, ref Security security, uint bytes);
        [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
        [DllImport("kernel32.dll", ExactSpelling = true, SetLastError = true)]
        static extern bool PeekNamedPipe(IntPtr pipe, byte[] buffer, uint size, out uint read, out uint available, out uint remaining);
        [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
        [DllImport("kernel32.dll", ExactSpelling = true, CharSet = CharSet.Unicode, SetLastError = true)]
        static extern bool CreateProcessW(string application, StringBuilder args, IntPtr processSecurity, IntPtr threadSecurity, bool inherit, uint flags, IntPtr environment, string directory, ref Startup startup, out ProcessInfo process);
        [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
        [DllImport("kernel32.dll", ExactSpelling = true)]
        static extern uint WaitForSingleObject(SafeFileHandle handle, uint milliseconds);
        [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
        [DllImport("kernel32.dll", ExactSpelling = true)]
        static extern bool GetExitCodeProcess(SafeFileHandle handle, out uint code);
        internal static int Probe(string number, bool consume)
        {
            if (consume) using (var input = Console.OpenStandardInput()) input.CopyTo(Stream.Null);
            long value;
            if (!Int64.TryParse(number, System.Globalization.NumberStyles.None, System.Globalization.CultureInfo.InvariantCulture, out value) || value <= 0) return 2;
            byte[] buffer = new byte[Marker.Length]; uint read, available, remaining;
            try
            {
                // Peek is nonblocking: a reused numeric handle cannot cause an unbounded read.
                if (!PeekNamedPipe(new IntPtr(value), buffer, (uint)buffer.Length, out read, out available, out remaining) || read != Marker.Length) return 0;
                for (int i = 0; i < buffer.Length; i++) if (buffer[i] != Marker[i]) return 0;
                return 23; // Actual marker visible, not merely a coincidentally valid handle value.
            }
            finally { Array.Clear(buffer, 0, buffer.Length); }
        }
        static void PositiveControl(string fixture, string number)
        {
            var startup = new Startup(); startup.cb = Marshal.SizeOf(typeof(Startup));
            ProcessInfo created;
            // Deliberately broad inheritance ONLY in this positive-control fixture.
            if (!CreateProcessW(fixture, new StringBuilder("\"" + fixture + "\" --ambient-probe " + number), IntPtr.Zero, IntPtr.Zero, true, 0x08000000, IntPtr.Zero, Path.GetDirectoryName(fixture), ref startup, out created)) throw new Exception("Synthetic positive control unavailable");
            using (var process = new SafeFileHandle(created.process, true))
            using (var thread = new SafeFileHandle(created.thread, true))
            {
                uint exit;
                if (WaitForSingleObject(process, 30000) != 0 || !GetExitCodeProcess(process, out exit) || exit != 23) throw new Exception("Ambient marker positive control failed");
            }
        }
        internal static int Run()
        {
            var security = new Security { size = Marshal.SizeOf(typeof(Security)), inherit = 1 };
            SafeFileHandle reader, writer;
            if (!CreatePipe(out reader, out writer, ref security, 4096)) throw new Exception("Synthetic marker pipe unavailable");
            using (reader)
            {
                using (var output = new FileStream(writer, FileAccess.Write)) output.Write(Marker, 0, Marker.Length);
                string fixture = System.Reflection.Assembly.GetExecutingAssembly().Location;
                string number = reader.DangerousGetHandle().ToInt64().ToString(System.Globalization.CultureInfo.InvariantCulture);
                PositiveControl(fixture, number);
                using (var secure = new SecureString())
                {
                    foreach (char c in "synthetic-password") secure.AppendChar(c);
                    using (var secret = SetupSecret.FromSecure(SetupAction.Configure, secure))
                    {
                        if (SetupSecretTransport.Run(fixture, "--handle-probe " + number, SetupAction.Configure, secret) != 0) throw new Exception("Ambient handle inherited by curated child");
                        bool consumed = false;
                        try { secret.Validate(SetupAction.Configure); } catch (InvalidDataException) { consumed = true; }
                        if (!consumed) throw new Exception("Synthetic input retained");
                    }
                }
                GC.KeepAlive(reader);
            }
            return 3;
        }
    }
}
#endif
