# Windows — preparar conta do serviço e captura-piloto

## Escopo desta preparação

Roteiro de admissão, **não autorização de execução**. Não contém lançador nem
comando para iniciar o serviço, reabrir ERP, armar ciclo ou capturar. Suítes de
testes continuam adiadas. Não instala, configura, renova convite ou repareia.

A referência de entrada é o primeiro pareamento original confirmado localmente e
na central, documentado em [renovação/pareamento](../implementation/device-pairing-renewal.md).
O snapshot privado registra Windows 0.1.6, `paired`, serviço Manual/Parado, janela
central desabilitada e ausência de sessões, observações e bruto. São observações
daquela execução, não consultas atuais nem aceite da conta virtual.

Preservar `C:\ProgramData\CRMF`, chave/ciphertext, configuração, SQLite, leases,
spool, credenciais, journals e trabalho não commitado. Referências privadas ficam
em `.tools/service-account-pilot-preparation-v1/checkpoint.json`; não publicar
UUIDs reais, endpoint/conta ERP, manifests ou resultados de negócio neste roteiro.

## Etapas e autorizações independentes

| Gate | Preparação/efeito futuro | Autoridade necessária | Não comprova |
| --- | --- | --- | --- |
| A — inventário passivo | SCM, integridade, ACLs e inventário sem executar agente | Consulta local delimitada; elevação manual normal se necessária | DPAPI/acesso efetivo sob conta virtual |
| B — conta virtual | Um início/parada delimitado do serviço original, sem plano/fila/ERP | Autorização específica de início, parada, sessão/presença e logs | Acesso ERP, captura, isolamento adversarial ou distribuição assinada |
| C — fonte e relógio | Acesso RO à origem original e sondagem explícita, sem linhas comerciais | Autorização própria para conta/ponte/probe e fechamento | Conteúdo/completude de um dia ou permissão para capturar |
| D — admissão do dia | Dia/trilha/conector, capacidade, ausência de sobreposição e janela central | Autorização do recorte e das leituras prévias; publicação central se necessária | Execução local ou aceite financeiro |
| E — captura única | Armar plano uma vez; capturar/enviar/processar sob identidade admitida | Autorização explícita de escrita local, captura, transmissão, processamento e mecanismo de execução | Scheduler contínuo, cobertura ou descarte do bruto |

Concluir um gate **não inicia** o seguinte. Nesta preparação nenhum gate
operacional foi executado. Parar em divergência, acesso negado ou incerteza;
consultar a tentativa original, nunca repetir uma escrita para obter sucesso.

## A. Admissão passiva antes da conta virtual

Preparar relatório novo, privado e exclusivo, sem reutilizar helpers consumidos:

- SCM do serviço exato `CRMFAgent`: Manual/Parado, PID zero, conta
  `NT SERVICE\CRMFAgent`, ImagePath e argumentos exatos da versão admitida.
  Consultar também política de recuperação para excluir reinício automático;
  não alterá-la silenciosamente se divergir do ensaio pretendido.
- Agente **e updater**: versão por metadata e SHA-256 dos artefatos admitidos.
  Não executar binários só para descobrir sua versão; não substituir bytes.
- Comparar inventário completo de nomes/tamanhos/hashes e owner/DACL com o
  manifesto **pós-pareamento**, incluindo `state.db` já vinculado. O manifesto
  anterior ao pareamento não é mais a baseline integral correta.
- Conferir filesystem local/ancestrais/reparse points e resolução do SID da conta.
  Não corrigir ACL, dono, herança, política de execução ou confiança para passar.
- Confirmar ausência de `cycle` e de lotes/transferências preparados ou incertos.
  Inventário de nomes sozinho não prova fila lógica vazia: se não for possível
  conferir pelo manifesto completo admitido, exigir consulta específica revisada.
  Não abrir SQLite com modo que crie/repare arquivos nem chamar fila/ciclo.
- Inventariar o sidecar `C:\ProgramData\CRMF.logs`, se existir, e conferir seu
  pai/ACL. Ausência não autoriza criá-lo nesta etapa.
- Obter confirmação atual delimitada de janela central desabilitada, identidade
  original ativa/pareada e contagens base; separar leitura administrativa de
  chamadas autenticadas de máquina, que podem criar sessões/orçamentos.
- Confirmar fechamento da fonte: leitor original bloqueado, sem sessões, ponte
  fechada, sem iniciar/reiniciar a cópia. Prova antiga não substitui estado atual;
  se a consulta de metadata não estiver autorizada/disponível, manter o gate aberto.

Apenas ler SCM/DACL ou executar como administrador não valida a conta virtual.
`agent-status` tampouco é inspeção puramente de arquivos: `managed.Open` adquire
leases, abre SQLite/spool em modo RW e dessela os segredos originais. Não incluí-lo
em um coletor chamado “passivo”. Nunca imprimir plaintext ou copiar o estado para
outro usuário para tentar provar DPAPI.

## B. Ensaio futuro limitado da conta virtual — bloqueado

O CLI instalado não oferece um probe offline específico de conta virtual.
O handler SCM normal abre o estado/DPAPI, cria/abre logs, autentica, lê configuração
e envia heartbeat **antes de anunciar Running**. Portanto, iniciar “só para testar
permissão” também autoriza efeitos de presença na central; não é leitura local.

**Há um passe de fila imediato após o heartbeat inicial**, além dos ticks
posteriores. Janela desabilitada não é garantia suficiente: fila preparada pode
ser transmitida, e um plano armado pode iniciar o caminho do ciclo/relógio. Por
isso B exige spool comprovadamente vazio, nenhum `cycle`, nenhuma operação
concorrente e fonte fechada, sem mudar ImagePath/conta ou usar update-trial.

Antes de entregar qualquer helper de B, admitir explicitamente:

1. Baseline A atual, hashes, identidade e escopo exatos; confirmação humana
   padrão Não; intenção exclusiva durável antes do início, sem retry de Start.
2. Prazo máximo e critério de parada do ensaio, acompanhamento externo ao
   processo e autorização de Stop normal/quiescência. Não escolher duração em
   execução, esperar indefinidamente ou usar kill/reboot como compensação.
3. Efeitos permitidos: sessão/desafio, configuração, observações/telemetria
   mínima e sidecar de logs. Baseline zero dessas contagens deixa de ser exigível
   após B; comparar deltas compatíveis, não prometer exatamente um heartbeat.
4. Evidência de PID/binário/token do processo real, com SID usuário/grupos da
   conta virtual; SCM `StartName` sozinho é apenas configuração. Se não houver
   acesso à prova de token, não declarar aceite efetivo por suposição.
5. Evidência correlacionada de abertura do estado original, heartbeat confirmado,
   Running e Stop/fechamento positivo; timestamps UTC servem para correlação,
   nunca para escolher data de negócio.
6. Comparação completa depois da quiescência: estado protegido e ACLs preservados,
   sem plano/lote/transferência/bruto novo; logs somente no sidecar admitido;
   serviço novamente Manual/Parado/PID zero; fonte ainda fechada.

Sucesso prova o caminho positivo de DPAPI/ACL/estado sob aquele token e artefato,
não todos os acessos negativos/ataques. Falha não autoriza LocalSystem, outra conta,
ACL ampliada, chave nova, repair, init, pareamento ou repetição automática. Início
incerto exige observação do SCM/processo e ação de parada já admitida, sem novo Start.
Se B não puder ser autorizado, conservar o bloqueio; um probe dedicado exigiria
implementação/release/admissão próprias, não troca silenciosa do agente instalado.

## C. Origem e relógio — sem reabertura nesta preparação

Usar somente conta, senha protegida e endpoint do perfil original imutável.
Não reutilizar leitor aposentado, resetar senha nem mudar porta no JSON. Reabertura
da ponte/leitor precisa execução nova, escopo e fechamento próprios; não repetir
helpers de configuração/diagnóstico já consumidos. A incerteza histórica de DDL
exige consulta positiva, não repetir unlock/lock até o retorno parecer correto.

Após autorização, o [source-clock](../implementation/agent-source-clock.md) faz
prova nova da identidade na central e consulta NOW/UTC_TIMESTAMP da mesma instrução
sob RO/RR, zero linhas comerciais e rollback positivo. Exige coerência com
`America/Sao_Paulo` pinada. Não usar relógio Windows, data de recebimento ou último
movimento como substituto. A observação não é snapshot nem autorização de captura;
o ciclo realiza outra sondagem ao executar. Não modificar clocks/timezone globais.

Fonte restaurada histórica pode passar no relógio e não ter movimentos atuais.
Disponibilidade, população do dia e limite do recorte exigem evidência autorizada
própria; consultar artefatos locais conforme [docs/data](../data/README.md).
Nenhum dia real foi escolhido aqui.

## D. Admissão da captura-piloto — formulário ainda pendente

Preencher em evidência privada, sem transformar placeholders em configuração viva:

- instalação/dispositivo/rede/loja originais e `source_store` imutável;
- fonte exata, autorização de acesso, custodiante e procedimento de fechamento;
- **um dia civil** explícito, trilha `cold` ou `hot`, conector
  `linxbig-sold-map-v1`, justificativa e evidências de relógio/dados;
- orçamento: até **1000 linhas raw e 4 MiB**, tempo e espaço disponíveis. Não
  truncar, filtrar artificialmente ou paginar para contornar limite do dia;
- ausência de fatos/agregados/cobertura/lotes importados no tenant para loja/dia,
  inclusive o lote assistido anterior; ausência de reserva/envio incerto no
  registry raw. Não reusar dia ocupado para provar automação;
- mecanismo escolhido (SCM ou CLI), limites de duração/parada e efeitos de
  importação/leitura humana. CLI sob administrador não aceita captura sob conta virtual;
- janela central canônica e restrita à mesma identidade/dia/trilha, plano de
  ativação **e desativação**, publicação estritamente delimitada e confirmação
  independente; não selecionar código/segredo ou alterar identidade;
- critério financeiro e responsável pela conferência agregada autorizada, sem
  dados de cliente final, CMV/metas/autoria inventados ou carga em outra loja.

A política básica usa hot=hoje/cold=ontem da central, mas a **janela explícita
pinada substitui o dia** no runtime atual. Um dia histórico precisa dessa
admissão e autorização específicas; não é licença geral de lookback. O ciclo
recusa dia posterior à data local observada na fonte. Não mudar clocks nem
reclassificar o recorte para esconder uma incompatibilidade.

`DEVICE_CAPTURE_WINDOW_FILE` é lido na construção do pipeline e mantido em memória
(`cmd/server/device_pipeline.go`, `rawreceive.WithWindow`). Não há reload por
edição/remoção do arquivo: ativação/desativação efetivas exigem plano próprio de
aplicação ao processo de dispositivos e verificação independente. Não reiniciar
containers, publicar janela ou prometer expiração automática nesta preparação.

A verificação de dia desocupado não é reserva exclusiva da janela. Não permitir
outro extrator/importação concorrente durante o ensaio; revalidar imediatamente
antes, sem alegar que uma consulta anterior removeu a corrida.

## E. Ordem futura e critérios de parada

Depois de B–D aceitos e das autorizações específicas:

1. Revalidar baseline local/central, fonte/relógio, dia e orçamento. Serviço parado,
   sem fila/ciclo concorrentes. Admitir ativação/desativação da janela central.
2. Armar **uma vez** o plano local para o recorte exato. `ArmCycle` escreve estado
   durável e não tem reset/rearm/substituição; não executá-lo antecipadamente.
3. Executar somente pelo mecanismo autorizado. `CycleOnce` registra a intenção
   de captura **antes de sondar relógio/ERP**. Uma falha nesse preflight já pode
   consumir a intenção; não usar o ciclo como teste de conectividade.
4. Conferir separadamente selagem local → reserva/upload/recibo raw → processamento
   confirmado → leitura nas telas existentes → reconciliação numérica autorizada.
   Preservar IDs, hashes e bytes. `raw_only` não é `processed`; nenhum dos dois
   significa cobertura ou aceite financeiro.
5. Parar/quiescer conforme admissão, desabilitar efetivamente a janela central,
   fechar ponte/bloquear leitor original com confirmação positiva, conferir
   sessões e SCM Manual/Parado. Preservar lotes/journals e registrar os deltas
   intencionais de spool/ciclo/bancos; nesta etapa não esperar manifest idêntico.

Intenção sem resultado, resposta perdida, fechamento incerto ou divergência:
parar e conservar. Não rearmar, reextrair, repetir POST/PUT/processamento, apagar
intent, trocar UUID ou promover “não encontrado” a prova de ausência. Consulta de
processamento é operação separada e não reescreve um resultado local incerto.
Nenhum recibo autoriza exclusão. Este ensaio não habilita coleta contínua nem
encerra itens de segurança, E2E financeiro ou recuperação coordenada pendentes.

## Referências de código para a admissão

- `cmd/agent/managed.go`, `internal/agent/managed/state.go`: CLI/Open e custódia.
- `internal/agent/custody/native_windows.go`, `privatefs/private_windows.go`: DPAPI/ACL.
- `cmd/agent/service_windows.go`, `service_cycles.go`: startup, presença e fila imediata.
- `internal/agent/runlog/log.go`: sidecar, retenção e vocabulário fixo.
- `internal/agent/managed/cycle.go`, `work.go`: intenção, autorização e não replay.
- `internal/server/rawreceive/window.go`, `service.go`: janela e política.
- `internal/server/salesingest/received.go`, `store.go`: sobreposição e importação.

Inspeção de fonte e documentação não substitui validação do artefato instalado.
