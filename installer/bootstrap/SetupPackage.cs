// Resource/metadata primitives shared by bootstrap and read-only diagnostics.
// No host inspection, process execution, service changes or network access.
using System;
using System.Collections.Generic;
using System.IO;
using System.Reflection;
using System.Security.Cryptography;
using System.Web.Script.Serialization;

internal static partial class Setup
{
    internal static readonly JavaScriptSerializer Json = new JavaScriptSerializer { MaxJsonLength = 16384, RecursionLimit = 8 };
    internal static Dictionary<string, object> Metadata;
    internal static string Architecture;
    internal static string Value(Dictionary<string, object> data, string key)
    {
        object value;
        if (!data.TryGetValue(key, out value) || !(value is string)) throw new InvalidDataException();
        return (string)value;
    }
    internal static string Hash(Stream stream)
    { using (var hash = SHA256.Create()) return BitConverter.ToString(hash.ComputeHash(stream)).Replace("-", "").ToLowerInvariant(); }
    internal static Stream Resource(string name)
    {
        var stream = Assembly.GetExecutingAssembly().GetManifestResourceStream(name);
        if (stream == null) throw new InvalidDataException();
        return stream;
    }
    internal static Dictionary<string, object> Object(string raw)
    {
        var data = Json.DeserializeObject(raw) as Dictionary<string, object>;
        if (data == null) throw new InvalidDataException();
        return data;
    }
    internal static void Initialize()
    {
        using (var stream = Resource("setup.json")) using (var reader = new StreamReader(stream)) Metadata = Object(reader.ReadToEnd());
        Architecture = Environment.Is64BitOperatingSystem ? "amd64" : "386";
    }
}
