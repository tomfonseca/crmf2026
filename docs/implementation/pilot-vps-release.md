# Preparação da publicação — piloto Dash

Parte do item 5 do [plano ativo](pilot-two-phases.md). **Não é aceite de
produção, autorização de fornecedor novo ou prova de restauração.**

## Estado atual — instalação parcial real

**Checkpoint posterior:** [primeiro tenant e API pilot-dash](pilot-dash-first-tenant.md).
Essencial/rede cadastrados por QG, tenant v2 por fila auditada, projeção restrita
carregada pela API; faltam lojas, acessos de cliente e aceite das telas. As
observações de etapas anteriores abaixo permanecem como histórico datado.

**Atualização de 27/11/2026:** PostgreSQL privado/roles e migrações de controle
00023/plataforma 00001 estão na VPS (00023 fiscal aplicada posteriormente à instalação inicial). Chave MFA original/pin, namespace tenant,
projeção auth e cópias criptografadas básicas também foram criados. API/Caddy
pilot-control estão públicos, e o primeiro login/passkey do administrador foi
confirmado. Rede/lojas, projeção tenant/pilot-dash e aceite do cliente ainda
pendem. O [estado atual](pilot-control-public-access.md) detalha o que foi aplicado.
Não repetir inicializadores nem importar credenciais DEV.

## Preflight somente leitura — 27/11/2026, 00:04 UTC

Após o operador desbloquear sua chave SSH existente, o acesso com host pinado,
`BatchMode` e sem forwarding funcionou. Os avisos de `/etc` no Git Bash local
não impediram o carregamento da identidade; não foi necessário alterar ACLs,
executar como administrador ou mudar o SSH do servidor.

- Só há o container `crmf-hml-web-edge-1`, release `hml-175198a`, saudável.
  Não foram encontrados containers API/PostgreSQL, nem parados.
- Portas TCP observadas: 80/443, SSH 22022 e DNS local do sistema. Não há porta
  PostgreSQL pública nessa observação.
- Disco raiz: 49 GB, cerca de 41 GB disponíveis. Memória: 1967 MiB, cerca de
  1505 MiB disponíveis no instante observado; sem swap. Isto não mede capacidade.
- `/opt/crmf` e `/etc/crmf`: `root:root`, modo 0700.
- Volumes Docker encontrados: somente os dois volumes Caddy existentes.
- Não foram criados banco, usuário, rede, arquivo de segredo ou container;
  nenhuma configuração, imagem, porta ou registro DNS foi alterado.

Evidência privada: `.tools/deploy/pilot-phase1-{preflight,inventory}.log`.
A entrada pública continua sendo a homologação web em manutenção.

## Decisões do operador — ADR0022

O operador **aprovou custódia nativa da VPS**, conforme
[ADR0022](../adr/0022-native-vps-custody-and-local-backup-staging.md): segredos de
produção exclusivos/versionados, arquivos privados, escritor privilegiado isolado
e projeções somente leitura por processo. A API não recebe diretório gravável
global nem credenciais de migração. Preservar as chaves/identidades locais e o
ambiente production; os recortes dos adapters foram testados localmente,
mas sua instalação, mounts e operação real continuam pendentes.

O destino inicial escolhido para os **backups criptografados é uma pasta privada
na própria VPS**. A [demanda BKPDL-01 — tela no app para download](backup-download.md)
foi registrada em memória de projeto, ainda sem implementação. O caminho físico,
a retenção e a rotina não foram configurados; nenhum provedor externo foi aprovado.

Cópia no mesmo host não é backup externo. O download pode viabilizar a cópia
manual fora da VPS, mas ela só existe quando efetivamente guardada pelo operador.
Definir proteção/recuperação das chaves, RPO/RTO e risco do host único; comprovar
cópia externa e restauração antes de encerrar esses gates. A escolha de pasta local
não equivale a aceite de perda de dados nem conclui o item 5.

## Recuperação coordenada — reordenada para a Fase 2

Por solicitação do operador, **backup e recuperação coordenada de bancos + chaves
+ credenciais** passam ao **item 10, último da Fase 2** do [plano ativo](pilot-two-phases.md).
Não integram mais o checklist de execução do item 5; continuam pendentes, não
comprovados. Preservação das chaves e proteção básica dos backups continuam
necessárias desde a publicação; a mudança não aceita implicitamente perda do
host nem define RPO/RTO ou retenção.

## Progresso dos subpassos do item 5

1. [x] Verificação SSH/estado inicial — somente leitura.
2. [x] Modelo de custódia e destino local dos backups aprovados.
3. [x] Leitor da chave de autenticação de produção implementado e testado
   **localmente**, inclusive em Linux com permissões restritas; veja
   [custódia VPS](vps-custody.md); posteriormente aplicado na VPS nova.
4. [x] Adapter do provisioner e inicialização exclusiva de namespace implementados
   e testados localmente em Linux; namespace real inicializado na VPS.
5. [ ] Comandos assistidos, geração/preservação da chave MFA e projeções verificáveis:
   - [x] CLI de inicialização auth/tenant e gerador MFA testados localmente,
     com [pin imutável no banco](production-key-initialization.md), ADR0025.
   - [x] [Projeções por processo](runtime-projections.md) testadas localmente,
     incluindo bind mount read-only real, UID 65532 e escritor com CHOWN apenas.
   - [x] Chave original/pin, namespace e projeção auth aplicados na VPS.
   - [ ] Projeção tenant e mounts/validação na API real.
6. [x] Perfil/readiness somente leitura implementado/testado localmente — ADR0023.
7. [ ] Compose de produção, comandos assistidos e mounts reais.
   - [x] [Compose/PG privado](pilot-private-postgres.md) implementado e testado
     localmente: redes internas, arquivos por processo, operadores efêmeros,
     memória/pools limitados e healthcheck sem helper DEV.
   - [x] Preparador exclusivo executado; PG/operadores aplicados na VPS.
   - [ ] Release final API/SPAs e mounts da aplicação.
8. [ ] PostgreSQL privado, roles, migrações e acesso inicial auditado.
   - [x] Bootstrap/restart SCRAM em cluster Docker descartável, sem senhas em
     argv/ambiente, sem superusuário TCP, recusando namespace/estado incompleto.
   - [x] Bases/roles/migrações reais; SCRAM e isolamento dos roles verificados.
   - [ ] Acesso administrativo e isolamento de tenants/lojas.
9. [ ] Proteção básica de backups criptografados e chaves:
   - [x] Chave pública de recuperação real preparada/conferida, sem ler a privada.
   - [x] Captura/criptografia e restauração PostgreSQL testadas em fixtures Linux.
   - [x] Conferência humana da identidade real: probe decriptado e comparado;
     registro público conferido em 27/11/2026, sem abrir a chave privada.
   - [x] Material atual protegido na VPS, com originais e cópias age privadas.
   - Atualizar a cópia quando emitir credenciais tenant.
   - Recuperação coordenada, rotina completa/cópia externa do conjunto e ensaio
     de restauração: transferidos ao item 10 da Fase 2, não concluídos.
10. [ ] Release testada/escaneada, implantação e aceite HTTPS/login/MFA/Dash.

**Recuperação com a identidade real conferida pelo operador.** O registro público
foi comparado ao ID, destinatário e checksum do probe preparado; a chave privada
não foi acessada pelo agente. O [módulo de backups](encrypted-backups.md) também
passou em pg_dump/pg_restore descartáveis; restauração do conjunto de produção,
rotina, cópia externa e implantação continuam pendentes.

## Trabalho restante

- Preservar a inicialização real já aplicada: control 00022, chave MFA/pin e
  namespace tenant. Não reinicializar. Emitir a projeção tenant só depois do
  provisionamento; a projeção auth já está publicada.
- Aplicar e validar o perfil explícito pilot-dash já testado localmente, sem
  ingestão/Blob e com todas as dependências do recorte reais; o perfil foundation
  e seus guards/probes existentes continuam separados.
- Concluir a [instalação parcial](pilot-vps-installation.md): administrador
  interativo, plano/rede/lojas, projeção tenant, mounts API e aceite público.
  Preparador, banco/roles/migrações e proteção básica atual já foram aplicados.
- Definir cadastro real e acesso público inicial com o operador, preservando o
  administrador local e respeitando origin/RP ID públicos. Nenhuma conta nova
  foi criada no preflight.
- Construir/identificar/testar/escanear a release fora da VPS, preservar o rollback
  e os volumes ACME, proteger chaves e backups básicos. O ensaio de restauração
  coordenada do conjunto está no item 10 da Fase 2, não neste checklist.
- Só liberar API/rotas reais em janela controlada, com teste de login/MFA,
  isolamento e acesso ao Dash. Falha mantém ou restaura a manutenção.

A disponibilidade do SSH remove somente o bloqueio de acesso: não conclui os
adapters, a configuração, o backup ou a publicação do item 5.
