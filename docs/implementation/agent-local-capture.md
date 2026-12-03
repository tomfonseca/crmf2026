# Agente — captura bruta local limitada (item 7 parcial)

Implementado: `agent capture-local`, `internal/agent/source.CaptureLocal` e
`internal/agent/spool`. Incremento **local experimental**, sem serviço, pareamento,
credencial persistente, envio, admissão ou carga. Não habilita coleta de produção.
O comando `diagnose` continua estritamente metadata-only.

## Uso assistido

Somente com fixture ou cópia/origem e dia expressamente autorizados, endpoint TCP
loopback já disponível e conta independente com SELECT exclusivamente em
`gerente.movment`. Não provisiona/desbloqueia/adota contas, expõe porta do ERP,
reinicia banco nem escolhe a origem automaticamente. A restauração socket-only
não se torna acessível ao Windows por existir este comando.

No PowerShell nativo, com a mesma [configuração não secreta](agent-source-diagnostic.md):

```powershell
.\bin\windows-amd64\agent.exe capture-local --config .\source-diagnostic.json --day 2026-04-01 --spool-new "$env:LOCALAPPDATA\crmf-local-capture-20260401-01"
```

A pasta deve ser **nova**, sob pai existente/confiável; não usar pasta do ERP,
backup, instalação, custódia ou outro spool. O programa recusa diretório existente
sem alterar suas permissões. Senha apenas no terminal, sem eco; não existe flag,
DSN, arquivo ou variável de ambiente para ela. Buffer de entrada é limpo; cópias
internas do driver/Go não têm garantia de apagamento seguro.

Saída positiva: recibo JSON com `local_id`, `local_sequence`, `raw_rows`,
`size_bytes`, `sha256`, `local_format` e **`local_only: true`**. Não é anúncio da
API, identidade de device, sequência de geração de produção, cobertura ou venda
zero conhecida. Falha/saída incerta: preservar pasta e origem, sem repetir a
captura automaticamente. Use a inspeção/abandono explícitos abaixo; nenhum deles
retoma páginas ou promove um arquivo parcial.

## Inspeção e abandono assistidos

Sem configuração/senha/acesso ao MariaDB e sem envio:

```powershell
.\bin\windows-amd64\agent.exe spool-inspect --spool "$env:LOCALAPPDATA\crmf-local-capture-20260401-01" --source-store 4
```

A saída contém apenas IDs, sequência/dia/estado locais, presença/tamanho/hash do
arquivo e recibo validado se `ready`. Incompleto não recebe contagem de linhas:
arquivo ausente não é arquivo vazio nem venda zero. Footer válido não autoriza
promoção. Corrupção de pronto, órfão ou estado desconhecido faz a operação falhar,
sem resultado parcial apresentado como íntegro. Exige lease exclusivo e nenhum
writer ativo. Fechar o Store drena/fecha o writer antes de liberar o lease;
erro de flush/fechamento mantém o lease até saída do processo. Não apagar
`lease.lock` para forçar acesso. Abrir SQLite pode fazer recuperação normal de journal, mas
inspecionar não migra schema nem muda o estado da aplicação.

Para retirar **um** `reading` da fila ativa sem apagar bytes, copiar seu
`local_id` e `abandon_inspection_sha256` da inspeção:

```powershell
.\bin\windows-amd64\agent.exe spool-abandon --spool "$env:LOCALAPPDATA\crmf-local-capture-20260401-01" --source-store 4 --local-id <ID> --inspection-sha256 <DIGEST> --confirm-preserve
```

Recusa alvo pronto/já abandonado, ID/digest errado, captura ativa ou observação
que mudou desde a inspeção. Arquivo inicialmente ausente pode ser registrado
como ausente; não é recuperado ou tratado como zero linhas. Preserva todos os
arquivos/IDs/seq e registra o digest observado como auditoria. A inspeção passa
a expor `abandoned`; bytes preservados alterados depois bloqueiam reabertura.

A primeira alteração explícita migra SQLite v1→v2 por coluna adicional e ajuste
do índice de captura ativa, **na mesma transação** do abandono. Não reconstrói
tabela, não apaga registros nem reinicia AUTOINCREMENT. O campo legado `state`
continua `reading`; `abandonment` não vazio torna o estado lógico `abandoned`.
Formato/marcador de diretório continuam v1; binário antigo recusa SQLite v2.
Erro de escrita/commit deixa o handle incerto: fechar e reinspecionar, não repetir
alteração por suposição. Se a saída do comando se perdeu, a nova inspeção mostra
o estado/digest persistido, sem confirmar sucesso apenas por repetir a requisição.

Depois de confirmação positiva, uma **nova captura**, com nova transação/ID/seq,
pode usar a pasta verificada, sem qualquer cursor antigo:

```powershell
.\bin\windows-amd64\agent.exe capture-local --config .\source-diagnostic.json --day 2026-04-01 --spool-existing "$env:LOCALAPPDATA\crmf-local-capture-20260401-01"
```

`--spool-new` e `--spool-existing` são mutuamente exclusivos. Abandonados continuam
consumindo quota, não são enviados nem removidos. Inspeção/digest não cercam cópia
ou rollback do spool inteiro, não autenticam operador/device no servidor e não
implementam ordenação de produção. Permissões da conta/SO e pai confiável seguem
premissas; não substituir recuperação por apagar SQLite ou criar outra época.

## Fonte e limites

- Uma loja e um dia civil de `America/Sao_Paulo`, limites semiabertos resolvidos
  por `storetime`, sem substituir DATETIME local por UTC.
- Mesmo preflight restrito do diagnóstico: MariaDB10.4, usuário efetivo/roles/
  grants, 12 colunas, PK, índice e InnoDB. Uma conexão/transação RO/RR dedicada;
  timeout cooperativo de20s e5s por statement. I/O do SO/fsync não é preemptivo.
- Projeção fixa de12 colunas, sem cliente final, sem SQL fornecido por payload,
  sem filtro de operação/flags, transformação financeira ou cálculo de indicador.
- Keyset `(data_hora,movment_id)`, páginas até200, até1000 linhas conservadas.
  Exatas1000 exigem consulta extra LIMIT1 para provar EOF: máximo1001 linhas de
  negócio lidas. Havendo a1001ª, falha incompleta, nunca truncamento bem-sucedido.
- Cursor é apenas memória da mesma transação; não há entrada de cursor nem
  checkpoint de página retomável. Validar ordem/loja/janela **depois** de conservar
  a página permite preservar chaves/estados inválidos dentro dos tetos.
- Reconfere colunas/PK/índice/engine sob MDL da leitura, exige EOF e ROLLBACK
  confirmado antes de publicar recibo. Erro tardio, drift, duplicata, cancelamento,
  perda de sessão ou fechamento incerto retornam erro e recibo zero.

Estados fora do mapper vendido são conservados como bruto, não filtrados nem
aprovados. `ready` abaixo só confirma conservação local; o mapper futuro continua
responsável por erro/pendência desses estados, não por fabricar lote completo.
Uma página em erro/sonda excedente pode não ser conservada; não alegar captura
integral em falhas. A origem não é modificada.

## Parquet local e SQLite

Formato **`linxbig-raw-text-local/v1`**, zstd:12 campos opcionais de texto UTF8 com
nomes da projeção SQL, incluindo `E_S`; NULL permanece NULL e decimal permanece
texto retornado pelo driver, nunca float. Até128 bytes por célula. Não é o perfil
Parquet tipado de laboratório, aprovação de wire, schema financeiro ou mapper.
Não alterar `parquet_wire_approved: false` nem enviar este formato à ingestão.

- SQLite `modernc.org/sqlite`, `synchronous=FULL`, journal DELETE, conexão única;
  lease com marcador versionado e lock nativo exclusivo impede adoção de diretório
  estranho e abertura concorrente. Reabrir não converte journal de outro modo.
- Aloca ID aleatório e sequência local AUTOINCREMENT antes de acessar a origem.
  Estados `reading`/`ready`, mais abandono explícito auditado; um `reading` não
  abandonado bloqueia outra alocação, inclusive depois de reiniciar. Não há reset, exclusão, promoção de órfão ou resume automáticos.
- Arquivo com nome exclusivo/imutável por ID; flush+fsync por página; fecha
  footer, fsync e fecha arquivo antes de verificar hash/schema/contagem e fazer o
  commit `ready`. **Não há alegação de transação atômica arquivo + SQLite.**
- Teto4MiB/arquivo,128 lotes e64MiB por diretório, com reserva antes de alocar.
  Não é quota global de dispositivo/serviço; criar outras pastas não produz uma
  nova época autorizada ou sequência comparável de produção.
- Reabertura/alocação verifica inventário, arquivos referenciados/hashes e recusa
  órfãos/estado ausente. `ReadReady` relê bytes limitados, hash, schema e linhas;
  só então devolve payload próprio. Arquivo ausente/alterado é erro, não reparo.
- Windows: diretório criado já com DACL protegida para usuário atual, SYSTEM e
  Administradores; verifica owner/ACEs dos objetos. FS sem ACL efetiva não serve
  (não usar exFAT). Unix: owner efetivo e modo privado. Não relaxa ACL existente.
  O pai confiável e a integridade da conta/SO continuam premissas.

Os testes encerram processos de verdade durante escrita, depois do fsync do
arquivo e depois do commit SQLite: arquivo com footer mas sem recibo não é
adotado; recibo confirmado pode ser reinspecionado com os mesmos bytes. Isso
**não prova** tolerância a perda elétrica, corrupção física, rollback coordenado
ou confiabilidade do SSD USB. FULL/fsync não substituem armazenamento confiável,
backup externo e restauração demonstrada.

## Validação e próximos incrementos

Testes sintéticos:0/201/1000 linhas, sonda excedente, NULL/decimais/estados fora do
vendido, uma única transação, cursor/loja/janela, erro tardio, drift e rollback
incerto; persistência, concorrência, corrupção e crash/reabertura do spool.
A fixture TCP opt-in do diagnóstico agora exercita também201 linhas em uma
MariaDB própria/tmpfs, nunca ERP real. Builds amd64/386 continuam necessários.

Inspeção/abandono e nova captura sem mistura agora estão implementados, incluindo
rollback de migração e reinício após abandono confirmado, sem modificar o bruto.
Faltam custódia DPAPI/ACL das contas de serviço, vínculo/ordenação por device, política
operacional/capacidade/retenção, wire homologado, pareamento, uploader e instalação.
O spool interativo não deve ser adotado como estado de serviço/produção. Depois,
itens8–9 integram recepção/carga e conferência; recuperação coordenada permanece
item10, último. Mapeamento pendente e lookback histórico não foram aprovados.
