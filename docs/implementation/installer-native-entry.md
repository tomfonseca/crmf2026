# Entrada nativa da jornada e recuperação pré-handoff

## Estado

`cmd/setup-journey` liga, em fonte e candidatos internos x64/x86, o bundle do host
WPF à preparação/handoff nativos de `internal/setupstage`. É separado de
`cmd/setup-loader`: o inspector LAB histórico e seu builder continuam intactos.

**Integração de fonte, não setup operacional.** Agora há custódia pré-UAC,
ShellExecuteExW do mesmo arquivo, pares de processo/pipe revalidados e retomada
pela capacidade do guardião original. Faltam qualificação assinada/UAC e aceite
operacionais; perda do guardião continua fail-closed. Não orientar o cliente a
usar CLI, runas ou MSIs avulsos. Pin vazio recusa antes de filesystem/staging/UAC.
TD-WIN-001 adiada não bloqueia fonte e não concede bypass.
Ver [UAC/retomada e pipeline de assinatura](installer-uac-resume.md).

O launcher agora associa a árvore a Job Object atomicamente na criação e espera
raiz **e descendentes** antes de liberar guardas. Há API de continuação viva
`RunContinuable/Next`, com transferência única e nova consulta ao job original;
o Main usa essa capacidade para pausa/falha gráfica reconciliável, sem replay.
Ver [custódia da árvore e limites](installer-process-tree.md).

## Entrada fechada e gráfica

- Nenhum argumento operacional, path, segredo, URL, conta ou seletor de serviço.
- Fonte embutida e pins gerados no build, sem configuração/download adjacente.
- Primeiro tenta recuperar a admissão original. Somente ausência positiva do
  próprio arquivo permanente (`ERROR_FILE_NOT_FOUND` na abertura no-follow, com
  ancestrais pinados) permite preparar uma admissão nova por CreateNew.
- Ausência de admissão não é prova de destino limpo ou escritor quiescente. O
  orquestrador posterior conserva seus inventários/fences próprios; erro de
  acesso, caminho-pai ausente, parse, guarda, fechamento ou versão não vira fresh.
- `Run` é único. Erro com filho ainda ativo observa `Wait` do MESMO original;
  nunca repete Run. Erro inicial não é apagado por saída posterior zero.
- Se wait/close não é confirmável, o main conserva lease/guards em retenção forte
  e não sai, tenta de novo, mata processo ou reinicia. Não usar ausência de PID
  ou exit atual do inspector para liberar nova escrita.
- Builder usa PE `windows_gui` sem CLR/imports estáticos fora de kernel32 e
  manifesto `asInvoker`. No caminho normal, abre o host WPF original. Falhas têm
  aviso Win32 com texto fixo via user32/System32, sem carregar CLR, exibir detalhes
  brutos ou oferecer retry. Fechar um aviso de incerteza não descarta as guardas.

`--inspect-bundle` é somente consulta estática. Não prepara/eleva/inicia WPF ou
prova publisher. A opção interna de sessão UAC carrega só PID+nonce públicos;
sem pares nativos/imagem/arquivo verificados não autoriza nada. Flags --force,
--resume, --elevate e seletores de configuração seguem recusados. Cliente usa a
entrada gráfica normal, sem argumentos.

## Recuperação limitada e efetivamente exclusiva

`setupstage.RecoverPrepared` exige a mesma admissão de editor de `Prepare` antes
até de ler o bundle. Com source/pins originais, confere configuração CLR canônica
273B, admissão permanente canônica exata (sem duplicatas/campos extras), UUID do
stage e fingerprint/tamanhos do MESMO bundle. Não lê arquivos aposentados.

A preparação nova cria `loader-attempt.lock` privado BA/SYSTEM com marker
`CRMF/loader-attempt/v1\n`. A handle é nativamente exclusiva, sem compartilhamento
read/write/delete, retida desde antes de stage-intent até encerramento/fechamento
do original. Recuperação abre a MESMA lock existente, confere descriptor/marker,
mantém ancestrais/arquivos sob guardas e revalida o runtime fechado de oito itens.
Não cria lock faltante, corrige ACL, troca editor, muda bundle ou extrai de novo.

Só recupera se stage-intent e stage-sealed são exatos **e os dois arquivos de
handoff estão positivamente ausentes sob a lock exclusiva**. O detentor anterior
não pode voltar a emitir handoff depois de liberar essa lock/fechar sua lease.
Assim a continuação é da preparação original comprovadamente pré-despacho,
não uma repetição de um efeito incerto. A nova lease continua single-use.

Handoff-intent existente, resultado existente (inclusive zero), qualquer arquivo
parcial/extra/desconhecido, erro de consulta ou stage legado sem a lock recusam.
Não há migração tácita nem fallback para recriar tentativa. A continuação após
perda do guardião/capacidade continua bloqueada. Pausa ou falha da UI agora pode
continuar no guardião original vivo, com prova nativa da árvore e uma ação
explícita autenticada; não por leitura do resultado.

## Correção de fechamento persistente

A regressão `TestCloseFailureDoesNotBecomeSuccessOnSecondClose` falhou antes da
correção: depois de um fechamento com erro, `Lease.Close` retornava nil porque a
flag closed já estava true. Agora closeErr fica persistente; não fecha duas vezes
ou transforma erro em sucesso. O native store libera a lock de atuação por
último e apenas após fechamento limpo das outras guardas. Erro retém lock/recursos
em quarentena; falha de store não libera a admissão de editor.

## Evidências e limites

`.tools/installer-loader-v1/validated-02/receipt.json`:20 verificações exit0.

- Staging em Windows x64/x86:101 casos/subcasos por arquitetura, sem skips.
  Descritores sintéticos, fluxos de recuperação/recusa e primitiva exclusiva em
  arquivo pessoal temporário. O arquivo pessoal continua recusado pela política
  de máquina. Ausência só do leaf é distinguida de ancestrais desconhecidos.
- Testes da entrada/coordenador e do inspector antigo executados em x64/x86.
- Regressão do publisher, testes Python de recibo/conjunto/config/arquitetura,
  vet e sintaxe/diff. Fonte portátil staging/entrada executada em Linux não root,
  read-only, network-none, sem capabilities e apenas binário próprio montado.
- Dois candidatos nativos com bundle real do host interno compilados; PE/GUI,
  configuração/fingerprint e consulta estática conferidos. Não executam entrada
  padrão, UAC, staging privilegiado, WPF, instalação MSI, SCM, ERP ou central.
- `red-close-01` conserva a regressão vermelha; `green-stage-01` e validações
  seguintes conservam o verde. `validated-01` é o marco anterior bem-sucedido,
  antes da apresentação nativa gráfica e regressões finais, não falha descartada.

Não há publisher positivo, distribuição assinada, aceite de custódia pré-UAC/CLR,
process tree após crash, conta real, diagnóstico ERP ou conclusão local/central.
Os candidatos permanecem privados; prévia de Downloads e arquivo aposentado
intocados. Autorização de limpeza entre testes não é executada antes do próximo
teste estar pronto nem autoriza destruir evidências/dados de negócio.
