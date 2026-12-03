// Strict bounded public JSON. Quiescence requires BOTH native current-child
// handle exit and the admitted worker's original-actor lease/freshness proof.
// Neither process exit alone nor a wire bool alone releases original guards.
using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Text;
using System.Web.Script.Serialization;

namespace CRMF.Installer
{
    public sealed class JourneyWorkerCodec : IJourneyWorkerCodec
    {
        const string Protocol="installer-journey/v1";
        readonly JavaScriptSerializer json=new JavaScriptSerializer {MaxJsonLength=32768,RecursionLimit=12};
        string destination;
        Guid device,tenant,store;
        public byte[] Encode(JourneyOperation operation,DatabaseFields fields) {
            if(!Enum.IsDefined(typeof(JourneyOperation),operation))throw Bad();
            bool db=operation==JourneyOperation.TestDatabase||operation==JourneyOperation.ProtectAgent;
            if(db!=(fields!=null))throw Bad();
            var b=new StringBuilder("{\"protocol\":\""+Protocol+"\",\"operation\":\""+operation+"\"");
            if(operation==JourneyOperation.ConfirmDestination||operation==JourneyOperation.PrepareIdentities) {if(destination==null)throw Bad();b.Append(",\"destination\":").Append(destination);}
            if(db) {
                foreach(string value in new[]{fields.Server,fields.Port,fields.Database,fields.User})if(String.IsNullOrEmpty(value)||value.Length>128)throw Bad();
                b.Append(",\"database\":{\"server\":").Append(json.Serialize(fields.Server)).Append(",\"port\":").Append(json.Serialize(fields.Port)).Append(",\"database\":").Append(json.Serialize(fields.Database)).Append(",\"user\":").Append(json.Serialize(fields.User)).Append("}");
            }
            return new UTF8Encoding(false,true).GetBytes(b.Append("}").ToString());
        }
        public JourneySnapshot Decode(byte[] publicOutput,bool handleConfirmedExit) {
            if(!handleConfirmedExit||publicOutput==null||publicOutput.Length<1||publicOutput.Length>32768)throw Bad();
            string text=new UTF8Encoding(false,true).GetString(publicOutput);
            var scan=new Scan(text);scan.Validate();
            var d=json.DeserializeObject(text) as Dictionary<string,object>;if(d==null)throw Bad();
            string[] keys={"protocol","phase","next","device","tenant","store","source_store","tenant_label","store_label","updater_receipt","database_reachable","actual_account_verified","agent_presence_confirmed","original_actors_quiescent"};
            if(d.Count!=keys.Length+(d.ContainsKey("destination")?1:0))throw Bad();foreach(string k in keys)if(!d.ContainsKey(k))throw Bad();
            if(Text(d,"protocol")!=Protocol)throw Bad();
            JourneyPhase phase;JourneyOperation next;
            if(!Enum.TryParse<JourneyPhase>(Text(d,"phase"),false,out phase)||!Enum.IsDefined(typeof(JourneyPhase),phase)||phase.ToString()!=Text(d,"phase")||!Enum.TryParse<JourneyOperation>(Text(d,"next"),false,out next)||!Enum.IsDefined(typeof(JourneyOperation),next)||next.ToString()!=Text(d,"next"))throw Bad();
            Guid dv=Id(d,"device"),tn=Id(d,"tenant"),st=Id(d,"store");
            if(!(d["source_store"] is int))throw Bad();int source=(int)d["source_store"];
            if(device!=Guid.Empty&&(dv!=device||tn!=tenant||st!=store))throw Bad();
            var snapshot=new JourneySnapshot(phase,next,dv,tn,st,source,Text(d,"tenant_label"),Text(d,"store_label"),Flag(d,"updater_receipt"),Flag(d,"database_reachable"),Flag(d,"actual_account_verified"),Flag(d,"agent_presence_confirmed"),handleConfirmedExit&&Flag(d,"original_actors_quiescent"));
            if(!snapshot.Valid())throw Bad();
            if(d.ContainsKey("destination")) {
                var dest=d["destination"] as Dictionary<string,object>;
                if(dest==null||Id(dest,"device_id")!=dv||Id(dest,"tenant_id")!=tn||Id(dest,"store_id")!=st||!(dest["source_store"] is int)||(int)dest["source_store"]!=source)throw Bad();
                // Preserve exact worker-canonical bytes, including Go's escaping
                // and field order. Never recreate destination from UI controls.
                destination=scan.Destination;
                if(destination==null)throw Bad();
            }
            if(dv!=Guid.Empty){device=dv;tenant=tn;store=st;}
            return snapshot;
        }
        static string Text(Dictionary<string,object>d,string k){object o;if(!d.TryGetValue(k,out o)||!(o is string))throw Bad();return (string)o;}
        static bool Flag(Dictionary<string,object>d,string k){object o;if(!d.TryGetValue(k,out o)||!(o is bool))throw Bad();return (bool)o;}
        static Guid Id(Dictionary<string,object>d,string k){string s=Text(d,k);Guid g;if(!Guid.TryParseExact(s,"D",out g)||g.ToString()!=s)throw Bad();return g;}
        static InvalidDataException Bad(){return new InvalidDataException("Installer worker response unconfirmed");}
        sealed class Scan {
            readonly string text;int p,tokens;internal string Destination;
            internal Scan(string text){this.text=text;}
            void White(){while(p<text.Length&&" \t\r\n".IndexOf(text[p])>=0)p++;}
            string Quoted(){int start=p;if(p>=text.Length||text[p++]!='"')throw Bad();bool escaped=false;while(p<text.Length){char c=text[p++];if(c<32)throw Bad();if(escaped){escaped=false;continue;}if(c=='\\'){escaped=true;continue;}if(c=='"')return new JavaScriptSerializer().Deserialize<string>(text.Substring(start,p-start));}throw Bad();}
            void Value(int depth){White();if(depth>8||++tokens>256||p>=text.Length)throw Bad();char c=text[p];
                if(c=='{'){p++;White();var names=new HashSet<string>(StringComparer.Ordinal);if(p<text.Length&&text[p]=='}'){p++;return;}while(true){White();string key=Quoted();if(!names.Add(key))throw Bad();White();if(p>=text.Length||text[p++]!=':')throw Bad();White();int start=p;Value(depth+1);if(depth==0&&key=="destination")Destination=text.Substring(start,p-start);White();if(p>=text.Length)throw Bad();if(text[p++]=='}')return;if(text[p-1]!=',')throw Bad();}}
                if(c=='"'){Quoted();return;}
                if(c=='['||c=='n')throw Bad();
                int begin=p;while(p<text.Length&&",} \t\r\n".IndexOf(text[p])<0)p++;if(p==begin)throw Bad();string atom=text.Substring(begin,p-begin);if(atom=="true"||atom=="false")return;
                int number;if(!Int32.TryParse(atom,NumberStyles.AllowLeadingSign,CultureInfo.InvariantCulture,out number)||number.ToString(CultureInfo.InvariantCulture)!=atom)throw Bad();
            }
            internal void Validate(){White();if(p>=text.Length||text[p]!='{')throw Bad();Value(0);White();if(p!=text.Length)throw Bad();}
        }
    }
}
