# Atualização assistida — journal, SCM e saúde local

Incremento **local/experimental** do item7, ainda aberto. Não é OTA completa
ativada, instalador homologado ou distribuição aprovada. Nenhuma
instalação/serviço real é alterada pelos testes. A CLI agora integra operações
assistidas sobre o journal original; há handler SCM LocalSystem para executar
planos previamente preparados, ainda sem registro/aceite instalado.

## Implementado em `internal/agent/update`

- Journal próprio, separado de `state.db`/spool do agente. Criação somente em
  diretório **novo**; abertura não substitui banco, lease ou marcador ausentes.
- NTFS local fixo, sem reparse/UNC/ADS e sem ancestral substituível por terceiros.
  Propriedade/DACL na criação, sem acesso concedido à conta `CRMFAgent`. Não usar
  diretório do agente como pai do journal privilegiado. Código pode ter leitura
  pública, mas nenhuma autoridade de append, escrita ou substituição por terceiros.
- Lease nativo exclusivo, SQLite FULL/DELETE, um escritor, quick_check na abertura,
  intenção e evento na mesma transação. Erro de commit impede continuação no handle.
- `Prepare`: verifica controlador/vínculo, imagem atual, candidata e compatibilidade;
  persiste UUID original do plano, nonces distintos de ida/rollback e as imagens.
  Nenhuma escrita SCM precede essa intenção.
- `Apply`: parada → seleção → início → confirmação. Antes de cada escrita há estado
  `*_attempted` durável; depois exige observação positiva da seleção/estado exatos.
- `Rollback`: explícito, conserva a imagem anterior e usa **novo nonce de saúde**.
  Não troca, apaga, migra ou restaura dados/credenciais do agente para fazer uma
  versão antiga abrir. Schema futuro/incompatível é recusa, não downgrade.
- `Reconcile`: somente leituras SCM. Confirma efeito exato de uma tentativa, nunca
  repete Stop/Select/Start. Falha antes do efeito também conserva a intenção;
  observar o estado antigo não autoriza refazer a escrita. Não há reset/adoção.
- Fence local numérico: versão candidata deve superar o maior alvo já preparado,
  inclusive após rollback. Mesma versão com outro hash não contorna o fence.
  Histórico retido, limite permanente de32 planos, sem expiração/coleta automática.
  Isso não resiste à restauração maliciosa do journal/máquina inteira por administrador.

## Admissão e adaptador Windows

`Admit` exige arquivos **já presentes e protegidos**, hash/tamanho, arquitetura PE real, assinatura
Ed25519 e Authenticode. É uma etapa distinta do staging/download descritos abaixo.
A raiz Ed25519 vem do chamador confiável, nunca do manifesto. A CLI usa somente
a raiz embutida no build; não há flag/variável que substitua essa raiz. Build
`dev` sem raiz recusa inicialização/aplicação/serviço.

Manifesto de admissão v1 continua aceito por `verify-release`, **somente verificação**.
Aplicação exige v2 com campos exatos adicionais `maximum_spool_schema:3` e
`managed_state_schema:1`, além de `minimum_spool_schema:3`. Domínio de assinatura
`CRMF/release-admission/v2\0`, seguido, em linhas, de schema, componente, versão,
arquitetura, tamanho, SHA256, mínimo spool, máximo spool e managed schema. O máximo
é compromisso do release de não criar schema que impeça rollback compatível.
Assinatura v1 não pode ser reaproveitada como v2; campos desconhecidos continuam
recusados. Nenhum desses manifestos aprova o wire Parquet.

`WindowsController` opera somente o `CRMFAgent` preexistente, dedicado, sob
`NT SERVICE\CRMFAgent`, sem dependências e com caminho/argumentos reconhecidos.
Não cria/apaga/adota serviço nem altera conta, startup ou recovery actions. Só
seleciona imagens admitidas pela mesma raiz. O coordenador `Runtime` fixa a
instalação, baseline, raiz de código, imagens publicadas e journal originais.
A observação inicial pode conhecer só a baseline; preparar uma troca exige
candidata distinta admitida/publicada e versão superior ao fence.

Compara seleção antes de cada ação, para em até60s pelo laço de observação e
espera início em até60s; chamadas nativas SCM/WinVerifyTrust em si não são
necessariamente interrompíveis pelo contexto Go. Não prometer hard deadline.
Não há CAS atômico entre SQLite e SCM; administradores externos continuam parte
da base de confiança. Recuperação usa observação explícita, não essa suposição.

## Prova local de saúde, não heartbeat remoto

Somente no SCM: `agent service --state <pasta> --update-trial <UUID>`.
O nonce não é segredo. Exige instalação pareada e versão de build semver; `dev`
não produz prova. O agente usa a senha original DPAPI somente em sua memória,
executa diagnóstico RO limitado de metadados do ERP, incluindo rollback confirmado,
e **só então** grava a tabela aditiva `startup_health` antes de anunciar Running.
O modo comum sem trial continua somente a fila preparada, sem novo diagnóstico.

A confirmação exige instalação, versão, trial, PID e horário nativo de criação
do processo Windows. Updater lê `state.db` **mode=ro**, sem lease do agente,
sem abrir `secrets.bin` e sem persistir token/senha. PID reciclado ou registro antigo
não basta. SCM deve continuar Running com a seleção e PID correspondentes.
O adaptador pode observar essa prova por até5min; ausência não vira sucesso.

`CheckUpdateCompatibility` inspeciona configuração/bancos existentes em modo RO:
managed1 e spool1–3, loja/formato originais. É repetido após parada limpa antes da
troca. Schema4 permanece4 e recusa rollback; não há reparo, migração ou exclusão.
Saúde local não prova autenticação remota, cobertura ERP ou aprovação financeira.

## Evidência e limites

- Windows amd64 repetido3vezes e386: DPAPI real, SQLite/lease/arquivos reais.
- Falhas antes/depois de Stop/Select/Start, inclusive rollback; sem repetição,
  reconciliação positiva, fence após rollback, exclusividade e quota permanente.
- Subprocesso termina sem Close com intenção pendente; reabertura conserva UUIDs.
  Não é prova de queda de energia ou durabilidade do armazenamento do host.
- Saúde testada com diagnóstico sintético; schemas/custódia/process identity reais.
- ACLs alteradas somente em diretórios/arquivos sintéticos novos; nenhuma ACL de
  TEMP/perfil, conta de serviço, certificado ou instalação existente foi alterada.
- Adaptador SCM compilado, **não executado contra serviço real**. Testes do fluxo
  substituem SCM; não provam MSI, conta virtual, lifecycle ou rollback instalados.

Faltam integrar descoberta autenticada da versão-alvo e sessão do dispositivo ao
serviço/download, relato ao servidor, watchdog, atualização do próprio updater,
retenção/limpeza aprovadas, instalação/bootstrap coordenados e validação em Windows
descartável autorizado. O handler SCM aplica/retorna planos já preparados; não é
OTA operacional completa. O agente comum ainda é somente fila preparada, sem
agendador completo ou telemetria completa.
O [canal observacional v1](agent-observation-channel.md) já tem CLI assistida e
configuração/clock PostgreSQL/heartbeat mínimo integrados ao handler SCM com
sessão compartilhada, não relógio MariaDB ou scheduler de extração integrado. Os
[logs JSONL rotacionados](agent-operational-logs.md) já estão integrados aos dois
handlers, sem entrar nos inventários v1 ou autorizar/repetir efeitos.
Assinatura aprovada é gate de distribuição, não de programação independente.

## Staging protegido e download

`CreateStager`/`OpenStager` fixam raízes separadas de metadados e código, binding,
raiz Ed25519 e arquitetura. Estado `receiving → sealed → publish_attempted →
published`, com UUID/reserva antes de ler o corpo. Limites permanentes:16 versões,
512MiB anunciados e192MiB por artefato. Falhas/incompletos consomem a reserva;
sem reaproveitar versão/ID, reabrir corpo, remover ou adotar arquivos órfãos.

O descritor v2 é autenticado antes de consumir payload. Arquivos permanecem
privados até publicação explícita, após assinatura/hash/tamanho/PE/Authenticode.
A publicação só amplia leitura/execução dos binários não secretos. Interrupção
mantém a intenção; `ConfirmPublished` só confirma publicação totalmente positiva,
sem reaplicar ACLs. Journal/configuração nunca recebem leitura pública.

`deviceclient.DownloadClient` é capacidade HTTPS GET separada das de identidade
ou upload. Origem/trust fixos, TLS1.3/HTTP1, sem proxy, cookies, redirects,
compressão, keepalive ou retry. Só paths relativos canônicos, sem query/fragmento;
não aceita URLs de outra origem ou SAS arbitrário. Bearer somente em memória.
Timeout máximo2min cobre I/O de headers/corpo; chamadas nativas de trust no
consumidor não ganham garantia de interrupção por esse timeout.

`Stager.Download` confere descritor/versão/quota antes de pedir o artefato.
Exige Content-Length exato e tipo octet-stream; EOF, truncamento, sufixo,
trailers, cancelamento e falhas do consumidor não viram sucesso. Bytes parciais
permanecem privados em `receiving`. Download não publica nem aplica o binário.
Ainda NÃO é descoberta da versão-alvo, obtenção/renovação de sessão ou transporte
instalado em produção; o chamador confiável deve usar origem/sessão originais.

## Coordenador original e CLI assistida

`Runtime` vincula perfil privado `runtime.json`, baseline já assinada/instalada,
instalação original, raiz Ed25519 embutida e subdiretórios `journal`/`staging`.
Sua raiz é determinística: diretório irmão do estado do agente chamado
`updater-<installation_id>`. Sem abrir outro journal para contornar o fence.
Arquivos ausentes/corrupção/orfandade/raiz ou chave diferente recusam abertura;
nenhuma identidade, senha ou spool do agente é criada/migrada.

Perfil de inicialização contém, nesta ordem, somente `agent_state`,
`installation_id`, `baseline_executable`, `baseline_manifest`, `code_root`.
Paths absolutos/canônicos; UUID original canônico. JSON permite whitespace,
mas recusa campos extras/duplicados/null/aliases e ordem não canônica. Raiz de
código nova, separada do estado do agente e dos metadados privilegiados.
A baseline e o serviço existente precisam corresponder e estar Running antes
de criar o runtime. Falha parcial conserva diretórios, sem adoção/reinit.

Comandos disponíveis (PowerShell nativo, apenas instalação/laboratório autorizado):

```text
updater init --state <raiz-deterministica-nova> --profile <perfil-nao-secreto.json>
updater status --state <raiz-original>
updater stage-release --state <raiz-original> --manifest <release.json> --artifact <agent.exe>
updater publish-release --state <raiz-original> --id <uuid-staging>
updater confirm-published --state <raiz-original> --id <uuid-staging>
updater prepare --state <raiz-original> --id <uuid-publicado>
updater apply --state <raiz-original>
updater rollback --state <raiz-original>
updater reconcile --state <raiz-original>
```

`stage-release` lê artefato local; o download autenticado ainda é API de biblioteca,
não flag de token. Versão mínima vem do high-water original, não de `--current`.
Sem `--password`, `--token`, `--pairing-code`, `--public-key`, `--insecure` ou
`--retry`. Saída de confirmação é retida até fechamento confirmado dos journals.
Não executar estes comandos na máquina de trabalho para simular um aceite instalado.

## Handler SCM do updater

`updater service --state <raiz-original>` exige SCM real e LocalSystem. Abre o
runtime original, adquire os leases e executa somente planos preparados **antes**
de iniciar o serviço; outro CLI não edita os journals enquanto ele os detém.
Sem listener, instalação/registro automático, polling de target inexistente ou
novo pareamento. Stop/Shutdown cancela, espera quiescência e só então fecha.

Etapas `*_attempted` param com erro: o serviço nunca reexecuta efeito incerto.
Somente falha positiva de saúde (`ErrHealth`, não cancelamento/SCM incerto)
autoriza rollback pelo journal original. Etapas de rollback já reconhecidas
podem continuar; tentativa incerta requer reconciliação explícita. Não há
loop de reinício/reparo, alteração de startup/recovery ou coleta de versões.

Testes de download usam TLS real e arquivos/ACLs/SQLite reais; fixtures positivas
substituem **apenas** a confiança Authenticode nativa. Testes do coordenador e
handler substituem efeitos SCM; não comprovam serviço instalado ou assinatura
real de release. `bash tests/integration/agent-portable.sh` recompila e executa
as suítes portáveis em container sem rede/volumes persistentes, com perfil SQL
somente leitura. A nova CLI e handler passaram testes nativos amd64/386,
lint Windows/Linux; validação do serviço instalado permanece pendente.
