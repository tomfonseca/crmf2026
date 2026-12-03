# Suporte central a dispositivos — publicação controlada

## Snapshot posterior — pipeline central publicado em 0.1.4

Após autorização **“execute”**, foram publicados recepção/processamento no
processo privado `devices`, rotas correspondentes no gateway e leitura do último
lote processado nas telas existentes. A consulta independente de 2026-11-30
confirmou os quatro serviços saudáveis, **zero dispositivos/reservas/lotes raw**,
raiz raw nova e vazia, PostgreSQL no mesmo lifetime, schemas control 33/tenant 3,
custódias e mounts preservados e arquivos estáticos Dash byte a byte iguais.

**A janela de captura permanece desligada.** Não houve ERP, leitor, instalação ou
serviço Windows, pareamento ou coleta. Não se declara E2E aceito. Suítes de testes
continuaram adiadas; houve admissão da configuração e prontidão operacional.
A imagem candidata anterior falhou na inicialização, foi preservada sem restart
cego e substituída por nova imagem corrigida. Ver
[publicação 0.1.4](agent-0.1.4-central.md) e
[primeiro ciclo](agent-first-cycle.md). Este é um snapshot, não estado permanente.

## Snapshot inicial de 2026-11-30 — identidade e presença

Publicado o suporte central de **cadastro, pareamento e presença**, após autorização
expressa do operador. Isso **não homologa o instalador Windows**, a configuração
protegida da conta virtual ou o ciclo automático ERP → ingestão → indicadores.

- Control migrado de 24 para **33**; tenant preservado em 3. Migrations de
  dispositivos são forward-only: não executar Down para desfazer esta publicação.
- API humana e QG com cadastro assistido por loja. Permanecem sessão/MFA,
  autorização de plataforma, intenção de escrita, revisão e limites.
- Processo privado separado `server devices`, com usuário restrito, rootfs somente
  leitura, redes internas e somente duas projeções read-only: credencial core e
  assinatura de dispositivos. Não monta custódia humana, tenant ou operador.
- Custódia **nova e independente** de assinatura de sessões de dispositivos,
  inicializada apenas após confirmar plano de dispositivos vazio. Pin público
  imutável, preservação cifrada antes do commit e projeção do mesmo original.
  Não é certificado Authenticode e não substitui chave humana, SSH ou do agente.
- Gateway libera somente identidade, consulta de pareamento e configuração/presença.
  Demais caminhos de dispositivos são recusados; probes ficam privados.
- Nenhum instalador é anunciado para download. Perfil omite `download_url` e
  instruções indicam instalação assistida, sem fallback para pacotes LAB.
- SMTP não configurado: não se oferece envio como se estivesse disponível.

Verificação independente posterior encontrou API, PostgreSQL, edge e listener
saudáveis, com **zero dispositivos, reservas, tentativas, desafios e sessões de
máquina**. Custódias anteriores, mounts, endereços privados e lifetime do
PostgreSQL foram preservados. Cópias cifradas individuais dos bancos precederam
as migrations; elas não comprovam recuperação coordenada ou cópia externa.

Testes executados: Go completo, lint Go, integração PostgreSQL/MFA do cadastro,
tipos, 188 testes frontend, lint/build e validação do gateway. Um timeout de
carregamento no Dash sob execução concorrente não reproduziu isolado; a suíte
completa passou com concorrência limitada. Smoke HTTPS foi somente anônimo/GET:
negou acesso sem sessão/credencial, manteve probes privados e recusou entrada de
lotes. Isso não é aceite autenticado de usuário ou pareamento real.

A instalação Windows original permaneceu 0.1.0, com bytes preservados, serviço
Manual/Parado e sem diretório de estado no snapshot. Não foram executados
instalador, atualização, configuração, pareamento ou ativação do serviço Windows
por esta publicação.

## Confirmação autenticada de tela pelo operador

Após publicação, o operador respondeu **“tela confirmada”** à solicitação de fazer
login normalmente no QG, selecionar a loja e conferir **Novo dispositivo**, sem
clicar ou gerar código. Registra-se aceite **somente dessa visualização**,
reportado pelo operador. Não é execução autenticada pelo assistente, criação,
pareamento, configuração Windows ou aceite de segurança/ciclo operacional.

## Próximas fronteiras — ainda não aceitas

1. Execução deliberada do cadastro, distinta da visualização já confirmada;
   só após revisar a compatibilidade Windows e obter o escopo da próxima ação.
2. Compatibilidade exata da instalação 0.1.0 com os contratos usados; eventual
   transição de versão exige procedimento preservador e autorização própria.
   Não misturar binários, MSI, updater ou perfis incompatíveis silenciosamente.
3. Configuração protegida, ACL efetiva da conta virtual, identidade esperada e
   pareamento confirmado, cada efeito autorizado separadamente.
4. Renovação/reenvio preservador, vínculo autenticado da filial, scheduler,
   recuperação e primeira janela nova explicitamente autorizada de captura/envio.

Na publicação inicial descrita nesta seção, não foram habilitados captura,
recepção/processamento de lotes, scheduler ERP ou comandos remotos. A publicação
posterior do pipeline está registrada acima; captura continua desabilitada.
O lote assistido anterior não pode ser reutilizado para testar
esta automação. Permanecem os [débitos de assinatura e Windows descartável](windows-agent-technical-debt.md),
os gates de [publisher](windows-publisher-admission.md) e as limitações do
[teste manual](../runbooks/windows-agent-manual-test.md).

Evidências privadas locais: `.tools/central-devices-v1/`, incluindo manifesto do
candidato, autorização, intents, confirmação da preparação/ativação e consultas
independentes. Segredos, dumps, digests financeiros e snapshots de custódia não
são fixtures de Git/CI. Este documento registra o snapshot, não estado permanente.
