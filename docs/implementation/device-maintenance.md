# Dispositivos — limpeza limitada de estado expirado

Complementa [autenticação](device-authentication.md) e [ingresso](device-ingress.md).
Progresso: [issue #47](https://github.com/tomfonseca/crmf2026/issues/47).
Somente fonte/fixtures descartáveis: sem operação na VPS/MariaDB, migração
persistente, nova chave ou ativação. Recuperação coordenada continua item 10, último.

## Escopo fechado

`deviceauth.NewMaintenance(ctx, corePool)` exige pool core restrito, sem atributos
privilegiados/membership, session_user e current_user realmente core (não um
login privilegiado escondido atrás de SET ROLE), e função instalada pela migration
**00028**. Não migra, carrega signer/custódia, cria usuário, abre pool tenant ou
inicia goroutine. Não depende da elegibilidade comercial da rede/loja.

`Prune(ctx)` executa **um único passe**, no máximo 200 linhas por família (600
no total), com relógio do banco e sem aceitar cutoff, selectors ou nomes de tabela:

- challenges com expires_at <= statement_timestamp();
- sessões de máquina com expires_at <= statement_timestamp();
- slots de tentativas cuja window_start encerrou a janela fixa de um minuto.

Consumed mas ainda não expirado não entra nessa varredura. O prune por dispositivo
já existente no protocolo segue separado. Não toca devices (inclusive revogados),
chaves públicas/bindings, pins de assinatura, códigos de pareamento/issuers,
auditoria existente, sessões humanas/MFA/convites/recovery, bruto ou fatos analíticos.
Nenhuma regra de retenção comercial/lookback ou restauração é implementada aqui.

## SQL e permissões

Migration 00028 adiciona índices (expires_at,id) em challenges/sessions e índice
ordenado de janela em tentativas. `core.prune_device_state(integer)` é capacidade
SECURITY DEFINER com owner migrator e search_path fixado em pg_catalog; referências
são qualificadas. PUBLIC/auth não recebem EXECUTE; só core recebe a capacidade,
**sem grant de DELETE geral em device_attempts**. Isso não transforma o role core
em identidade humana/admin nem autoriza alteração arbitrária de seus demais dados.

O limite é validado no SQL também: NULL, zero, negativo e >200 falham antes de
qualquer remoção. Cada família seleciona candidatos ordenados com LIMIT e
FOR UPDATE SKIP LOCKED, e revalida o predicado na remoção. Janela que foi renovada
por tentativa concorrente não é apagada. Não há lock global de operador nem
lock de pai tenant/store/device: DML sobre tabelas internas efêmeras apenas.

Todas as remoções e um evento `device.maintenance_pruned` com três contagens
agregadas ficam na mesma transação. Sem IDs, IPs, hashes, provas ou tokens nesse
evento. Passe vazio não cria evento; falha de auditoria reverte todas as famílias.
A trilha antiga é preservada, inclusive para a guarda de inicialização de custódia.
Down é recusado: alterações exigem migration forward explícita, não reset.

## Deadline, repetição e observação

O passe usa contexto de até 2s, SET LOCAL statement_timeout=1500ms e
lock_timeout=100ms, com rollback final limitado a 1s. Timeout externo menor é
respeitado. Pruned contém somente contagens confirmadas após commit; falha,
cancelamento e commit incerto retornam erro/contagens zero, **não sucesso vazio**.
Um commit incerto pode já ter removido expirados e auditado: conferir trilha/estado;
nunca inferir ausência de efeito a partir das contagens de erro.

`Run(ctx, schedule, logger)` é chamado explicitamente pelo dono do processo.
Executa imediatamente, depois espera o intervalo **após** cada passe terminar;
sem catch-up, drain loop ou retries imediatos. Default: 1 minuto/timeout 2s.
Configuração explícita aceita intervalo 1s–5min, timeout 100ms–2s e não maior que
intervalo; valores inválidos/nil logger/capacidade ausente são recusados.
O mesmo objeto não inicia dois Run simultâneos. Réplicas/objetos distintos podem
cooperar por SKIP LOCKED; isso não constitui agendamento distribuído durável.
Cancelamento interrompe trabalho cooperativo/espera e encerra normalmente.

Log por passe: mensagem estática e três contagens no sucesso (inclusive zero),
ou warning estático sem erro SQL/DTO no fracasso. Logger/sink são do processo e
devem ser não bloqueantes/limitados; não há goroutine destacada para callbacks.
Zero significa nenhuma linha removida naquele passe, não prova ausência global
de expirados/locks. Lote cheio persistente sugere backlog e exige observação,
medição/capacidade/autovacuum; não aumentar para drain ilimitado silenciosamente.

**Não é chamado por cmd/server, pelo servidor/handler de dispositivos ou pelo
worker publicado.** Ativação precisa de wiring/profile/edge/custódia deliberados,
alertas agregados e integração operacional da [confirmação de matrícula
incerta](device-pair-state.md), cujo protocolo/helper já existe em fonte/fixtures.
Os desafios pair_state também são expirados pelo mesmo passe. O piloto continua
control24/tenant2; não é prova de extração/recepção/carga, capacidade ou recuperação.

## Evidência reproduzível

Suite de device auth no harness `tests/integration/device-auth.sh`, com opt-in,
marker conferido antes de migrar, PG efêmero/socket-only e fixtures sintéticas:

- preservação de token/challenge vivos, rede suspensa/loja inativa e bindings;
- nonce expirado removido continua sem replay, mesmo com assinatura válida;
- 401 registros expirados por família, quatro passes concorrentes, <=200 por
  família/passe e soma de auditoria igual à remoção confirmada;
- rows bloqueadas puladas, janela renovada/saturada mantida e rate limit vivo
  continua negando tentativa;
- limites SQL inválidos/ACL auth/migrator/core, rejeição de login privilegiado
  atrás de SET ROLE e ausência de DELETE geral;
- falha da auditoria e cancelamento com a segunda família bloqueada revertem
  o passe completo; perda de EXECUTE não vira sucesso vazio;
- execução agendada real, sem relógio fake: dois ciclos, duplicação recusada,
  cancelamento, warning seguro, recuperação no ciclo seguinte e sem retry imediato.

A suíte completa de device auth/manutenção (22 casos top-level, nove novos de
manutenção) foi repetida 20 vezes: 440 passes/zero falhas. Go completo, SQLC,
lint comum/Linux-integration, regressões QG/custódia, Python e scans source/binário
passaram nos escopos executados. Isso não certifica ausência de risco, throughput,
HA, rotina de produção ou recuperação coordenada.

Grandes populações de rows são inserções diretas **exclusivamente sintéticas de
carga de GC**, não protocolo de matrícula ou evidência de coletores reais. Nunca
rodar a fixture contra DEV persistente, parceiro ou piloto.
