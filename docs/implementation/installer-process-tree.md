# Árvore nativa e continuação da sessão original

## Estado

Incremento de **fonte e fixtures nativas**, não instalação operacional.
O launcher de `internal/setupstage` agora contém o WPF e os workers descendentes
no mesmo Job Object desde a criação. **O fluxo gráfico agora usa a capacidade
viva**, com entrada UAC e coordenador original autenticado implementados em
fonte. UAC/editor positivos, reabertura após perder o guardião e aceite instalado
continuam sem homologação. [Decisão e alternativas](../adr/0041-native-installer-tree-custody-without-kill.md).

## Custódia nativa da árvore

- `CreateJobObject` cria job sem nome/handle herdável, com limites padrão zero.
  Não há KILL_ON_JOB_CLOSE, BREAKAWAY_OK, SILENT_BREAKAWAY ou TerminateJobObject.
- `PROC_THREAD_ATTRIBUTE_JOB_LIST` associa o filho **na própria CreateProcess**,
  antes da primeira instrução. Não há criar/suspender/atribuir/resumir ou lançar
  sem job após erro. Incompatibilidade com Windows/job ancestral recusa.
- Ambiente fechado e não herança de handles continuam intactos. O worker C#
  conserva seus três handles explícitos para o Go; descendentes ordinários
  herdam a associação ao job, não a handle do job.
- A espera confirma saída do handle raiz e aguarda contagem ativa zero no MESMO
  job retido, rechecando a política. Uma consulta inválida não significa vazio.
  Buffers/atributo são pinados durante chamadas nativas; ABI é exercitada x64/x86.
- Se raiz terminou mas há descendente, guarda/lock/editor continuam retidos.
  Sem kill, restart, cancelamento do filho, timeout como prova ou PID reaberto.
- `treeQuiescent` reconsulta o job original. Fechamento/query incerto conserva
  **todas** as guardas, sem publicar terminal a partir de fato antigo.

O job não acompanha operações executadas pelo SCM/Windows Installer em processos
hospedados pelo OS, nem representa readiness dos serviços. Os serviços agent/
updater devem continuar vivos; efeitos fora do grupo dependem dos journals,
fences, recibos e reconciliação específicos existentes. Contagem zero não
permite repetir MSI/Start/adoção incertos ou inferir acesso ERP/conta real.

## Continuação por capacidade viva

`Lease.RunContinuable(ctx)` é opt-in no código confiável, não flag de usuário.
Após término positivo da raiz/árvore, preserva job, arquivos, ancestrais, editor
e lock exclusivos originais em vez de encerrá-los. Uma retenção forte própria
sobrevive ao abandono do await/referência pelo caller, sem expiração automática;
transferência e Close limpo são os únicos caminhos de liberação. O resultado público durável
pode registrar `process_tree_quiescent:true`, mas o registro **não é autoridade**.

`Lease.Next(ctx)` exige a MESMA capacidade ainda viva e uma consulta nativa nova,
fecha o escopo encerrado e transfere a custódia/lock uma única vez para outra
lease single-use. Cópias da lease anterior não podem duplicar a transferência.
Cada sessão cria novos `handoff-02-intent/result.json` até32; não sobrescreve o
handoff original, reextrai arquivos, refaz pairing ou limpa journals do produto.
A nova UI deve começar por inspeção/reconciliação, sem novo despacho automático.

Erro de consulta/fechamento impede transferência e mantém quarentena. Fechar a
capacidade, perder o guardião/crash ou reconstruir um objeto a partir de booleanos
não permite Next. `RecoverPrepared` continua recusando handoff consumido, mesmo
com exit0/registro de árvore quiescente. Não criar stage novo para escapar disso.

`cmd/setup-journey` agora usa `RunContinuable`:72 distingue pausa do host gráfico,
sem aceitar erro MSI como sucesso. Erro de UI com árvore positivamente encerrada
continua sendo erro, mas `ReconciliationAvailable` conserva o original para nova
sessão explicitamente solicitada que começa por Inspect. Vida nativa incerta não
é promovida a essa capacidade. O [coordenador/UAC](installer-uac-resume.md) liga
nova execução admitida ao guardião vivo, sem serviço ou auto-start. Perder a
capacidade original ainda recusa recuperação por JSON/PID/job-name.

## Regressão de fechamento

`TestOriginalScopeCloseFailureRetainsAllCustody` reproduziu uma lacuna: erro no
close do filho ainda levava ao fechamento do store. Agora um erro de close, que
pode incluir reconsulta nativa do escopo, retém job/custódia/actuator e não publica
handoff-result. Segundo close não tenta novamente nem transforma incerteza em
sucesso. O teste vermelho e a correção verde estão preservados.

## Validação

`.tools/installer-tree-v1/validated-03/receipt.json`:20 verificações exit0:

- Suítes Windows x64/x86:111 casos/subcasos por arquitetura, sem skips.
- Go fixture raiz cria um descendente e sai. O teste confirma o handle raiz
  encerrado, encontra processo ainda ativo no job original e prova que wait não
  retornou. Liberação pública da fixture permite saída natural, sem kill.
- Continuação nativa de dois Go fixtures com store pessoal **sintético explícito**:
  mesmo store/lock retido, consulta ao job vivo, transferência única e fechamento
  final. Não é admissão BA/SYSTEM nem bypass da assinatura.
- Testes de cópia/limite32, recusa de booleano/journal/root-exit, perda de query,
  close incerto e não repetição de gravação de resultado falha.
- Entrada/inspector/publisher, sete testes Python, vet/sintaxe/diff, suites
  portáteis em Linux não root/read-only/network-none/sem caps.
- Dois candidatos GUI nativos recompilados com host WPF embutido; só consulta
  estática executada, não entrada padrão, WPF, MSI, SCM, ERP ou central.

`red-scope-close-01` conserva a regressão vermelha. `stage-01`, `stage-02` e
`validated-01/02` são marcos verdes anteriores, não homologação privilegiada. O pin
continua vazio e os gates de editor intactos. Não houve UAC, troca de confiança,
novo pareamento, limpeza antecipada, acesso ao arquivo aposentado ou substituição
da prévia aprovada em Downloads.
