# Observação nativa do bootstrap Windows

**Fonte/fixtures; não é instalador operacional nem aceite de conta real.**

`Observe(ctx, effectID, plan)` faz uma consulta somente leitura de um serviço de
catálogo fechado (`CRMFAgent` ou `CRMFUpdater`). O plano contém caminho local do
binário, raiz pública de estado, SHA-256 do **binário público do pacote** e tipo de
SID. Deve vir do pacote confiável e do destino imutável do instalador; não do
código de pareamento, de saída SCM, de credenciais ou de JSON editado pelo usuário.

## Fatos observados

- Manager com `SC_MANAGER_CONNECT`; serviço apenas com `SERVICE_QUERY_CONFIG`
  e `SERVICE_QUERY_STATUS`. Não usa `mgr.Connect`/ALL_ACCESS. Não registra, inicia,
  para, reconfigura, apaga ou enumera serviços.
- Configuração inicial exata: processo próprio, início sob demanda, controle de
  erro normal, sem dependências, delayed-auto ou ações/comandos de recuperação.
  Tipo configurado e tipo de execução são lidos separadamente; ambos precisam
  indicar processo próprio para `configuration_matches`.
- Updater: `LocalSystem`, `service --bootstrap-state`. Agente:
  `NT SERVICE\CRMFAgent`, SID irrestrito, `service --state`. Não aceita outra
  conta/comando ou promove o modo bootstrap para o executor antigo.
- Só lê o binário planejado quando a configuração corresponde. Caminhos locais
  canônicos, nomes `agent.exe`/`updater.exe`, volume fixo NTFS; abre existentes
  somente para leitura, prende ancestralidade e recusa reparses/redirecionamento.
  Hash limitado a 64 MiB; não abre a raiz de estado/segredos/spool, não cria sentinelas
  nem altera ACLs. SHA não é Authenticode e não comprova ACL/owner seguro.
- Duas consultas de configuração/status pelo mesmo handle cercam a leitura do
  binário. Mudança entre elas, erro, cancelamento, falta de acesso ou fechamento
  malsucedido invalidam o resultado. Não há replay de efeitos.

A API SCM preenche ponteiros absolutos em buffers de bytes. Eles são explicitamente
pinados para não permanecerem na stack Go móvel; ponteiros/UTF-16 são verificados
contra os limites antes de decodificação. Valores arbitrários de ImagePath/conta/
comandos de recuperação nunca saem da biblioteca, nem são logados ou hashados.

## Evidência e limites

`Observation` contém apenas IDs, digest do plano público, horário UTC informativo,
flags fechadas, estado/PID/códigos numéricos. `DigestFor` confere o UUID da tentativa,
serviço e plano exatos. O controlador ainda deve conferir o `TargetSHA256` da
**intenção original durável**. Digest é vinculação de metadados, não assinatura,
prova de quem consultou ou autorização para resolver journal/avançar/iniciar.

`absent_now` só vem de `ERROR_SERVICE_DOES_NOT_EXIST` após consulta SCM bem-sucedida.
Não é prova de que uma escrita anterior incerta nunca aconteceu ou não terminará
mais tarde. Não permite marcar `not_applied`/repetir: faltam, entre outros, prova
independente de quiescência do ator original e a reconciliação dos demais recursos.

Serviço Running/PID, conta configurada e bytes encontrados **não** comprovam
acesso sob o token real, banco, identidade adotada, recibo central ou readiness.
`publisher_verified`, `actual_account_access_verified` e
`agent_readiness_verified` permanecem falsos. Não há captura, rede ou pareamento.
As observações são pontuais, não lock de execução: guardas/assinatura/elevação do
worker e verificações de uso posteriores seguem obrigatórias. Contexto é conferido
entre leituras limitadas; não cancela à força uma RPC Win32 síncrona. UI deve
consultar fora da thread gráfica.

## Interface interna e testes

`updater bootstrap-service-observe --plan <plano-público> --effect-id <UUID-original>`
retorna essa observação, sem receber `--state`, código, senha ou comando arbitrário.
Plano canônico até 4096 B; duplicatas/aliases/desconhecidos/ausências/nulls/trailing
JSON são recusados. Não abre lease/DPAPI/journal e não o resolve automaticamente.
É interface do futuro controlador gráfico, **não** uma jornada manual de JSON/CLI.

Testes Windows amd64 e 386 executados: lógica/reconciliação negativa, consulta
query-only ao serviço nativo `EventLog`, nome aleatório inexistente e arquivo/
symlink temporários próprios. Os testes não consultam/controlam serviços CRMF
instalados. Repetição nativa amd64: 20 passes. Linux executa somente a lógica e a
recusa explícita do adaptador não suportado, em fixture sem rede/read-only/nonroot.
Nenhum teste comprova instalação, Start/Stop, DPAPI, ACL ou readiness real.
