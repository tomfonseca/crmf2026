// Local single-use secret frame. No text secret, command line, environment or disk.
using System;
using System.IO;
using System.Runtime.InteropServices;
using System.Security;
using System.Text;

namespace CRMF.WpfSetup
{
    // Shared secret-purpose compatibility catalog; the operational journey
    // compiles this channel without linking the legacy installer flow.
    internal enum SetupAction { Install, Configure, Pair, Activate, ContinueExisting, TestConnection }
    internal sealed class SetupSecret : IDisposable
    {
        readonly byte purpose;
        readonly object sync = new object();
        byte[] bytes;
        bool consumed;
        SetupSecret(byte purpose, byte[] bytes) { this.purpose = purpose; this.bytes = bytes; }
        internal static SetupSecret FromSecure(SetupAction action, SecureString secure)
        {
            byte purpose = Purpose(action);
            if (secure == null || secure.Length == 0 || secure.Length > 1024) throw new InvalidDataException("Setup input required");
            IntPtr pointer = IntPtr.Zero; char[] chars = new char[secure.Length]; byte[] encoded = null;
            try
            {
                pointer = Marshal.SecureStringToGlobalAllocUnicode(secure);
                Marshal.Copy(pointer, chars, 0, chars.Length);
                encoded = new UTF8Encoding(false, true).GetBytes(chars);
                if (encoded.Length < 1 || encoded.Length > 1024 || (purpose == 2 && encoded.Length != 8)) throw new InvalidDataException("Setup input invalid");
                foreach (byte value in encoded) if (value == 0 || value == 10 || value == 13) throw new InvalidDataException("Setup input invalid");
                var result = new SetupSecret(purpose, encoded); encoded = null; return result;
            }
            finally
            {
                Array.Clear(chars, 0, chars.Length);
                if (encoded != null) Array.Clear(encoded, 0, encoded.Length);
                if (pointer != IntPtr.Zero) Marshal.ZeroFreeGlobalAllocUnicode(pointer);
            }
        }
        static byte Purpose(SetupAction action)
        {
            if (action == SetupAction.Configure) return 1;
            if (action == SetupAction.Pair) return 2;
            throw new InvalidDataException("Setup input action invalid");
        }
        internal void Validate(SetupAction action)
        {
            lock (sync) if (bytes == null || consumed || purpose != Purpose(action)) throw new InvalidDataException("Setup input unavailable");
        }
        internal void WriteFrame(Stream output, SetupAction action)
        {
            lock (sync)
            {
                Validate(action); consumed = true;
                byte[] header = { 67, 82, 77, 70, 83, 69, 67, 49, purpose, (byte)(bytes.Length >> 8), (byte)bytes.Length };
                try { output.Write(header, 0, header.Length); output.Write(bytes, 0, bytes.Length); output.Flush(); }
                finally { Dispose(); }
            }
        }
        public void Dispose()
        {
            lock (sync) if (bytes != null) { Array.Clear(bytes, 0, bytes.Length); bytes = null; }
        }
        public override string ToString() { return "[protected setup input]"; }
    }
}
