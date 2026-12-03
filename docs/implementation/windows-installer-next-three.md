# Instalador — avanço dos itens 1–3, ainda sem homologação operacional

Este recorte implementa código e testes isolados. Não autoriza configurar ERP,
parear, iniciar CRMFAgent, atualizar a instalação LAB anterior ou ativar a central.

## 1. Configuração e teste separado

- WPF apresenta progresso indeterminado, bloqueia ações/fechamento durante uma
  solicitação e oferece **Testar conexão sem salvar identidade** separadamente.
- `SetupAction.TestConnection` só é admitida na etapa instalada, com suporte
  explicitamente confirmado nos dois agentes empacotados. Payload antigo não
  ganha suporte por versão, hash ou fallback. O builder consulta apenas a sonda
  sem estado `setup-diagnose-capabilities`; uma resposta desconhecida não habilita.
- `agent setup-diagnose --profile <perfil-gerenciado> --state <destino> [--setup-input pipe-v1]`
  valida perfil e entrada, executa o diagnóstico RO existente e retorna antes de
  `managed.Create/Open`. O destino não é aberto/criado. Não pareia nem coleta.
  Este comando contata o ERP quando executado operacionalmente; **não é sonda
  sem rede**. Os testes Go injetam um diagnóstico fictício e não o executam no ERP.
- O adapter conserva perfil não secreto em scratch privado e intenção de setup;
  portanto o teste não significa ausência de qualquer arquivo de diagnóstico.
  Não cria configuração/identidade/spool do agente. Journal/scratch não são apagados.
- Testar não avança para pareamento. Salvar continua repetindo o diagnóstico antes
  de criar identidade. Edição dos campos invalida a mensagem do teste anterior;
  senha é limpa após tentativa e precisa ser fornecida novamente.
- Falha no adapter, inclusive no teste, continua conservadoramente terminal e
  sem retry automático. Não se afirma que um timeout cancelou trabalho nativo.

## 2. Canal de segredos — testes adicionais, não aceite de segurança

Fixtures de console Windows, não elevadas, usam somente entradas sintéticas:

- filho exige EOF e emite 512 KiB em cada um de stdout e stderr; o transporte
  drena ambos sem acumular/exibir/persistir os conteúdos;
- preservação de saída não zero do filho e descarte do segredo após a tentativa;
- filho inexistente falha sem fallback e também consome/descarta o segredo;
- sondas de transporte existem apenas com `CRMF_SETUP_TEST`; o builder verifica
  rejeição de suas opções pelo entrypoint compilado sem essa definição.

Esses testes somam-se a propósito, UTF-8, limites, pipe parcial, concorrência e
interoperabilidade C#→Go. Um recorte posterior do item 2 implementou lista nativa
de três handles, controle positivo e teste em pais CLR de 32/64 bits; ver
[revisão parcial e limites](windows-installer-security-review.md). Isso não comprova
token/identidade hostil, loader antes da elevação, resistência a administradores,
dumps ou custódia DPAPI/ACL efetiva da conta virtual. `setup_secret_channel_approved:false` e
`secret_channel_security_accepted:false` permanecem obrigatórios.

## 3. Registro explícito de filial na central

A evidência autorizada descrita em `docs/data/README.md` e nos mapeamentos locais
refuta inferir a filial dona pela primeira linha, maior venda ou código comercial.
Nenhum ID real é embutido como default ou fixture.

- Migração **00033** adiciona `source_store` opcional à reserva de dispositivo.
  Não preenche retroativamente reservas existentes. Trigger impede troca/remoção;
  índice único por rede/filial conserva exclusividade inclusive no histórico.
  Cancelamento/revogação não autorizam reaproveitar o vínculo em outra identidade.
- A ação existente de cadastro, com administrador de plataforma, MFA, intenção
  de escrita e versão atual da loja, recebe o ID explícito junto à reserva, na
  mesma transação. Convite/tenant/loja/dispositivo continuam definidos na central.
- QG oferece campo opcional validado como inteiro positivo de 32 bits. Não deriva
  o valor de `store.code`. Vazio mantém o cadastro legado, **sem vínculo de origem**.
- Perfil schema 1 não contém `source_store`; schema 2 contém o valor imutável da
  reserva. WPF mostra o campo como somente leitura. O parser recusa combinações
  ambíguas e `ManagedProfile` recusa filial local diferente antes de chamar efeitos.
- Teste HTTP/PG descartável confirma valor no perfil, recusa alteração/remoção e
  duplicação histórica. Testes de cliente recusam versões/tipos/limites ambíguos.

**Limite de autoridade:** JSON não secreto é uma asserção de configuração, não
assinatura nem autorização de captura. Sua edição fora do assistente não pode
ser tratada como autorização central. A verificação autenticada do vínculo antes
da captura/ingestão e sua integração ao contrato operacional ainda precisam ser
concluídas; configuração V1 observacional continua com `capture_authorized:false`.
Não ampliar silenciosamente esse contrato ou declarar coleta autorizada porque
há registro de filial. Efetividade da custódia sob a conta virtual segue pendente.

## Validação e distribuição

Builds LAB separados e versionados preservam versões anteriores. O builder não
executa o WinExe operacional, MSI, serviço ou diagnóstico ERP. A versão 0.1.2 não
é continuação admitida automaticamente da instalação LAB 0.1.0.

A apresentação das telas do item 1 foi ampliada e entregue em prévia isolada:
boas-vindas, estados dos pré-requisitos, erros/diagnóstico e fechamento. O aceite
do fluxo visual foi aprovado pelo usuário; acessibilidade/DPI e segurança
continuam pendentes. Isso não implementa retomada operacional automática.
Ainda faltam teclado/acessibilidade/DPI, ambiente Windows descartável autorizado, revisão de
segurança do canal, custódia real da conta de serviço e rollout central explícito
(incluindo 00025–00033, runtime, gateway, assinatura e distribuição). Nenhuma migração
foi aplicada à central publicada por este recorte. Não há ação solicitada ao operador.

Ver [bootstrap WPF](windows-wpf-bootstrap.md), [segredos](windows-setup-secret-channel.md)
e [instalação completa](device-installation.md).
