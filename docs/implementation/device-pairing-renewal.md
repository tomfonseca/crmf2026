# Renovação de código da mesma reserva

[ADR0040](../adr/0040-renew-invitation-without-replacing-device.md).

## Estado da entrega

API **0.1.7** e assets QG **0.1.6** publicados, com leitura independente de imagens,
readiness e bytes servidos por HTTPS. A API0.1.7 é uma correção isolada do registro
de segurança da rota de renovação; não substitui o QG, Windows ou dispositivos. Nenhum código foi emitido por essa publicação.
Não houve migração: control33/tenant3 preservados; o vínculo de convite da reserva
pendente já era atualizável na migration32, separado da identidade e da filial
imutáveis. O processo de dispositivos permanece **0.1.4**, sem substituição.

**Windows 0.1.6 instalado manualmente em LAB.** Agente/updater/MSIs amd64 e 386,
bootstrap WPF e Linux foram compilados coerentemente em um namespace novo. A troca
amd64 0.1.5 → 0.1.6 autorizada terminou com retorno0; consulta independente confirmou
registro MSI, versão, hashes dos dois binários e serviço Manual/Parado. Os manifestos
da instalação coincidem em todos os bytes/ACLs do estado protegido antes/depois do
MSI e da consulta nativa, mantendo a instalação original em `initialized`. Consulta
administrativa independente posterior, somente de arquivos/metadados, confirmou
que a árvore protegida atual mantém todos os bytes/ACLs anteriores à troca e que
ambas as operações MSI retornaram0. Não executou agente/instalador nem alterou
estado. Sem reconfiguração, pareamento, ERP, início do serviço ou coleta. O cliente 0.1.5 recusava `L`, embora emissor, OpenAPI
e servidor a aceitassem. O pacote compartilhado `internal/shared/paircode`
agora fixa o mesmo alfabeto base32, com oito símbolos uniformes/40 bits e sem
normalização de caixa. A correção não atribui retrospectivamente a falha original
a um caractere nem permite substituir silenciosamente executáveis instalados.
O instalador WPF/atualizador continua com os gates de assinatura; candidato LAB
não equivale a distribuição confiável. A troca LAB não aceita distribuição assinada,
DPAPI/ACL efetivos da conta virtual, pareamento ou E2E. O pareamento posterior foi
uma operação explícita separada, preservando o estado já criado, conforme abaixo.

## Primeiro pareamento real após a publicação

O operador obteve um código novo pelo QG autenticado para a **mesma reserva** e o
informou somente no prompt nativo sem eco do agente Windows0.1.6. Uma continuação
única do primeiro pareamento, admitida em `initialized`, retornou0; consulta nativa
local posterior também retornou0 com `paired` e os UUIDs esperados. A confirmação
independente na central encontrou a mesma reserva em `paired`, uma única identidade
operacional `active`, convite renovado consumido e um evento `device.paired`, sem
nova reserva ou troca de loja/filial. O código não foi recebido pelo assistente.

Os manifestos completos antes/depois e os hashes admitidos dos helpers foram
conferidos: apenas os bytes do `state.db` destinados ao vínculo mudaram; configuração,
ciphertext/chave, spool e todas as ACLs foram preservados. Consulta independente ao
SCM confirmou **Manual/Parado**, PID0 e agente0.1.6 exato. Não houve sessão de máquina,
telemetria, ERP, início de serviço, captura ou bruto; a janela central continua
desabilitada. `active` na identidade central não significa serviço Windows iniciado
nem captura autorizada. Os quatro containers conservaram suas vidas e imagens.

Isso confirma o fluxo real delimitado de renovação e primeiro pareamento, não os
cenários concorrentes/adversariais, DPAPI/ACL da conta virtual ou E2E financeiro.
Suítes seguem adiadas. Não repetir os helpers consumidos nem usar outro código.
Custódia efetiva da conta do serviço, ativação e captura-piloto exigem admissão e
autorização próprias. Prova privada em
`.tools/agent-pair-pending-0.1.6-v1/independent-confirmed.json`.

A próxima etapa está preparada no [roteiro de conta virtual e captura-piloto](../runbooks/windows-service-account-pilot.md),
com inventário passivo, ensaio limitado de presença, fonte/relógio, admissão do dia
e captura única separados. É preparação documental, sem execução operacional:
não valida a conta, inicia serviço, reabre ERP, arma ciclo ou habilita janela.

## Contrato

`/v1/hq/stores/{id}/enrollments/{device_id}/pairing`:

- **GET**: sessão de plataforma com MFA autorizada à consulta; devolve somente
  `device_id`, `pairing_id`, `expires_at` da reserva pendente. Sem código/hash.
  Não altera os payloads de listagem/perfil existentes, permitindo publicação
  compatível com o QG anterior.
- **POST**: administrador de plataforma com MFA, Origin QG e
  `X-CRMF-Request:1`; objeto fechado de até512bytes com `previous_pairing_id` e
  `store_version`. Campos desconhecidos, duplicados, nulos, JSON adicional,
  query e encoding são recusados. UUIDs nulos/versões inválidas são negados.
- Locks de política/rede → loja → convite → reserva, compatíveis com Pair;
  convite é selecionado pela loja antes do lock. Orçamento de emissão por ator
  é adquirido depois da política também no emissor legado, evitando inversão.
- Revalida loja ativa, revisão, política/plano, titularidade da reserva pendente,
  convite original não consumido, inexistência de identidade operacional com o
  mesmo UUID e de extrator ativo na loja. Estado terminal não é recuperado.
- CAS exige o convite que o operador acabou de observar. Concorrência não pode
  invalidar um convite mais novo por suposição. Código expirado pode ser
  substituído sem alterar sua validade original; revogado não é ressuscitado.
- Revogação do anterior quando ainda pendente, inserção de nova prova imutável
  com72h, troca apenas de `pairing_id` e auditoria
  `hq.device_pairing_renewed` são atômicas. Auditoria contém ator/rede/alvo,
  loja e IDs anterior/novo, nunca código/hash. Falha reverte a transação; commit
  incerto não concede retry. Rate limits existentes por ator/loja permanecem.
- Sucesso201 usa recibo redigível existente com o **mesmo** dispositivo e código
  exibido uma vez, `delivery_status:not_requested`. Não envia e-mail, cria nova
  reserva, troca chave/perfil/filial, pareia o agente ou autoriza captura.
- Erros redigidos/no-store; 409 em conflito, 429 com Retry-After em limitação,
  503 quando não há confirmação. Sem acesso administrativo direto para emitir.

## QG

Após atualizar a página e selecionar a loja original em **Dispositivos**, o
administrador encontra **Gerar novo código** na reserva aguardando pareamento.
A primeira ação consulta apenas metadados. A confirmação mostra nome/UUID exatos,
exige digitar o nome e confirmar que o agente está `initialized`, sem tentativa
incerta/em andamento; então permite invalidar o anterior e emitir o novo.

O código vive somente no recibo em memória. Copiá-lo para uso autorizado antes de
ocultar/sair da página; ocultação/pagehide descarta o recibo e aborta a observação
pendente. Isso não desfaz um commit. Falha ou aborto bloqueia repetição da escrita
até atualização explícita; nunca polling, retry automático ou código em URL,
storage, download do perfil, logs ou cache de mutation. Suporte apenas consulta.
O operador usa o código só no prompt nativo do agente compatível, nunca no chat.
Não repetir `init`, criar outro dispositivo ou usar renovação como `pair-recover`.

## Correção da rota de segurança (API0.1.7)

A rota de metadados/renovação já existia nos handlers gerados, mas faltava em
`authRoute`. A consulta anônima401, sozinha, não detectava essa omissão: com Origin
QG, o GET não devolvia CORS e o preflight OPTIONS de POST respondia405. O navegador
ocultava a resposta e o painel exibia o erro genérico, mesmo com a reserva existente.
A correção registra somente o caminho exato como plataforma GET/POST na camada
existente de CORS/CSRF. Não amplia origens nem remove MFA, sessão, marcador de
escrita, CAS ou serialização com Pair.

Publicação separada alterou apenas a imagem da API humana. Consulta HTTPS posterior
confirmou GET anônimo401 com CORS credenciado para QG, preflight204 e recusa403 de
origens alheias/tenant e preflight DELETE. PostgreSQL, edge/QG, dispositivos, custódia,
reserva/convite, contagens, esquemas, Dash e Caddy foram preservados; sem emissão,
pareamento, ERP, Windows ou captura. Regressões da classificação e middleware foram
escritas, sem execução de suítes. Esses sinais não substituem o aceite autenticado
da renovação no navegador. Evidências privadas em `.tools/device-pairing-cors-v1/`.

## Publicação e limites

Release privada `device-pairing-renewal-20261130T225431Z`. Somente imagens de API
humana e edge/QG mudaram; Compose admitido com diferença exclusivamente de imagem.
PostgreSQL e processo de dispositivos conservaram IDs/vida; custódia, projeções,
montagens, redes, ambiente, Dash e Caddy conservaram os originais. Reserva/convite
originais e contagens de máquinas/sessões/brutos ficaram inalterados. Raw vazio,
janela de captura desabilitada; sem ERP, ponte, pareamento, serviço Windows ou
alteração de ACL/confiança do host.

O primeiro helper parou antes da preparação por uso de `hashlib.file_digest`
indisponível em Python3.10. Consulta independente confirmou só arquivos estagiados
sem efeitos em containers. Uma continuação separada de hashing compatível executou
apenas etapas não iniciadas, preservando o helper/evidência anterior. Não repetir
nenhum helper consumido. Evidências privadas em
`.tools/device-pairing-renewal-v1/`, especialmente `independent-confirmed.json`.

Tipos/build QG e compilação Go/Windows/Linux concluíram. Casos de regressão de
alfabeto, objeto HTTP fechado e UI foram escritos; **suítes não executadas**, por
orientação vigente. HTTPS confirmou os três assets exatos e GET de metadados
anônimo401. Essas observações de publicação/readiness não constituíram aceite
autenticado de renovação; o fluxo real posterior está registrado acima. Corrida,
rollback de auditoria, isolamento, conta virtual e E2E continuam pendentes. Troca
Windows LAB, publicação, pareamento, ativação e captura são etapas separadas;
concluir as anteriores não concede autoridade implícita para iniciar as seguintes.
