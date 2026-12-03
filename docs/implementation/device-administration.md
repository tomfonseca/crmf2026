# QG — dispositivos

[ADR0032](../adr/0032-device-revocation-independent-of-billing.md),
[autenticação de dispositivos](device-authentication.md).
Experimento original: [issue #43](https://github.com/tomfonseca/crmf2026/issues/43).

## Consulta inicial publicada

O menu **Dispositivos** (`/devices`) permite selecionar uma loja e consultar seu
cadastro real. O atalho **Ver dispositivos**, no detalhe da loja
(`/stores/:id/devices`), abre a mesma consulta com a loja fixa.

- Somente leitura, para os papéis de plataforma já autorizados. Reutiliza o GET
  existente e `core.devices`; esta entrega não exige nova migração, credencial,
  instalação ou ativação do protocolo de agentes.
- Seleção por rede/código/nome da loja; lojas e dispositivos paginados pelo cursor
  existente, até 100 registros por página. Não consulta todas as lojas em lote.
- Mostra identificador, situação do cadastro e data de pareamento no fuso da loja.
  **Ativo no cadastro não significa online ou coletando.** Versão e último contato
  ficam como **Não informado**, pois ainda não fazem parte dessa leitura.
- Ausência confirmada, erro e carregamento são distintos. Respostas de outra loja
  não substituem a seleção atual; atualização com erro não conserva linhas antigas.
  Dados em memória, sem polling ou persistência no navegador; ocultar a tela limpa
  a consulta e exige atualização explícita.
- Não oferece criação, pareamento, revogação, reimportação ou comandos remotos.
  Uma coleta assistida não gera cadastro fictício de dispositivo.

Publicação restrita aos assets QG. Dash, processos da API/PostgreSQL, credenciais,
montagens e configurações originais preservados; nenhuma coleta ou ingestão nova.
A evidência privada de implantação fica fora do repositório. Estado atual de
cadastros, versões de banco e disponibilidade deve ser consultado em runtime.

Validação: suíte frontend (175 testes), tipos, lint e build; Chromium desktop/móvel
com contratos sintéticos cobre consulta, troca de loja, erro sem dados antigos,
atalho por loja, ausência de escritas e layout. HTTPS público confirma assets novos
com login obrigatório e GET anônimo 401. Isso **não equivale a aceite autenticado
em produção** e não instala, pareia ou homologa um agente real.

## Cadastro e instalador em desenvolvimento

O [novo fluxo de cadastro/pareamento](device-installation.md) reserva um UUID de
dispositivo antes do código, gera perfil não secreto e acrescenta inventário
operacional. Tem contratos/fixtures próprios e ativação explícita no backend e
no build QG. **Não foi publicado nem substitui o estado da consulta descrita
acima.** Migration32, processo de identidade/presença e EXE de laboratório não
comprovam distribuição, serviço instalado ou coleta automatizada.

## Experimento de revogação preservado no fonte

Os contratos e testes abaixo descrevem o experimento anterior, não ações liberadas
pela nova tela de consulta. Não ativar implicitamente suas migrações ou custódia.

## Contrato e autorização

- `GET /v1/hq/stores/{id}/devices[?after=UUID]`: sessão de plataforma autenticada
  com MFA; administrador ou suporte. Retorna `items:[]` apenas se consulta bem
  sucedida confirmou ausência. Erro de banco é 503, não página vazia.
- Até 100 registros ordenados por UUID, `next_cursor` apenas se existe outra
  página; cursor da última linha retornada. Sem truncamento silencioso/histórico
  fictício. Código SQLC filtra a loja antes da paginação. Migração forward-only
  **00026** adiciona somente índice `(store_id,id)`; aplicada só na fixture.
- Cada registro: `id`, `store_id`, `status`, `paired_at`, `revoked_at` opcional.
  Sem chave pública, fingerprint, token/hash, endereço de máquina ou identidade
  humana. Ativo no cadastro não comprova heartbeat/instalação/processamento.
- `DELETE /v1/hq/stores/{id}/devices/{device_id}`: somente administrador de
  plataforma com MFA, Origin QG e `X-CRMF-Request:1`; sem body/query/encoding.
  Vínculo/estado rechecados na transação. Não aceita bearer, sessão tenant ou
  suporte de escrita; autorização de sessão/grants é resolvida ao vivo.
- Alvo inexistente/outra loja: 404. Já revogado/estado terminal: 409. Sucesso 204
  somente após commit. A confirmação antiga de um UUID não revoga seu substituto.
- Não aplica `lockStorePolicy`/quotas/elegibilidade comercial: permite revogar em
  loja inativa/rede suspensa. Locks tenant → loja → device compatíveis com Pair/
  Authenticate. Invalidação terminal, descarte de desafios/sessões e auditoria
  `hq.device_revoked` são atômicos. Auditoria apenas ator, rede, UUIDs de alvo/loja.
- Falha da auditoria reverte a operação inteira. Nenhuma reparação/adoção de vínculo,
  ressurreição de dispositivo ou reset de credencial. Não revoga códigos pendentes
  nem desfaz dados processados. Não reutilizar código emitido como sessão geral.
- Responses no-store, erros redigidos, CORS de métodos/origem exatos. GET também
  recusa corpo, query extra/ambígua ou cursor não canônico. Rede vem da loja no
  servidor, não de seletor recebido do cliente.

## Componente experimental de revogação

`StoreDevices` e seus testes unitários permanecem no fonte, sem ligação nas rotas
da nova consulta. O componente usa cliente tipado, valida vínculo, campos
permitidos, cursor e estados; dados em memória, sem storage/polling ou retry de
escrita. Suporte só consulta. Revogação mostra confirmação com UUID exato e aviso
de que não revoga códigos de pareamento.

Não há alteração otimista para “revogado”. Sucesso ou resposta incerta exige
**Atualizar dispositivos** explicitamente antes de outra decisão. Enquanto não
reler o estado, novas revogações ficam desabilitadas. Double-click, respostas
atrasadas, StrictMode, unmount/pagehide/ocultação são tratados com abort/epoch e
limpeza de dados/confirmadores; resultado tardio não restaura metadados escondidos.
Não informar credenciais ERP, chaves ou material de recuperação nesta página.

## Evidência e limites

`TestDeviceAdministration*`: HTTPS/PostgreSQL reais descartáveis com login e
passkey criptográfica de fixture; Pair/Challenge/Exchange reais antes da revogação.
Confere token vivo rejeitado depois da ação QG, impossibilidade de renovar, corrida
4 solicitações → 1 commit/auditoria, rede suspensa, loja inativa, proteção de alvo
substituto, suporte/CSRF/sessão tenant, logout, paginação 100+2, consulta falha 503
e rollback se INSERT na auditoria falhar. Os únicos cadastros sem protocolo de
matrícula são fixtures de paginação explicitamente sintéticas.

Harness `tests/integration/device-admin.sh`, em container descartável sem rede
externa/portas/volumes persistentes, UID999/read-only/cap-drop ALL, recursos e tmpfs
limitados. Usa loopback para os testes HTTP existentes e verifica marker de cluster
antes de migrar. Sem opt-in `CRMF_DEVICE_ADMIN_TEST=1`, esses testes são ignorados;
nunca apontar testes de integração para DEV/partner/piloto persistentes.

Vitest preserva a cobertura de cliente/componente experimental. A suíte browser
atual de dispositivos cobre a consulta somente leitura descrita acima, em vez do
fluxo anterior de revogação. **Browser usa contratos HTTP interceptados**, não prova
banco/servidor ou login real; a evidência de revogação é da suíte Go descartável.

O novo handler anônimo de matrícula/desafio/token continua sem wiring no servidor
normal. Custódia/projeção/pin próprios, ingresso/budgets/deadlines,
limpeza e [confirmação positiva de matrícula incerta](device-pair-state.md)
já existem em fonte/fixtures; operação real/alertas, integração no agente/UI,
agente/spool e pipeline automatizado continuam fora desta entrega de tela.
A publicação da consulta não comprova esse protocolo nem transforma transporte
assistido em operação automática. Não houve novo commit, CI remoto ou merge nesta
entrega.
