// Shared sequencing for the WPF bootstrap. No UI determines installation authority.
using System;
using System.Collections.Generic;
using System.IO;

namespace CRMF.WpfSetup
{
    internal enum SetupStage { Unsigned, Ready, Installed, Configured, Paired, Complete, Existing, Unconfirmed }
    internal interface ISetupEffects { void Perform(SetupAction action, Dictionary<string, object> managed, SetupSecret secret); }
    internal sealed class SourceInput
    {
        internal readonly string Host, User;
        internal readonly int Port, Filial;
        internal SourceInput(string host, int port, string user, int filial)
        { Host = host; Port = port; User = user; Filial = filial; }
    }
    internal sealed class SetupFlow
    {
        readonly object sync = new object();
        readonly ISetupEffects effects;
        readonly bool approved, connectionTestSupported;
        Dictionary<string, object> profile;
        SetupStage stage;
        bool busy;
        internal readonly bool GraphicalSecrets;
        internal SetupFlow(bool approved, bool existing, ISetupEffects effects, bool graphicalSecrets = false, bool connectionTestSupported = false)
        {
            if (effects == null) throw new ArgumentNullException("effects");
            this.effects = effects;
            GraphicalSecrets = graphicalSecrets;
            this.connectionTestSupported = connectionTestSupported;
            this.approved = approved;
            stage = existing ? SetupStage.Existing : approved ? SetupStage.Ready : SetupStage.Unsigned;
        }
        internal SetupStage Stage { get { lock (sync) return stage; } }
        internal bool Busy { get { lock (sync) return busy; } }
        internal bool CanLoad { get { lock (sync) return !busy && (stage == SetupStage.Ready || stage == SetupStage.Unsigned || (stage == SetupStage.Existing && approved)); } }
        internal Dictionary<string, object> Profile
        { get { lock (sync) return profile == null ? null : new Dictionary<string, object>(profile); } }
        internal void ClearProfile()
        {
            lock (sync)
            {
                if (!CanLoad) throw new InvalidOperationException("Profile locked; preserve original destination");
                profile = null;
            }
        }
        internal void LoadProfile(string raw)
        {
            lock (sync)
            {
                if (!CanLoad) throw new InvalidOperationException("Profile locked; preserve original destination");
                // Clear prior authorization before parsing a replacement, even when it is invalid.
                profile = null;
                profile = Setup.Profile(raw);
            }
        }
        internal bool Can(SetupAction action)
        {
            lock (sync)
            {
                if (busy) return false;
                switch (action)
                {
                    case SetupAction.Install: return stage == SetupStage.Ready && profile != null;
                    case SetupAction.ContinueExisting: return approved && stage == SetupStage.Existing && profile != null;
                    case SetupAction.TestConnection: return connectionTestSupported && stage == SetupStage.Installed;
                    case SetupAction.Configure: return stage == SetupStage.Installed;
                    case SetupAction.Pair: return stage == SetupStage.Configured;
                    case SetupAction.Activate: return stage == SetupStage.Paired;
                    default: return false;
                }
            }
        }
        internal void Execute(SetupAction action, SourceInput input, bool destinationConfirmed, SetupSecret secret = null, string cycleDay = null, string cycleTrack = "cold")
        {
            Dictionary<string, object> managed = null;
            lock (sync)
            {
                if (!Can(action)) throw new InvalidOperationException("Operation unavailable; preserve original state");
                if (action == SetupAction.Configure || action == SetupAction.TestConnection)
                {
                    if (input == null) throw new InvalidDataException("Source input required");
                    // Validation is pure. A syntax error is not an attempted write.
                    managed = Setup.ManagedProfile(profile, input.Host, input.Port, input.User, input.Filial);
                }
                if (cycleDay != null)
                {
                    DateTime parsed;
                    if (action != SetupAction.Activate || !DateTime.TryParseExact(cycleDay, "yyyy-MM-dd", System.Globalization.CultureInfo.InvariantCulture, System.Globalization.DateTimeStyles.None, out parsed) || parsed.Year < 2000 || parsed.Year > 2100 || (cycleTrack != "hot" && cycleTrack != "cold")) throw new InvalidDataException("Explicit authorized cycle window required");
                    managed = new Dictionary<string,object>{{"cycle_day",cycleDay},{"cycle_track",cycleTrack}};
                }
                if (action == SetupAction.Pair && !destinationConfirmed)
                    throw new InvalidOperationException("Confirm expected network, store and device before pairing");
                bool sensitive = action == SetupAction.Configure || action == SetupAction.TestConnection || action == SetupAction.Pair;
                if (GraphicalSecrets && sensitive)
                {
                    if (secret == null) throw new InvalidDataException("Setup input required");
                    secret.Validate(action == SetupAction.TestConnection ? SetupAction.Configure : action);
                }
                else if (secret != null) throw new InvalidDataException("Setup input unavailable for this action/mode");
                busy = true;
            }
            try
            {
                effects.Perform(action, managed, secret);
                lock (sync)
                {
                    switch (action)
                    {
                        case SetupAction.Install:
                        case SetupAction.ContinueExisting: stage = SetupStage.Installed; break;
                        case SetupAction.Configure: stage = SetupStage.Configured; break;
                        case SetupAction.Pair: stage = SetupStage.Paired; break;
                        case SetupAction.Activate: stage = SetupStage.Complete; break;
                    }
                }
            }
            catch
            {
                lock (sync) stage = SetupStage.Unconfirmed;
                throw;
            }
            finally { lock (sync) busy = false; }
        }
    }
}
