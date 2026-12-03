// Windows 10+ child launcher for the explicit secret channel only.
// Caller retains distribution/child trust authority. No shell, elevation, retry or kill.
using System;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;
using Microsoft.Win32.SafeHandles;

namespace CRMF.WpfSetup
{
    internal sealed class SetupChildProcess : IDisposable
    {
        internal readonly FileStream Input, Output, Error;
        SafeFileHandle process;
        SetupChildProcess(SafeFileHandle process, FileStream input, FileStream output, FileStream error)
        { this.process = process; Input = input; Output = output; Error = error; }
        [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
        struct StartupInfo
        {
            internal int cb;
            internal IntPtr reserved, desktop, title;
            internal int x, y, xSize, ySize, xCountChars, yCountChars, fillAttribute, flags;
            internal short showWindow, reservedBytes;
            internal IntPtr reservedData, stdin, stdout, stderr;
        }
        [StructLayout(LayoutKind.Sequential)]
        struct StartupInfoEx { internal StartupInfo info; internal IntPtr attributes; }
        [StructLayout(LayoutKind.Sequential)]
        struct ProcessInfo { internal IntPtr process, thread; internal uint processId, threadId; }
        [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
        [DllImport("kernel32.dll", ExactSpelling = true, SetLastError = true)]
        static extern bool CreatePipe(out SafeFileHandle read, out SafeFileHandle write, IntPtr security, uint size);
        [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
        [DllImport("kernel32.dll", ExactSpelling = true, SetLastError = true)]
        static extern bool DuplicateHandle(IntPtr sourceProcess, SafeFileHandle source, IntPtr targetProcess, out SafeFileHandle target, uint access, bool inherit, uint options);
        [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
        [DllImport("kernel32.dll", ExactSpelling = true, SetLastError = true)]
        static extern bool InitializeProcThreadAttributeList(IntPtr list, int count, uint flags, ref IntPtr bytes);
        [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
        [DllImport("kernel32.dll", ExactSpelling = true, SetLastError = true)]
        static extern bool UpdateProcThreadAttribute(IntPtr list, uint flags, IntPtr attribute, IntPtr value, IntPtr bytes, IntPtr previous, IntPtr returnedBytes);
        [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
        [DllImport("kernel32.dll", ExactSpelling = true)]
        static extern void DeleteProcThreadAttributeList(IntPtr list);
        [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
        [DllImport("kernel32.dll", ExactSpelling = true, CharSet = CharSet.Unicode, SetLastError = true)]
        static extern bool CreateProcessW(string application, StringBuilder command, IntPtr processSecurity, IntPtr threadSecurity, bool inherit, uint flags, IntPtr environment, string directory, ref StartupInfoEx startup, out ProcessInfo result);
        [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
        [DllImport("kernel32.dll", ExactSpelling = true, SetLastError = true)]
        static extern uint WaitForSingleObject(SafeFileHandle handle, uint milliseconds);
        [DefaultDllImportSearchPaths(DllImportSearchPath.System32)]
        [DllImport("kernel32.dll", ExactSpelling = true, SetLastError = true)]
        static extern bool GetExitCodeProcess(SafeFileHandle process, out uint exit);

        static InvalidDataException Unconfirmed() { return new InvalidDataException("Setup child unconfirmed; preserve original state, do not retry"); }
        static SafeFileHandle Inheritable(SafeFileHandle original)
        {
            SafeFileHandle duplicate;
            if (!DuplicateHandle(new IntPtr(-1), original, new IntPtr(-1), out duplicate, 0, true, 2))
            { if (duplicate != null) duplicate.Dispose(); throw Unconfirmed(); }
            return duplicate;
        }
        internal static SetupChildProcess Start(string executable, string nonsecretArguments)
        { return Start(executable,nonsecretArguments,null); }
        internal static SetupChildProcess Start(string executable,string nonsecretArguments,string privateTemporaryDirectory)
        {
            // lpApplicationName is explicit; no PATH/shell lookup or executable parsed from args.
            if (String.IsNullOrEmpty(executable) || executable.IndexOfAny(new[] { '"', '\0', '\r', '\n' }) >= 0 ||
                executable.StartsWith(@"\\", StringComparison.Ordinal) || !Path.IsPathRooted(executable) || Path.GetFullPath(executable) != executable ||
                nonsecretArguments == null || nonsecretArguments.Length > 8192 || nonsecretArguments.IndexOfAny(new[] { '\0', '\r', '\n' }) >= 0) throw Unconfirmed();
            SafeFileHandle inRead = null, inWrite = null, outRead = null, outWrite = null, errRead = null, errWrite = null;
            SafeFileHandle childIn = null, childOut = null, childErr = null, process = null;
            FileStream input = null, output = null, error = null;
            IntPtr attributes = IntPtr.Zero, handles = IntPtr.Zero;
            bool initialized = false;
            IntPtr environment=IntPtr.Zero;
            ProcessInfo created = new ProcessInfo();
            try
            {
                // Original endpoints are NOT inheritable. Only three short-lived duplicates are.
                if (!CreatePipe(out inRead, out inWrite, IntPtr.Zero, 4096) ||
                    !CreatePipe(out outRead, out outWrite, IntPtr.Zero, 4096) ||
                    !CreatePipe(out errRead, out errWrite, IntPtr.Zero, 4096)) throw Unconfirmed();
                childIn = Inheritable(inRead); childOut = Inheritable(outWrite); childErr = Inheritable(errWrite);
                IntPtr bytes = IntPtr.Zero;
                InitializeProcThreadAttributeList(IntPtr.Zero, 1, 0, ref bytes);
                if (bytes.ToInt64() <= 0 || bytes.ToInt64() > 65536) throw Unconfirmed();
                attributes = Marshal.AllocHGlobal(bytes);
                if (!InitializeProcThreadAttributeList(attributes, 1, 0, ref bytes)) throw Unconfirmed();
                initialized = true;
                handles = Marshal.AllocHGlobal(3 * IntPtr.Size);
                Marshal.WriteIntPtr(handles, 0, childIn.DangerousGetHandle());
                Marshal.WriteIntPtr(handles, IntPtr.Size, childOut.DangerousGetHandle());
                Marshal.WriteIntPtr(handles, 2 * IntPtr.Size, childErr.DangerousGetHandle());
                // PROC_THREAD_ATTRIBUTE_HANDLE_LIST. No pseudohandles in the list.
                if (!UpdateProcThreadAttribute(attributes, 0, new IntPtr(0x00020002), handles, new IntPtr(3 * IntPtr.Size), IntPtr.Zero, IntPtr.Zero)) throw Unconfirmed();
                var startup = new StartupInfoEx();
                startup.info.cb = Marshal.SizeOf(typeof(StartupInfoEx));
                startup.info.flags = 0x00000100; // STARTF_USESTDHANDLES
                startup.info.stdin = childIn.DangerousGetHandle(); startup.info.stdout = childOut.DangerousGetHandle(); startup.info.stderr = childErr.DangerousGetHandle();
                startup.attributes = attributes;
                // Allocate streams/wrapper BEFORE CreateProcess: a later stream
                // failure must not lose the handle of an already-running writer.
                input = new FileStream(inWrite, FileAccess.Write, 1, false); inWrite = null;
                output = new FileStream(outRead, FileAccess.Read, 1, false); outRead = null;
                error = new FileStream(errRead, FileAccess.Read, 1, false); errRead = null;
                var child = new SetupChildProcess(null, input, output, error);
                if(privateTemporaryDirectory!=null) {
                    if(!Path.IsPathRooted(privateTemporaryDirectory)||Path.GetFullPath(privateTemporaryDirectory)!=privateTemporaryDirectory||privateTemporaryDirectory.StartsWith(@"\\",StringComparison.Ordinal)||privateTemporaryDirectory.IndexOfAny(new[]{'\0','\r','\n','"'})>=0)throw Unconfirmed();
                    string windows=Environment.GetFolderPath(Environment.SpecialFolder.Windows);
                    // Shell known folders require SystemDrive even with a closed environment.
                    // Derive from the OS Windows folder, not inherited environment values.
                    string drive=Path.GetPathRoot(windows).TrimEnd('\\');
                    if(drive.Length!=2||drive[1]!=':'||!Char.IsLetter(drive[0]))throw Unconfirmed();
                    string block="PATH="+Path.Combine(windows,"System32")+"\0SystemDrive="+drive+"\0SystemRoot="+windows+"\0TEMP="+privateTemporaryDirectory+"\0TMP="+privateTemporaryDirectory+"\0WINDIR="+windows+"\0\0";
                    environment=Marshal.StringToHGlobalUni(block);
                }
                // Extended startup | no window | optional Unicode closed environment.
                if (!CreateProcessW(executable, new StringBuilder("\"" + executable + "\" " + nonsecretArguments), IntPtr.Zero, IntPtr.Zero, true, 0x08080000u|(environment==IntPtr.Zero?0u:0x400u), environment, Path.GetDirectoryName(executable), ref startup, out created)) throw Unconfirmed();
                process = new SafeFileHandle(created.process, true); created.process = IntPtr.Zero;
                child.process=process;
                process = null; input = output = error = null;
                return child;
            }
            finally
            {
                // Never terminate/restart a child if creation succeeded but later initialization failed.
                if (created.thread != IntPtr.Zero) using (var handle = new SafeFileHandle(created.thread, true)) { }
                if (created.process != IntPtr.Zero) using (var handle = new SafeFileHandle(created.process, true)) { }
                if (initialized) DeleteProcThreadAttributeList(attributes);
                if (attributes != IntPtr.Zero) Marshal.FreeHGlobal(attributes);
                if(environment!=IntPtr.Zero)Marshal.FreeHGlobal(environment);
                if (handles != IntPtr.Zero) Marshal.FreeHGlobal(handles);
                foreach (var handle in new[] { childIn, childOut, childErr, inRead, inWrite, outRead, outWrite, errRead, errWrite, process }) if (handle != null) handle.Dispose();
                if (input != null) input.Dispose(); if (output != null) output.Dispose(); if (error != null) error.Dispose();
            }
        }
        internal bool WaitForExit(int milliseconds)
        {
            if (milliseconds < 0) throw Unconfirmed();
            uint status = WaitForSingleObject(process, (uint)milliseconds);
            if (status == 258) return false;
            if (status != 0) throw Unconfirmed();
            return true;
        }
        internal int ExitCode
        {
            get { uint exit; if (!GetExitCodeProcess(process, out exit)) throw Unconfirmed(); return unchecked((int)exit); }
        }
        public void Dispose()
        {
            // Closing handles is not cancellation or proof of reverting native effects.
            try { Input.Dispose(); } finally { try { Output.Dispose(); } finally { try { Error.Dispose(); } finally { process.Dispose(); } } }
        }
    }
}
