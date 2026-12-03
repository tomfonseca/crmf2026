# Contrato central da jornada de instalação

## Situação e limites

**Suporte central publicado em01/12/2026, após autorização explícita**, com
migração control34, runtime isolado de instalação e três rotas HTTPS restritas.
Não é entrega do instalador operacional. A janela v4 aprovada continua sendo
prévia visual. O controller gráfico, efeitos duráveis do instalador, adoção formal
da identidade pelo agente, testes sob contas reais e readiness final seguem
pendentes. Não há cópia informal de chave nem segundo pareamento para contornar
essas pendências.

Nenhuma operação desta implementação exige substituir a instalação existente,
reaproveitar seu estado, liberar leitor ERP, alterar grants ERP, iniciar captura,
ativar piloto ou retomar o ensaio histórico. Código real não é criado/renovado
como parte dos testes automatizados.

## Pré-validação não consumidora

`POST /v1/devices/install/prevalidate`, JSON `{code}`, sem cookies, Origin,
Authorization, query ou transporte de navegador. Limite de128 bytes. O código é
secreto; não deve entrar em argumentos, arquivos de progresso, logs ou URLs.

O serviço compartilha o orçamento de tentativas de pareamento. Sob a mesma ordem
de locks de política/loja/prova/reserva, exige:

- loja ativa e versão atual da prova, código não usado/revogado/expirado;
- reserva QG pendente com identidade esperada e `source_store` explícito positivo;
- nenhuma identidade ativa na loja; nunca substitui um vínculo existente;
- plano/intervalo disponível e ERP/fuso compatíveis com o cliente.

Responde `installer-preflight/v1`, identidade reservada, nomes permitidos,
ERP/fuso, filial explicitamente vinculada, intervalo e horários UTC do servidor.
Cabeçalho de sucesso `X-CRMF-Installer-Protocol: 1`, JSON/no-store. Não retorna
código, credencial, JWT ou chave. A transação observacional faz rollback; apenas
contadores de tentativas são persistidos separadamente. Não muda validade,
reserva ou dispositivo e não concede autoridade para pular a revalidação do Pair.

O cliente usa o transporte HTTPS restrito existente, sem proxy de ambiente,
redirect, retry ou origem derivada do código. A CLI interna
`bootstrap-prevalidate --origin <origem-do-pacote> --input pipe-v1` recebe somente
um frame secreto herdado/EOF e retorna o destino; não aceita `--state` nem cria
chave/raiz. Não é a UX final do instalador.

## Presença do updater e recibos

- `POST /v1/devices/updater/heartbeats`: até8192 bytes, JSON estrito.
- `GET /v1/devices/updater/heartbeats/{observation_id}`: consulta sem corpo.
- Protocolos e validação em `internal/shared/installprotocol`; permanecem
  semanticamente separados de `agentcontrol.Heartbeat`.

Ambas as rotas exigem a sessão do device e revalidam o vínculo vivo em transação.
A autenticação continua usando challenge/prova/token existentes. A chave original
permanece local; o novo contrato não cria uma identidade de agente.

A escrita registra última observação e recibo na mesma transação, sob os locks
de `WithSession`. Exige a mesma instalação, sequência crescente, revisão não
regressiva e etapa não regressiva. A primeira observação confirmada deve estar
em `awaiting_database`. A sequência pode ter lacunas quando observações anteriores
foram comprovadamente ausentes. Máximo de12 observações novas por minuto/device.
Um UUID já registrado retorna somente seu recibo original e apenas se o digest
do corpo recebido ainda coincidir; não cria outro efeito ou novo horário.

O recibo vincula protocolo/componente, UUIDs, sequência, SHA-256 do JSON canônico
da amostra e horário UTC do servidor. A confirmação só é emitida após commit.
Perda de resposta exige consulta da observação original, não repetição de POST.
Somente GET autenticado com consulta concluída pode retornar404 JSON com
`absent:true` e identidade/observação exatas. Toda resposta reconhecida exige
`X-CRMF-Updater-Protocol: 1` e `Cache-Control: no-store`. Um404 genérico, timeout,
erro SQL ou corpo incompleto não prova ausência.

As etapas são afirmações do instalador privilegiado, **não verificações centrais
de MariaDB, conta Windows ou serviço**. Presença do updater não altera
`core.devices.agent_version`/`last_heartbeat_at`, observações do agente, fila,
recepção raw, janela de captura ou autorização de coleta.

## Persistência e ativação explícita

A migração control34 cria somente:

- `core.device_installations`: último estado/inventário e orçamento por minuto;
- `core.device_installation_receipts`: recibos imutáveis por device/observação,
  com sequência única por instalação.

`crmf_core` recebe SELECT/INSERT/UPDATE na primeira e somente SELECT/INSERT nos
recibos. Não há grant UPDATE/DELETE em recibos, exclusão por manutenção ou down
migração destrutiva. Não se infere ausência a partir de um prazo de retenção.
Antes de ampliar o piloto, dimensionar armazenamento da história: a frequência
normal é uma amostra/minuto e não existe pruning neste protocolo.

O runtime de devices exige `DEVICE_INSTALLER_V1=1`, recusa qualquer outro valor
não vazio e verifica as tabelas antes de abrir o listener. Sem flag, as rotas
novas não são montadas. Não há ampliação automática do perfil HTTP humano.
`deploy/vps/Caddyfile.installer` é apenas configuração candidata com três matchers
restritos; endereço privado e ordem de import precisam ser verificados no destino.
No rollout de01/12/2026, o novo runtime usa as duas bridges internas existentes,
sem portas publicadas, e recebe somente a projeção pgpass de core e a projeção
original de assinatura, ambas read-only. Não recebe analytics, credencial tenant,
raw root ou janela de captura. Limites:160MiB,0,25CPU,64PIDs,pool de duas conexões.

A publicação preservou processos/imagens de API, devices e PostgreSQL existentes.
O edge exigiu uma substituição controlada, pois seu admin está desabilitado e a
configuração é embutida. Houve Stop normal sem force-kill; volumes ACME, redes,
IPs e aplicações web foram preservados. A configuração adaptada foi comparada:
removidas exatamente as três rotas novas, a configuração restante é equivalente.

Um candidato inicial ficou unhealthy por healthcheck CMD-SHELL numa imagem sem
`/bin/sh`, apesar de `/server check-ready` funcionar por execução direta. Ele foi
encerrado normalmente, sem force-kill, e conservado como evidência. O candidato
substituto usa `test: [CMD, /server, check-ready]` e ficou saudável. Não reutilizar
os workers/intents consumidos nem reiniciar esse candidato inicial.

Read-only posterior confirmou control34, um device original ativo, zero sessões,
observações de agente e recepções raw naquele instante. As sete verificações
públicas HTTPS passaram: novas rotas reconhecidas/protegidas, config antiga ainda
exigindo autenticação, rota desconhecida recusada e QG/login Dash disponíveis.
Isso não é teste positivo de código real/recibo autenticado na produção: nenhum
código ou credencial de máquina real foi submetido por essas verificações.

A identidade pública do assinante Windows e o teste operacional completo ainda
precisam ser resolvidos. A política de editor é
[ADR0039](../adr/0039-source-pinned-windows-setup-publisher.md); não substituímos
certificado aprovado por uma chave SSH, certificado LAB ou bypass de WinTrust.

## Validação executada

- Testes Go dos pacotes compartilhados, deviceclient, bootstrap, deviceauth,
  httpapi, cmd/server e cmd/updater no host Windows.
- `go vet` desses pacotes e typecheck dos workspaces web.
- Integração Linux em PostgreSQL descartável, com rede Docker `none`, mounts
  somente leitura, cluster próprio em tmpfs, papel de aplicação restrito e TLS
  loopback. Passaram pré-validação, reserva/pareamento, handler real com clientes
  de instalação/updater, recibo/reconsulta, negação de troca de identidade,
  limitação de observações e regressões selecionadas de autenticação/presença.
- Testes completos do pacote bootstrap em Linux descartável, incluindo lease,
  journal, resposta perdida e prova original, com vault exclusivamente sintético.

Uma execução mais ampla da suíte deviceauth mostrou falhas em cenários raw/sales
com `raw reception outside enabled policy`. A causa não foi estabelecida nesta
etapa e a suíte ampla **não está declarada verde**. Um teste novo inicialmente
tentou alterar `expires_at` de prova já criada e foi corretamente rejeitado pelo
trigger imutável; corrigimos a fixture para inserir uma prova originalmente
expirada, sem relaxar o banco. A seleção relevante foi recompilada e passou.

OpenAPI e clientes Go/TypeScript foram regenerados. Instalação Windows real,
DPAPI/ACL/SCM, assinatura/publicador, credenciais ERP e UI operacional não são
comprovados por essa evidência. Os testes anteriores à publicação ficam no
diretório privado `.tools/installer-real-journey-v1/`. Metadados antes/depois,
manifestos, comparação de proxy, falha/correção do healthcheck e smoke público
ficam em `.tools/installer-central-rollout-v1/`, fora do repositório público.
Os correspondentes intents e configurações de recuperação também foram
conservados no diretório privado da release na VPS. Falha operacional exige
inspeção/reconciliação, nunca replay dos scripts de rollout.
