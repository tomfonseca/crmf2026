// Forty synthetic snapshots matching the supplied PNGs. NEVER installation evidence.
using System;
using System.Collections.Generic;
using CRMF.SetupUI.Journey;

namespace CRMF.JourneyPreview
{
    internal static class PreviewScenes
    {
        internal static readonly string[] Files = {
            "01-requisitos", "02-requisitos-estado-nao-atendidos", "03-requisitos-estado-instalacao-anterior", "04-requisitos-estado-sem-admin",
            "05-codigo", "06-codigo-estado-invalido", "07-codigo-estado-expirado", "08-codigo-estado-revogado", "09-codigo-estado-validando", "10-codigo-estado-sem-conexao",
            "11-destino", "12-identidades", "13-identidades-estado-falha", "14-identidades-estado-concluido", "15-updater", "16-updater-estado-incerto", "17-updater-estado-falha", "18-updater-estado-concluido",
            "19-acompanhamento", "20-acompanhamento-estado-confirmado", "21-acompanhamento-estado-sem-resposta", "22-banco", "23-banco-estado-testando", "24-banco-estado-erro-permissao", "25-banco-estado-erro-conexao", "26-banco-estado-validada", "27-banco-estado-erro-filial",
            "28-agente", "29-agente-estado-concluido", "30-agente-estado-falha", "31-concluindo", "32-concluindo-estado-falha", "33-sucesso", "34-interrompida", "35-interrompida-estado-reconciliando", "36-interrompida-estado-agente", "37-retomar", "38-retomar-estado-conferindo", "39-retomar-estado-divergencia", "40-interromper"
        };
        internal static readonly JourneyScreen[] All = Build();
        const string Store = "HIPER 331 · PIRIQUI", Device = "DEV-7F3A";
        const string Paused = "A instalação está interrompida: nenhuma etapa seguinte avança e o progresso está salvo.";
        static DisplayRow R(string title,string detail,RowState state = RowState.Pending) { return new DisplayRow(title,detail,state); }
        static DetailRow D(string label,string value,bool badge = false) { return new DetailRow(label,value,badge); }
        static ScreenAction A(string id,string label,bool enabled = true,bool primary = false) { return new ScreenAction(id,label,enabled,primary); }
        static NoticeBlock N(string text,NoticeTone tone = NoticeTone.Information) { return new NoticeBlock(text,tone); }
        static ParagraphBlock P(string text,bool muted = true) { return new ParagraphBlock(text,muted); }
        static JourneyScreen New(int n,int step,string title,string subtitle,double height = 600)
        { return new JourneyScreen(Files[n-1],Files[n-1].Replace('-',' '),step,title,subtitle,height); }
        static void Footer(JourneyScreen s,int target,bool ready,bool retry = false)
        {
            if (retry) s.Actions.Add(A("scene:37","Retomar"));
            s.Actions.Add(A("scene:"+target.ToString("00"),"Avançar",ready,true)); s.Actions.Add(A("interrupt","Interromper"));
        }
        static JourneyScreen[] Build()
        {
            var list = new List<JourneyScreen>();
            for (int n=1;n<=40;n++) list.Add(Build(n)); return list.ToArray();
        }
        static JourneyScreen Build(int n)
        {
            JourneyScreen s;
            if (n<=4)
            {
                s=New(n,0,n==4 ? "Permissão de administrador necessária" : "Verificando esta máquina",n==4 ? "" : "O Windows pediu confirmação de administrador. Conferindo os requisitos e se já existe uma instalação.",n==2 ? 684 : n==3 ? 704 : n==1 ? 612 : 600);
                if (n==3) s.Blocks.Add(N("Há uma instalação incompleta nesta máquina. Em vez de começar outra, o assistente vai retomá-la."));
                if (n==4) { s.Blocks.Add(N("Sem autorização de administrador, a instalação não prossegue. Nada foi alterado nesta máquina.",NoticeTone.Error)); s.Blocks.Add(P("Execute o instalador de novo e escolha Sim na janela do Windows.",false)); }
                var rows=new List<DisplayRow>();
                rows.Add(R("Permissão de administrador",n==4 ? "Não concedida na janela do Windows (UAC)." : "Confirmada pelo Windows (UAC). Necessária para instalar os serviços.",n==4 ? RowState.Error : RowState.Success));
                rows.Add(R("Windows 10, 11 ou Windows Server 2016 ou superior",n==4 ? "" : "Windows Server 2019 · 64 bits",n==4 ? RowState.Pending : RowState.Success));
                rows.Add(R("Espaço livre em disco: 3 GB",n==4 ? "" : n==2 ? "Só 1,2 GB livres em C:. Libere espaço e clique em “Verificar de novo”." : "42 GB livres em C:",n==4 ? RowState.Pending : n==2 ? RowState.Error : RowState.Success));
                rows.Add(R("Acesso de saída à internet por HTTPS (porta 443)",n==4 ? "" : "ingest.crmfarma.exemplo respondeu",n==4 ? RowState.Pending : RowState.Success));
                if(n!=4) rows.Add(R(n==3 ? "Instalação anterior incompleta encontrada" : "Instalação anterior",n==3 ? "Interrompida na etapa Banco de dados em 25/11/2026, 15:14. Destino: HIPER 331 · DEV-7F3A." : "Nenhuma instalação anterior encontrada nesta máquina.",RowState.Information));
                s.Blocks.Add(new RowsBlock("Requisitos",rows.ToArray()));
                if(n==2) { s.Blocks.Add(N("Um requisito não foi atendido. A instalação só continua depois de corrigir.",NoticeTone.Error)); s.Actions.Add(A("scene:01","Verificar de novo")); }
                if(n!=4) s.Actions.Add(A(n==3 ? "scene:37" : "scene:05",n==3 ? "Retomar instalação" : "Avançar",n!=2,true)); s.Actions.Add(A("close",n>=3 ? "Fechar" : "Cancelar")); return s;
            }
            if(n<=10)
            {
                s=New(n,1,"Bem-vindo à instalação do agente","Informe o código de pareamento fornecido pelo QG do CRM Farma.");
                s.Blocks.Add(P("Este assistente instala e configura o agente que lê as vendas do Linx Big nesta loja e envia ao CRM Farma. Você não precisa carregar arquivos, executar comandos nem informar identificadores técnicos. O agente roda em segundo plano: não há aplicativo para abrir depois.",false));
                string message=n==6 ? "Código não encontrado. Confira as 8 letras e números; não há diferença entre maiúsculas e minúsculas." : n==7 ? "Este código expirou (vale 72 h). Peça um novo código a quem administra a rede no QG." : n==8 ? "Este código foi revogado no QG. Peça um novo código a quem administra a rede." : n==9 ? "Consultando a central..." : n==10 ? "Não foi possível falar com a central (sem resposta de ingest.crmfarma.exemplo:443). O código não foi alterado. Verifique o firewall ou o proxy e tente de novo." : "";
                s.Blocks.Add(new CodeBlock(n==6 ? "K7QM-4XZB" : "K7QM-4XZP",message,n!=5 && n!=9,n==9));
                s.Blocks.Add(N("Validar o código só consulta a central: ele não é consumido e o pareamento não é concluído agora."));
                s.Actions.Add(A("scene:11",n==9 ? "Validando..." : "Validar código",n==5,true)); s.Actions.Add(A("close","Cancelar")); return s;
            }
            if(n==11)
            {
                s=New(n,2,"Confira o destino","A central identificou a rede, a loja e o dispositivo deste código.");
                s.Blocks.Add(new DetailsBlock("Esta máquina será ligada a",D("Rede","Rede Farma Exemplo"),D("Loja",Store),D("Código ERP da loja","331"),D("Dispositivo",Device),D("Código informado","K7QM-•••• · válido por mais 61 h")));
                s.Blocks.Add(N("A validação não consumiu o código. Ele será usado uma única vez, na etapa Updater, e a central o valida de novo nesse momento.")); s.Blocks.Add(P("Se não for esta loja, volte e informe outro código. Depois de confirmar, o assistente começa a alterar esta máquina."));
                s.Actions.Add(A("scene:05","Voltar")); s.Actions.Add(A("scene:12","Confirmar destino e continuar",true,true)); s.Actions.Add(A("close","Cancelar")); return s;
            }
            if(n<=14)
            {
                s=New(n,3,"Preparando identidades e permissões","Cada operação é registrada antes e depois de acontecer.",n==13 ? 640 : 600);
                s.Blocks.Add(new RowsBlock("Operações registradas",R("Preparar a identidade do updater","Serviço CRMFUpdater · privilégios para atualizar e reconfigurar serviços",RowState.Success),R("Preparar a identidade do agente",@"Serviço CRMFAgent · conta virtual NT SERVICE\CRMFAgent, só o necessário",n==12 ? RowState.Working : RowState.Success),R("Restringir o acesso às pastas de configuração, credenciais e estado",n==13 ? @"Acesso negado ao alterar permissões de C:\ProgramData\CRMF (erro 5)." : @"C:\ProgramData\CRMF · usuários comuns da máquina não têm acesso",n==12 ? RowState.Pending : n==13 ? RowState.Error : RowState.Success)));
                s.Blocks.Add(P("Agente e updater usam identidades distintas e nenhum depende de um usuário conectado ao Windows. As contas virtuais passam a existir junto com o registro dos serviços, nas próximas etapas."));
                if(n==13) s.Blocks.Add(N("O assistente não conseguiu restringir as pastas. "+Paused,NoticeTone.Error)); Footer(s,15,n==14,n==13); return s;
            }
            if(n<=18)
            {
                s=New(n,4,"Instalando, pareando e iniciando o updater","Cada operação é registrada antes e depois de acontecer.",n==16 ? 815 : n==17 ? 835 : 725);
                s.Blocks.Add(new RowsBlock("Operações registradas",R("Instalar os arquivos do updater",@"C:\Program Files\CRMF\updater",RowState.Success),R("Registrar o updater como serviço Windows","CRMFUpdater · inicialização automática",RowState.Success),R("Criar e proteger a identidade criptográfica do dispositivo","Chave privada protegida pelo Windows (escopo da máquina). Se já existir, é mantida.",RowState.Success),R("Parear com a central",n==16 ? "Sem resposta da central. Não se sabe se o código foi consumido." : "Consome o código uma única vez.",n==15 ? RowState.Working : n==16 ? RowState.Warning : RowState.Success),R("Salvar o vínculo com rede, loja e dispositivo","HIPER 331 · DEV-7F3A",n<=16 ? RowState.Pending : RowState.Success),R("Iniciar o serviço do updater",n==17 ? "O serviço CRMFUpdater não iniciou (erro 1053: o serviço não respondeu a tempo)." : "CRMFUpdater",n<=16 ? RowState.Pending : n==17 ? RowState.Error : RowState.Success)));
                s.Blocks.Add(P("O pareamento pertence ao dispositivo. O agente usará esse mesmo vínculo depois, sem outro código nem novo cadastro."));
                if(n==16) s.Blocks.Add(N("Resultado incerto. Antes de repetir qualquer operação, o assistente confere na central se este dispositivo já foi pareado. O código não será consumido de novo às cegas.",NoticeTone.Warning));
                if(n==17) s.Blocks.Add(N("O updater foi instalado e pareado, mas não iniciou. O pareamento já concluído foi preservado. "+Paused,NoticeTone.Error));
                if(n==16) { s.Actions.Add(A("scene:18","Conferindo...",false,true)); s.Actions.Add(A("interrupt","Interromper")); } else Footer(s,19,n==18,n==17); return s;
            }
            if(n<=21)
            {
                s=New(n,5,"Confirmando o acompanhamento pela central","O updater envia o primeiro heartbeat e informa que a instalação está em andamento.",n==21 ? 775 : n==20 ? 703 : 685);
                s.Blocks.Add(new RowsBlock("Como a central enxerga este dispositivo",R("Updater conectado",n==20 ? "Primeiro heartbeat recebido às 15:09:41" : n==21 ? "Nenhum heartbeat recebido há 2 min" : "Aguardando o primeiro heartbeat",n==20 ? RowState.Success : n==21 ? RowState.Warning : RowState.Pending),R("Instalação em andamento",n==20 ? "Etapa informada: Acompanhamento pela central" : "",n==20 ? RowState.Success : RowState.Pending),R("Agente operacional","Só depois da etapa Conclusão")));
                s.Blocks.Add(new DetailsBlock("Primeiro contato com a central",D("Enviado","Sistema operacional, arquitetura, CPU, memória e discos; versão do updater; etapa atual da instalação."),D("Nunca enviado","Código de pareamento, senhas e chaves privadas.")));
                if(n==21) s.Blocks.Add(N("A central ainda não recebeu o primeiro heartbeat. O updater segue tentando; a instalação não avança até a confirmação. Verifique o acesso HTTPS (porta 443) desta máquina.",NoticeTone.Warning)); Footer(s,22,n==20); return s;
            }
            if(n<=27)
            {
                s=New(n,6,"Conexão com o banco do Linx Big","Informe onde está o banco do ERP desta loja.",n==22 ? 600 : n==23 ? 827 : n==24 ? 956 : n==25 ? 917 : n==26 ? 954 : 990);
                if(n==24 || n==25 || n==27) s.Blocks.Add(N("O teste de conexão falhou. O updater e o pareamento foram preservados; corrija os dados e teste de novo. "+Paused,NoticeTone.Error));
                if(n==26) s.Blocks.Add(N("Configuração validada. As credenciais foram protegidas neste computador. O teste não capturou vendas.",NoticeTone.Success));
                s.Blocks.Add(new DatabaseBlock("localhost","3306","gerente","331 · HIPER 331 · PIRIQUI","crmf_leitura"));
                if(n!=22) s.Blocks.Add(new RowsBlock("Resultado do teste",R("Conectar ao MariaDB",n==25 ? "Acesso negado para crmf_leitura em localhost:3306. Confira usuário e senha." : "localhost:3306 · crmf_leitura",n==25 ? RowState.Error : RowState.Success),R("Conferir as permissões de leitura necessárias",n==24 ? "Faltam permissões de leitura em 3 tabelas necessárias. O instalador não altera permissões no MariaDB; peça a quem administra o banco." : n==26 || n==27 ? "Somente leitura, sem capturar vendas" : "",n==23 ? RowState.Working : n==24 ? RowState.Error : n==25 ? RowState.Pending : RowState.Success),R("Conferir a loja/filial autorizada",n==27 ? "O banco informou a filial 042, mas a central autorizou a 331 para este dispositivo." : n==26 ? "331 · igual à autorizada pela central" : "",n==27 ? RowState.Error : n==26 ? RowState.Success : RowState.Pending),R("Ler a versão do Linx Big",n==26 ? "2025.11 · compatível" : "",n==26 ? RowState.Success : RowState.Pending)));
                s.Actions.Add(A("scene:26",n==23 ? "Testando..." : n==22 ? "Testar conexão" : "Testar de novo",n!=23,n!=26)); Footer(s,28,n==26); return s;
            }
            if(n<=30)
            {
                s=New(n,7,"Instalando e registrando o agente","Antes de avançar, o assistente confere cada item.",n==30 ? 820 : 710);
                s.Blocks.Add(new RowsBlock("Operações registradas",R("Instalar os arquivos do agente",@"C:\Program Files\CRMF\agent",RowState.Success),R("Conferir a integridade dos arquivos",n==30 ? "O hash de crmf-agent.exe não confere com o release 1.4.3. Os arquivos não foram registrados." : "Assinatura e hash conferem com o release 1.4.3.",n==30 ? RowState.Error : RowState.Success),R("Registrar o serviço do agente","CRMFAgent",n==30 ? RowState.Pending : RowState.Success),R("Conferir a conta do serviço",@"NT SERVICE\CRMFAgent · identidade preparada",n==28 ? RowState.Working : n==30 ? RowState.Pending : RowState.Success),R("Conferir o caminho e os parâmetros do executável",@"C:\Program Files\CRMF\agent\crmf-agent.exe",n==29 ? RowState.Success : RowState.Pending),R("Conferir as permissões sobre configuração, credenciais e estado","Somente o agente, o updater e administradores",n==29 ? RowState.Success : RowState.Pending),R("Conferir a inicialização do serviço","Automática, com reinício em caso de falha",n==29 ? RowState.Success : RowState.Pending)));
                if(n==30) s.Blocks.Add(N("Os arquivos do agente não passaram na conferência. O updater, o pareamento e as credenciais foram preservados. "+Paused,NoticeTone.Error)); Footer(s,31,n==29,n==30); return s;
            }
            if(n<=32)
            {
                s=New(n,8,"Iniciando o agente e confirmando o funcionamento","O agente é verificado sob a conta do serviço, não sob a sua conta.",n==32 ? 795 : 685);
                s.Blocks.Add(new RowsBlock("Confirmações",R("Iniciar o serviço do agente","CRMFAgent",RowState.Success),R("Serviço do agente em execução",@"Conta NT SERVICE\CRMFAgent",RowState.Success),R("Acesso à configuração e às credenciais protegidas","Lidas pela conta do serviço",RowState.Success),R("Acesso ao MariaDB sob a identidade do serviço",n==32 ? @"Acesso negado ao ler as credenciais do banco como NT SERVICE\CRMFAgent." : "localhost:3306 · somente leitura",n==32 ? RowState.Error : RowState.Working),R("Comunicação do agente com a central","Heartbeat do agente recebido"),R("O updater informou a conclusão à central","Instalação concluída")));
                s.Blocks.Add(P("A instalação só é apresentada como concluída depois de todas as confirmações.")); if(n==32) s.Blocks.Add(N("O agente iniciou, mas não conseguiu usar as credenciais do banco. O agente foi parado. "+Paused,NoticeTone.Error)); Footer(s,33,false,n==32); return s;
            }
            if(n==33)
            {
                s=New(n,8,"Instalação concluída",""); s.Blocks.Add(new SuccessBlock("O agente está instalado, pareado e funcionando. O primeiro envio de dados deve aparecer no QG em até 5 minutos."));
                s.Blocks.Add(new DetailsBlock("Resumo",D("Loja",Store+" · Rede Farma Exemplo"),D("Dispositivo",Device),D("Serviços","CRMFUpdater em execução\nCRMFAgent em execução",true),D("Situação na central","Agente operacional",true),D("Registro",@"C:\ProgramData\CRMF\logs")));
                s.Blocks.Add(P("Pode fechar esta janela. Não há aplicativo para abrir: o agente trabalha em segundo plano e o updater o mantém atualizado.")); s.Actions.Add(A("finish","Concluir",true,true)); return s;
            }
            if(n<=36)
            {
                s=New(n,n==35 ? 4 : n==36 ? 7 : 6,"Instalação interrompida","O progresso foi salvo. Nada foi apagado.",n==35 ? 920 : n==36 ? 942 : 901);
                s.Blocks.Add(N(n==34 ? "O teste de conexão com o banco falhou: acesso negado para crmf_leitura em localhost:3306." : n==35 ? "A janela foi fechada durante o pareamento e o resultado é incerto. Antes de qualquer repetição, o assistente confere o estado real no Windows e na central." : "O hash de crmf-agent.exe não confere com o release 1.4.3.",n==35 ? NoticeTone.Warning : NoticeTone.Error));
                var rows=new List<DisplayRow>(); rows.Add(R("Updater instalado e registrado",n==35 ? "Serviço CRMFUpdater · ainda não iniciado" : "Serviço CRMFUpdater",RowState.Success)); rows.Add(R(n==35 ? "Pareamento com a central" : "Identidade do dispositivo e vínculo com a loja",n==35 ? "Resultado incerto: será conferido antes de qualquer repetição" : "HIPER 331 · DEV-7F3A · pareamento confirmado",n==35 ? RowState.Warning : RowState.Success)); rows.Add(R("Identidades de serviço e permissões das pastas","Agente e updater com identidades distintas",RowState.Success)); if(n==36) rows.Add(R("Credenciais do banco protegidas neste computador","Validadas às 15:12:07",RowState.Success)); s.Blocks.Add(new RowsBlock("O que está preservado",rows.ToArray()));
                s.Blocks.Add(new DetailsBlock("Onde parou",D("Parou em",n==35 ? "Updater" : n==36 ? "Agente" : "Banco de dados"),D("Último estado confirmado",n==35 ? "Registro do serviço do updater (15:03:30)" : n==36 ? "Banco de dados validado (15:12:07)" : "Acompanhamento pela central (15:09:41)"),D("Próxima operação",n==35 ? "Parear com a central" : n==36 ? "Conferir a integridade dos arquivos do agente" : "Testar a conexão com o MariaDB")));
                s.Blocks.Add(P("Nenhuma etapa seguinte avança. O updater continua informando a interrupção à central, mas não inicia o agente nem atualiza por conta própria. Identidade, pareamento, credenciais e dados existentes não são apagados para começar de novo.")); s.Blocks.Add(new LogPathBlock(@"C:\ProgramData\CRMF\logs\install-20261125-1502.log"));
                s.Actions.Add(A("show-log","Abrir registro")); s.Actions.Add(A("scene:37",n==35 ? "Conferindo..." : "Retomar instalação",n!=35,true)); s.Actions.Add(A("close","Fechar")); return s;
            }
            if(n<=39)
            {
                s=New(n,6,"Instalação anterior encontrada","Retomar de onde parou, em vez de iniciar outra instalação.",n==37 ? 877 : n==38 ? 932 : 990);
                s.Blocks.Add(P("Esta máquina tem uma instalação incompleta. O assistente retoma a partir do último estado confirmado, sem repetir o que já foi concluído.",false));
                if(n==38) s.Blocks.Add(N("Conferindo o estado real no Windows e na central antes de retomar...")); if(n==39) s.Blocks.Add(N("O registro diz que o updater foi registrado, mas o serviço CRMFUpdater não existe mais no Windows. Essa diferença será reconciliada antes de seguir; nada será apagado.",NoticeTone.Warning));
                s.Blocks.Add(new RowsBlock("Registro da instalação anterior",R("Requisitos e permissão de administrador","25/11/2026, 15:01",RowState.Success),R("Código validado e destino confirmado","HIPER 331 · DEV-7F3A",RowState.Success),R("Identidades e permissões","15:02",RowState.Success),R("Updater instalado, pareado e iniciado","15:03",RowState.Success),R("Acompanhamento pela central","Primeiro heartbeat às 15:09:41",RowState.Success),R("Banco de dados","Interrompido: o teste de conexão falhou às 15:14",RowState.Error),R("Agente","Não iniciada"),R("Conclusão","Não iniciada")));
                s.Blocks.Add(P("Identidade do dispositivo, pareamento, credenciais e dados existentes são mantidos. Não há opção de começar do zero.")); s.Actions.Add(A("scene:22",n==37 ? "Retomar instalação" : "Conferindo...",n==37,true)); s.Actions.Add(A("close","Fechar")); return s;
            }
            s=new JourneyScreen(Files[39],"40 · Interromper instalação",6,"Interromper a instalação?","",270,true);
            s.Blocks.Add(P("O progresso fica salvo e nada é desfeito: o updater, o pareamento e as credenciais continuam como estão. Para terminar, execute o instalador de novo e escolha Retomar.",false)); s.Blocks.Add(P("Enquanto estiver interrompida, o updater continua informando isso à central, mas não avança a instalação nem inicia o agente.")); s.Actions.Add(A("continue","Continuar instalando",true,true)); s.Actions.Add(A("scene:34","Interromper")); return s;
        }
    }
}
