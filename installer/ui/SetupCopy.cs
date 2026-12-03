// Presentation only. Shared by the guarded bootstrap and isolated visual preview.
// No filesystem, identity, credentials, network or installation capabilities.
namespace CRMF.SetupUI
{
    internal static class SetupCopy
    {
        internal const string Welcome = "Um computador autorizado por loja. Primeiro confira os requisitos e o destino; depois instale ou verifique a continuação compatível, teste a conexão, salve a configuração, pareie e só então ative o serviço.";
        internal const string Stages = "Testar conexão não salva identidade nem consome convite. Salvar cria configuração e identidade protegidas após novo diagnóstico. Parear confirma o vínculo. Ativar inicia somente CRMFAgent; não comprova coleta ou processamento.";
        internal const string Prerequisites = "Verificado: há evidência desta checagem. Pendente: ainda não foi comprovado. Incompatível: impede a operação correspondente. Uma lista visual não substitui as verificações do instalador antes de cada efeito.";
        internal const string Preserve = "Preserve configuração, identidade, credenciais protegidas, spool, lotes e registros da tentativa. Não apague pastas, reinstale, gere outra chave ou repita uma escrita incerta.";
        internal const string Uncertain = "Uma resposta ausente não comprova falha. Não há tentativa automática: consulte o estado com a identidade original por diagnóstico assistido, antes de decidir qualquer continuação.";
        internal const string Recovery = "Anote a etapa e a mensagem exibida. Solicite diagnóstico pelo canal autorizado e compartilhe apenas o relatório revisado, sem senha, código ou arquivos de credenciais. Não altere permissões para obter acesso aos registros privados.";
        internal const string CloseBefore = "Fechar antes de uma solicitação não instala nem configura por si só. Qualquer estado ou registro anterior permanece preservado.";
        internal const string CloseInstalled = "Os arquivos e registros da instalação permanecem. Fechar não desinstala, apaga tentativas ou garante que o próximo assistente possa continuar automaticamente.";
        internal const string CloseConfigured = "A configuração e a identidade originais permanecem protegidas. Fechar não cancela o cadastro nem confirma o consumo do convite. Não recrie o dispositivo para retomar.";
        internal const string ClosePaired = "O vínculo confirmado permanece. Fechar não revoga o dispositivo e não ativa o serviço por si só. A continuação exige conferir o estado original.";
        internal const string CloseComplete = "O serviço já ativado não é parado ao fechar o assistente. Contato, coleta, recepção e processamento exigem confirmações próprias.";
    }
}
