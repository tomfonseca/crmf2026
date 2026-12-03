# Cadastro, pareamento e instalador Windows — em desenvolvimento

**O instalador Windows ainda não é entrega apta para produção.** O suporte central
foi [publicado separadamente em 2026-11-30](central-device-support.md). Código,
fixtures e essa publicação não comprovam configuração Windows, distribuição
assinada ou coleta automatizada funcionando.
Não substituir identidades, reinstalar sobre estado existente ou reutilizar lotes
reais para validar este fluxo.

## Prioridade vigente — teste manual do agente

Por solicitação do operador, assinatura/editor e ambiente Windows descartável
foram registrados como [débitos técnicos abertos](windows-agent-technical-debt.md).
Avança o [teste manual assistido do agente](../runbooks/windows-agent-manual-test.md),
com permissões concedidas pelo operador para cada ação exata. Não se habilita o
bootstrap bloqueado ou se declara aceite de segurança/produção. Instalação existente
é inspecionada/preservada, não tratada como host limpo para nova instalação.

## Teste local de instalação, separado do fluxo completo

O operador informou que fará os testes neste PC. O pacote explícito
**CRMF-Teste-Instalacao.exe** é um entry point de laboratório sem assinatura,
sem configuração do ERP, pareamento, início do serviço ou comunicação de rede.
A instalação é uma ação manual do operador: arquivos e CRMFAgent **Manual/Parado**,
com recusa de instalação/dados/tentativa preexistentes e journal privado durável.
Não relaxa o gate de assinatura do bootstrap completo/updater. Sem importação de
certificados, desativação de proteções, reboot ou instalação pelo agente de código.
Build/autoinspeção não são aceite instalado. O teste não homologa DPAPI, permissões
efetivas da conta virtual, pareamento ou coleta. [Roteiro](../runbooks/windows-installer-local-test.md).

## Integração WPF do assistente — fonte/laboratório

O builder possui caminho explícito `--ui wpf`, com WPF UI 4.3.0 e controlador
que separa ordem/confirmações dos efeitos nativos. Conserva o código visual em
24 DIP/negrito. O default usa terminal sem eco; `--secret-input-mode pipe-v1`
acrescenta senha/convite mascarados e transporte local de uso único, sem argv,
ambiente, arquivos ou logs. O canal novo tem gate próprio de aprovação ainda
falso e permanece sem homologação operacional. Pacote não assinado bloqueia todas as operações; estado existente
ou resultado incerto não permitem reinstalação, adoção ou repetição.

A prévia aprovada, a instalação local e o piloto foram preservados. O WinExe
operacional não foi executado. O fonte admite continuação restrita da mesma
versão, Manual/parada e sem estado do agente, após comparação nativa atual;
configuração/identidade existentes são preservadas e recusadas. Essa admissão
não reinstala nem autoriza os binários LAB sem assinatura. Um diagnóstico
independente somente leitura não concede autorização operacional. Faltam aceite
do ciclo instalado e homologação de custódia/carregamento das DLLs antes da
elevação. O caminho legado é conservado, não usado como fallback WPF.
[Detalhes, fixtures e bloqueios](windows-wpf-bootstrap.md).

## Fluxo implementado no fonte

1. QG seleciona uma loja e cadastra um dispositivo com nome. Reserva seu UUID antes
   do pareamento e emite código temporário de uso único. Sessão/MFA, autorização
   de plataforma, intenção de escrita, revisão da loja e limites são preservados.
2. Uma reserva pendente ou extrator ativo impede outro cadastro. Consumo do código
   fixa o UUID reservado e confirma a reserva na mesma transação. Códigos legados
   não podem contornar uma reserva ou substituir um dispositivo desse fluxo.
   A emissão/revogação legada não pode invalidar a reserva por outra tela.
3. Perfil JSON **não secreto** identifica central/rede/loja/dispositivo, ERP
   `linx_big`, fuso e intervalo do plano. Não contém código, senha ou chave.
   Código é retornado somente na confirmação do cadastro; consultas não o repetem.
4. Envio opcional de instruções resolve administradores ativos no servidor:
   responsáveis pela loja e, somente com escolha explícita, cópia à rede.
   Não aceita endereço arbitrário do formulário. SMTP exige STARTTLS e validação
   de certificado, com prazo de conexão/operação. Perfil vai em anexo JSON;
   código e validade vão na mensagem. Aceitação SMTP não comprova chegada à caixa.
   Falha após o commit conserva cadastro/código e retorna envio não confirmado.
5. Bootstrap EXE offline escolhe MSI amd64/386 embutido. Não baixa executáveis de
   URL de perfil. Confere integridade, assinatura Windows e serviço instalado.
   Pacotes de laboratório recusam instalação. Perfil aceita apenas a central
   embutida no build e rejeita chaves duplicadas, campos extras e destinos HTTP.
6. Assistente organiza instalar, configurar/testar, parear e ativar. Solicita
   endereço loopback/porta, banco `gerente`, usuário RO dedicado e filial do ERP.
   Senha e código usam terminal sem eco por default, ou campos WPF mascarados
   pelo canal opt-in ainda não homologado. Nunca em argv, propriedades MSI,
   ambiente, arquivos de transporte ou logs. Não cria usuário nem altera grants no ERP.
   `setup-init` confirma o diagnóstico RO antes de criar estado/identidade.
7. Chave original e senha ficam protegidas no estado Windows antes do primeiro
   pareamento. Perfil inclui o dispositivo esperado; resposta de outra identidade
   não autoriza adoção. Após pareamento confirmado, o assistente configura início
   automático e inicia **CRMFAgent**, não Windows/ERP. Estado preexistente ou efeito
   incerto exige inspeção; assistente não faz repair, limpeza ou novo pareamento.
8. Instalações novas vinculadas a dispositivo usam heartbeat v3 autenticado:
   SO/versão/arquitetura nativa, modelo/cores/lógicos da CPU, RAM fisicamente
   instalada e capacidade total/usada/livre das unidades locais com letra.
   Inclui armazenamento fixo e removível montado; não varre arquivos nem enumera
   compartilhamentos de rede. Falhas são desconhecido/null, não zero. Não envia
   hostname, IP, serial, usuário, credenciais ou dados ERP no inventário.
   Contato usa timestamp de recepção do servidor, não relógio financeiro do host.
9. QG consulta esse inventário e versão/último contato separadamente do cadastro.
   **Pareado/ativo no cadastro não significa online, coletando ou processado.**
   V1/V2 e estados originais sem dispositivo esperado não são migrados implicitamente.

## Contratos e ativação explícita

- Migration **00032** acrescenta `core.device_enrollments` e aceitação do
  inventário v3; **00033** conserva a asserção explícita e imutável de filial.
  Requerem as migrations anteriores e são forward-only. A aplicação controlada
  até 33 consta do [snapshot central de 2026-11-30](central-device-support.md),
  sem cadastro real, pareamento ou captura automática.
- `GET/POST /v1/hq/stores/{id}/enrollments` e
  `GET /v1/hq/stores/{id}/enrollments/{device_id}/profile`.
- API humana: `CRMF_DEVICE_SETUP_ORIGIN` habilita o fluxo assistido.
  `CRMF_DEVICE_SETUP_DOWNLOAD_URL` é opcional: omitido, o perfil não publica link
  e QG/instruções informam instalação assistida. URL fornecida continua exigindo
  HTTPS válido; download sem origem é recusado. Sem ambos, a capacidade fica desligada.
  A ausência de distribuidor não autoriza bootstrap LAB, fallback ou troca de versão.
- Build QG: `VITE_DEVICE_SETUP_ENABLED=1`. Default mantém a consulta somente leitura
  já publicada; não ativar UI contra um backend sem a capacidade correspondente.
- SMTP opcional: `CRMF_DEVICE_SMTP_HOST`, `CRMF_DEVICE_SMTP_PORT`,
  `CRMF_DEVICE_SMTP_FROM`, `CRMF_DEVICE_SMTP_USER`,
  `CRMF_DEVICE_SMTP_PASSWORD_FILE`. Arquivo privado/projetado read-only, sem newline;
  não montar custódia global nem usar senha do ERP/autenticação como credencial SMTP.
- Processo separado `server devices`: `DEVICE_HTTP_ADDR` explícito em rede privada,
  `DEVICE_TRUSTED_PROXIES` restritos, conexão `crmf_core` e projeção independente
  de assinatura com pin imutável já verificado por `LoadDeviceSigning`.
  Não reutiliza chave de sessão humana, não migra banco e não cria custódia.
  Compõe somente identidade/configuração/presença; gateway HTTPS precisa ser
  configurado/validado antes de distribuir um perfil com essa origem. `/healthz`
  e `/readyz` são probes privados; a segunda permite o healthcheck fixo
  `/server check-ready`, sem habilitar uma rota pública de diagnóstico.
- O novo processo **não compõe recepção/processamento de lotes, comandos remotos,
  scheduler ERP ou permissão de captura**. Esses itens continuam pendentes.

## Evidências e limites

Validação isolada cobre cadastro com MFA e intenção de escrita, conflito por loja,
perfil ligado ao cadastro/plano, ausência de código em leituras, consumo do UUID
reservado, recusa de código legado/cancelado e persistência/leitura autenticada de
inventário. Frontend cobre criação, cópia opcional, resultado incerto sem repetição,
desconhecidos e desktop/móvel. Build EXE verifica hashes dos dois MSIs e submete o
perfil realmente gerado pelo C# aos dois agentes nativos, sem rede/credenciais/
ProgramData/instalação. Isso não é um teste do lifecycle MSI/SCM.

Pendências antes de declarar o instalador **apto para uso**:

- Lifecycle instalado em Windows descartável autorizado: UAC/assinatura, MSI,
  conta virtual, DACL/DPAPI, configuração, código expirado/resultado incerto,
  pareamento, startup offline/online, parada, reboot e desinstalação preservadora.
- Preparação/assinatura/distribuição real do agente, updater, MSI e EXE; o builder
  atual produz apenas laboratório com instalação bloqueada. Não importar raízes
  de teste ou desligar verificações na máquina de trabalho para contornar isso.
- Concluir o aceite autenticado do QG e a compatibilidade Windows após a
  publicação central controlada. Nenhum dispositivo foi criado automaticamente;
  a nova custódia central de sessões é independente da identidade do agente.
- Homologar SMTP real, destinatários e entrega. Testes MIME não provam provedor.
- Renovação/reenvio explícito de convite expirado conservando o dispositivo;
  nunca recriar identidade ou código silenciosamente ao reenviar e-mail.
- Vínculo da filial contra mapeamento autorizado central, clock/fatia inicial,
  captura/transferência/processamento automáticos e política segura de recoleta.
- Pausar/retomar/reiniciar agente/recoletar com fila e confirmações duráveis;
  nenhum botão fictício ou shell remoto foi acrescentado.

A captura assistida anterior e seu lote original não são testes deste instalador.
Ver [instalador](../../installer/README.md), [consulta publicada](device-administration.md)
e [estado protegido](agent-managed-state.md).
