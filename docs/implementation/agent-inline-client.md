# E09 — cliente inline e repetição durável

Biblioteca do agente, sem ativação no ciclo, CLI ou serviço. Não altera servidor,
OpenAPI, captura, marca-d'água, plano, MSI ou permissão de apagar dados.

## Uso explícito

1. Conservar um lote selado na fila e construir seu anúncio **v2**.
2. `transfer.PrepareInline(ctx, spool, localID, client, announcement, maxAttempts)`
   fixa origem, dispositivo/tenant/loja, UUID e anúncio antes de qualquer rede.
3. `transfer.SendInline(ctx, spool, localID, client, token)` envia e registra o
   `rawprotocol.Processing` completo. Uma nova chamada após sucesso retorna o
   recibo local sem novo POST; não é uma consulta de atualização de processamento.

O anúncio precisa corresponder ao hash, tamanho, linhas e dia do lote local.
Inline aceita 1 B–256 KiB; não converte lotes grandes nem anúncios v1. A escolha
correta do modo e das marcas do anúncio é responsabilidade do chamador; esta
biblioteca não infere cobertura nem avança marcas de extração.

## Repetição e parada

Somente esta rota usa a garantia idempotente da E08: a mesma chave e o mesmo
anúncio devolvem o mesmo resultado. Os bytes são relidos e seu hash conferido
antes de **cada** tentativa. Resposta perdida não gera nova chave ou captura.
Falha de transporte, HTTP 5xx e 429 permitem repetição; erros de validação do
protocolo, demais 4xx e 409 param. Não há renovação/reenvio automático de POST
em 401. Respostas continuam sujeitas aos guards TLS, origem, tamanho, conteúdo,
identidade e ausência de autorização de exclusão.

O limite padrão é 5 tentativas, configurável de 1 a 20 na preparação. Cada
intenção consome uma tentativa em SQLite **antes** do POST, inclusive quando o
processo cai antes de receber a resposta. Backoff exponencial com jitter entre
50% e 100% do teto da tentativa (1 s inicial, máximo 30 s); vale também na
retomada após reabrir a fila. Cancelamento interrompe a espera/rede sem repor
orçamento. Esgotamento ou erro definitivo deixa `inline_state=inspection`.
Identidade/hash local incertos impedem envio e exigem inspeção, sem reparo.

## Persistência e compatibilidade

A primeira preparação inline faz migração transacional aditiva v1/v2/v3 → v4:
conserva as tabelas/lotes/transferências anteriores e adiciona `inline_transfers`
com orçamento, estado e recibo. Falha na migração reverte tudo e torna o handle
incerto. `Inspect` expõe os registros inline; nenhum token é persistido.
Transferências inline não podem passar por `Send`, `Reconcile`, `Complete` ou
pela máquina de estados legada. Lotes v1 e o envio antigo permanecem válidos;
sem preparação inline não há migração v4. Não fazer downgrade de binário sobre
uma fila que já optou pelo formato v4: leitores antigos recusam versão nova.

`managed.Store.access` mantém token apenas em memória, vinculado à origem e à
identidade protegida. Usa `expires_at` da troca com margem de 10 s; sem expiração
utilizável não mantém cache. HTTP 401 invalida o cache sem repetir a operação.
Mudança de identidade, transição de pareamento e fechamento também invalidam.
O fluxo de observações mantém a renovação por expiração iminente informada pelo
servidor. Protocolo de autenticação sem `expires_at` continua recusado pelo guard
existente; não foi relaxado para admitir respostas incompletas.

## Validação

Fixtures exclusivamente sintéticos em Windows: TLS real, SQLite, ACL e DPAPI;
resposta perdida após commit idempotente; 503/429; 409/422; identidade remota
estranha; adulteração local; limite/backoff; reabertura; migração/rollback e
compatibilidade de lotes antigos; reutilização, expiração e invalidação em 401.
Nenhuma dependência do servidor E08 real ou de ERP.
