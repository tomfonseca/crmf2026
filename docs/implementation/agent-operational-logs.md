# Logs operacionais locais — item 7

Implementado no fonte e integrado aos handlers de `CRMFAgent` e `CRMFUpdater`.
Não é aceite de serviço instalado, auditoria íntegra, heartbeat, diagnóstico
remoto ou autorização para repetir efeitos. O item7 permanece aberto.

## Conteúdo e limites

`internal/agent/runlog` aceita somente códigos de evento fechados. Cada linha JSON
contém exatamente `time`, `level`, `component` e `event`. Não recebe texto livre,
`error`, URL, SQL, versões arbitrárias, identidade, configuração, senha, chave,
token ou payload. Eventos cobrem startup/readiness, ciclo, cancelamento, parada,
aplicação, saúde e rollback. Um erro genérico não é rotulado como `revoked` sem
confirmação de revogação; a propagação dessa causa ainda é pendência do agente.

- Arquivo por **data UTC operacional**, `YYYY-MM-DD.jsonl`; não é data de negócio
  ERP. Este relógio jamais escolhe janela, cursor ou autoriza autenticação/captura.
- Retenção máxima de14datas UTC, incluindo a atual. A limpeza ocorre na escrita;
  não há daemon que mexa em logs de serviço parado.
- Limite agregado de **50.000.000bytes de JSONL por instalação**, repartido em
  **25.000.000 por serviço**. Os budgets independentes evitam um journal/log
  compartilhado com autoridade do agente sobre metadados do updater. O pequeno
  marcador/lease e overhead de filesystem não entram nessa soma lógica.
- Antes de ultrapassar o budget, remove somente logs datados mais antigos,
  inclusive dentro dos14dias se necessário. Nunca trunca/apaga o dia ativo.
  Se o dia ativo não comportar outra linha, retorna `ErrFull`, sem append parcial.
- Relógio regressando para antes do último arquivo retorna `ErrClock` **antes**
  de limpar/escrever; não reabre um dia anterior. Data indisponível também recusa.
- Limites fixos, sem flags/variáveis de ambiente de bypass. Não há exportação,
  compressão nem envio automático de arquivos ou `state.db`.

## Layout e compatibilidade

O layout aninhado `C:\ProgramData\CRMF\logs` continua sendo o alvo da especificação,
mas exige migração de layout compatível. Os estados/journals v1 atuais têm inventário
estrito; inserir `logs` dentro deles faria uma baseline anterior recusar reabertura
no rollback, mesmo com os mesmos schemas anunciados no manifesto de release.

Neste incremento usa-se **sidecar privado determinístico**, sem mudar inventário,
configuração, DPAPI ou schema SQLite originais:

```text
<estado-original-do-agente>.logs\
<runtime-original-do-updater>.logs\
  lease.lock                  CRMF/operational-log/v1
  YYYY-MM-DD.jsonl
```

Somente após abrir/validar o estado original o handler abre seu log. Não há flag
para apontar logs para diretório arbitrário. Migração ao layout final não pode
apagar logs nem alterar estado para forçar uma baseline antiga a abrir.

## Proteção e conservação

Criação aplica owner/DACL privada desde o início, via `privatefs`. Logs do agente
permitem sua conta virtual e SYSTEM/Administradores; os do updater usam política
system-only, excluindo autoridade de `CRMFAgent`. Fixtures pessoais não viram
instalação LocalSystem implicitamente. NTFS/ancestrais e recusa de reparse seguem
a política Windows existente; não há ajuste global de ACL/TEMP ou certificado.

Lease exclusivo entre processos e mutex entre goroutines. Cada append escreve
uma linha completa, faz Sync e fecha o handle; erro/parcial não é truncado nem
reparado. Inventário é limitado antes de qualquer remoção: só marcador e até14
arquivos datados regulares, privados, sem symlink/reparse/hardlink. Arquivo extra,
ACL insegura, raiz/marcador substituído, quota já excedida ou última linha sem
newline causam recusa e conservação, não limpeza corretiva.

A verificação do log existente confere limites, identidade/ACL/link e terminador;
não relê/valida todo o JSON histórico a cada append. **Não** afirma integridade
criptográfica ou ausência de conteúdo adulterado por um administrador/serviço
já confiável. Futuro envio de diagnósticos precisa validar/sanitizar conteúdo
inteiro; copiar esses arquivos cegamente não é uma implementação autorizada.

Diretório existente com marcador ausente/incompleto não é adotado/recriado.
Remoção total de um diretório exclusivamente operacional permite uma nova criação
de logs, pois logs não são identidade ou journal; isso não dá permissão de reset
para `config.json`, `secrets.bin`, `state.db`, spool, staging ou updates.db.

## Ciclo dos serviços e falhas

- Abre logs antes de anunciar Running/começar ciclo. Falha de observabilidade
  impede iniciar novo trabalho, sem tentativa de reparar o diretório.
- Durante operação, logs não substituem intenções/recibos do journal. Falha após
  efeito não transforma sucesso confirmado em autorização para repeti-lo.
- Falha positiva de saúde já observada no updater mantém a política de rollback
  pelo journal original **mesmo se o log de saúde/rollback falhar**. O handler
  termina com erro de observabilidade após quiescência; não reexecuta efeito.
- Stop/Shutdown cancela o worker, espera terminar, fecha estado/journals, registra
  resultado genérico e fecha o log. Fechamento não confirmado não é sucesso.
- Não há tentativa de esconder falha com log em stdout público, um segundo
  destino, outra identidade, reset de diretório ou arquivo sem ACL.

O agente já registra `heartbeat_started`, `heartbeat_ok` e `heartbeat_failed`
com códigos fechados no ciclo de presença/filas. Falha antes do log inicial
impede POST; perda de resposta não produz `heartbeat_ok` nem autoriza replay.
Os handlers continuam sem scheduler de extração/telemetria completos e o updater
continua executor de planos previamente preparados, não OTA completa.

## Validação

Testes exercem JSONL completo, append concorrente, exclusão de writer/reabertura,
quota e rotação, relógio regressivo, arquivos estrangeiros/incompletos, hardlinks,
symlinks quando permitidos e preservação da configuração/ciphertext do agente.
Fixtures de quota reduzem somente o limite interno para testar bordas sem gerar
25MB de dados; os limites públicos de produção são verificados separadamente.

Nos handlers SCM os canais/efeitos são simulados: arquivos, DACLs/leases e DPAPI
nas suítes do agente são reais, mas nenhum serviço do host é registrado ou
controlado. Windows instalado/conta virtual real e assinatura continuam com
aceite próprio. `tests/integration/agent-portable.sh` inclui a suíte runlog no
container isolado sem rede ou volumes de dados persistentes.

Na validação deste incremento: suítes do agente/updater nativas amd64×3 e386×1,
10suítes portáveis Linux, lint com tag integration Windows/Linux, vet, scanner
escopado e builds dev das duas arquiteturas passaram. Também passou `go test
./... -count=1 -timeout=180s` do módulo raiz no Windows com a árvore local atual
(sem tags de integração; não inclui módulos aninhados/frontend nem aceite real).
O caso nativo de mover diretório com lease ficou explicitamente skipped porque o
Windows impediu o rename; a recusa por identidade é exercida na suíte Linux.
Não foi usado esse skip para afirmar teste de substituição executado no Windows.
