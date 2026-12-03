// Presentation-only contract. No installation, identity, credentials or service authority.
using System;
using System.Collections.Generic;

namespace CRMF.SetupUI.Journey
{
    public enum RowState { Pending, Working, Success, Error, Warning, Information }
    public enum NoticeTone { Information, Success, Warning, Error }
    public abstract class JourneyBlock { }
    public sealed class ParagraphBlock : JourneyBlock
    {
        public readonly string Text; public readonly bool Muted;
        public ParagraphBlock(string text, bool muted = true) { Text = text; Muted = muted; }
    }
    public sealed class NoticeBlock : JourneyBlock
    {
        public readonly string Text; public readonly NoticeTone Tone;
        public NoticeBlock(string text, NoticeTone tone = NoticeTone.Information) { Text = text; Tone = tone; }
    }
    public sealed class DisplayRow
    {
        public readonly string Title, Detail; public readonly RowState State;
        public DisplayRow(string title, string detail, RowState state = RowState.Pending) { Title = title; Detail = detail; State = state; }
    }
    public sealed class RowsBlock : JourneyBlock
    {
        public readonly string Title; public readonly DisplayRow[] Rows;
        public RowsBlock(string title, params DisplayRow[] rows) { Title = title; Rows = rows; }
    }
    public sealed class DetailRow
    {
        public readonly string Label, Value; public readonly bool Badge;
        public DetailRow(string label, string value, bool badge = false) { Label = label; Value = value; Badge = badge; }
    }
    public sealed class DetailsBlock : JourneyBlock
    {
        public readonly string Title; public readonly DetailRow[] Rows;
        public DetailsBlock(string title, params DetailRow[] rows) { Title = title; Rows = rows; }
    }
    // Demonstration values only. Operational secret input is deliberately NOT part
    // of this display contract; stage two must bind protected input separately.
    public sealed class CodeBlock : JourneyBlock
    {
        public readonly string DisplayValue, Message; public readonly bool Invalid, Working;
        public CodeBlock(string value, string message = "", bool invalid = false, bool working = false)
        { DisplayValue = value; Message = message; Invalid = invalid; Working = working; }
    }
    public sealed class DatabaseBlock : JourneyBlock
    {
        public readonly string Server, Port, Database, Store, User;
        public DatabaseBlock(string server, string port, string database, string store, string user)
        { Server = server; Port = port; Database = database; Store = store; User = user; }
    }
    public sealed class SuccessBlock : JourneyBlock
    {
        public readonly string Text; public SuccessBlock(string text) { Text = text; }
    }
    public sealed class LogPathBlock : JourneyBlock
    {
        public readonly string DisplayPath; public LogPathBlock(string path) { DisplayPath = path; }
    }
    public sealed class ScreenAction
    {
        public readonly string Id, Label; public readonly bool Enabled, Primary;
        public ScreenAction(string id, string label, bool enabled = true, bool primary = false)
        { Id = id; Label = label; Enabled = enabled; Primary = primary; }
    }
    public sealed class JourneyScreen
    {
        public readonly string Id, Name, Title, Subtitle;
        public readonly int Step; public readonly double PreferredHeight; public readonly bool Dialog;
        public readonly IList<JourneyBlock> Blocks = new List<JourneyBlock>();
        public readonly IList<ScreenAction> Actions = new List<ScreenAction>();
        public JourneyScreen(string id, string name, int step, string title, string subtitle, double height = 600, bool dialog = false)
        { Id = id; Name = name; Step = step; Title = title; Subtitle = subtitle; PreferredHeight = height; Dialog = dialog; }
        public override string ToString() { return Name; }
    }
    public sealed class JourneyActionEventArgs : EventArgs
    {
        public readonly string ActionId; public JourneyActionEventArgs(string id) { ActionId = id; }
    }
}
