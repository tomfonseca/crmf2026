# Recuperação de senha via Resend na VPS

Este runbook é para **recuperação de senha do Dash e do QG**, não convites ou
instruções do agente. A integração é opt-in; não cria recursos no Resend,
não altera DNS/deploy e não prova entrega real. Mailpit continua exclusivo de DEV.

## Antes de ativar

1. Remetente aprovado: `nao-responda@crmfarma.app.br`. Confirmar no painel
   Resend que `crmfarma.app.br` consta como verificado para envio. A presença
   de DKIM/SPF no DNS público não confirma permissão da chave ou entrega.
2. Desabilitar rastreamento de cliques e aberturas no domínio usado para auth.
   Não aceitar reescrita do link nem relay que registre o token. Gerar chave
   com permissão apenas de envio, restrita ao domínio quando disponível.
3. Validar saída da VPS para `smtp.resend.com:587` e TLS com a cadeia pública.
   O adaptador exige STARTTLS (TLS 1.2+) antes de autenticar; sem fallback.
4. Confirmar que o banco de controle tem as migrações da fila aplicadas e
   preservar a custódia de autenticação existente. Usar o role de auth e as
   mesmas origens/custódia da API. Não apontar processos DEV a esse banco.

## Configuração

`APP_ENV=production` e `AUTH_ENABLED=true` em ambos os processos, com a
configuração existente de banco de auth, custódia e origens HTTPS. Não definir
`AUTH_RECOVERY_MAILPIT_URL`.

| Variável | API (`server api`) | Worker (`server auth-mail`) |
| --- | --- | --- |
| `AUTH_RECOVERY_RESEND_ENABLED=true` | Habilita apenas a entrada na fila | Habilita o consumo e envio |
| `AUTH_RECOVERY_RESEND_FROM` | Não montar | `nao-responda@crmfarma.app.br` |
| `AUTH_RECOVERY_RESEND_KEY_FILE` | Não montar | Caminho absoluto, arquivo regular privado (0400/0600), sem quebra de linha, projetado somente leitura e legível pelo UID do worker |

Não guardar a chave no Git, no ambiente nem em argumentos. O worker não precisa
publicar porta, receber credenciais de analytics ou acessar a custódia global.

Na VPS do piloto, [`deploy/vps/compose.auth-mail.yaml`](../../deploy/vps/compose.auth-mail.yaml)
prepara somente o projeto `crmf-auth-mail`. O worker usa a rede externa (já
existente) `crmf-pilot_database` para PostgreSQL e uma bridge própria de saída,
sem se conectar à rede de ingresso. A bridge não restringe destinos por si só;
verificar a política de egress e testar SMTP a partir da rede do worker. Conferir
nome/alias do banco e permissões de rede na instalação ativa antes de subir.
`CRMF_AUTH_MAIL_PGPASS_FILE` deve conter apenas a entrada do role `crmf_auth` para
esse banco (não montar o `.pgpass` mais amplo da API). Usar a mesma versão e hash
da chave de auth, projetada em `CRMF_AUTH_MAIL_PROJECTION_FILE`, e a imagem
imutável depois da publicação do release revisado. O CD existente não cria
esse projeto automaticamente.

Antes de habilitar a entrada na API, iniciar o worker e confirmar a prontidão
local dele. Readiness da API só comprova acesso à fila, não saúde do worker ou
entrega. Não ativar o recurso sem supervisão do processo de envio.

## Aceite e pausa

Com identidades descartáveis controladas, uma por realm, solicitar pela UI,
confirmar chegada na caixa de entrada, conferir domínio/rota e abrir o link.
Validar uso único, expiração de 30 minutos, login com a nova senha e preservação
da mesma passkey (quando cadastrada). Não testar na conta de operador existente
ou registrar URL completa, token, chave ou conteúdo de e-mail. O `202` da API é
uniforme e não confirma envio; a aceitação SMTP não confirma chegada à caixa.

Para desativar, remover o opt-in da API e pausar `auth-mail` conforme o plano
operacional. Preservar banco e custódia: claims não retornam para a fila; não
reenviar automaticamente em caso de entrega incerta. Pedidos pendentes que não
forem processados expiram. A habilitação do Resend não altera a política de MFA.
