# Item 5 — instalação parcial real na VPS

**Atualização posterior:** [controle público/auth](pilot-control-public-access.md)
implantado, administrador confirmado e cópias básicas renovadas. A API agora está
pública em pilot-control e o primeiro login/passkey do administrador foi
confirmado; rede/lojas, projeção tenant e promoção Dash ainda pendem. O registro abaixo é o snapshot anterior à ativação da API.

Estado em **27/11/2026**, após execução contínua autorizada pelo operador.
Complementa [preparação/release](pilot-vps-release.md),
[Compose/PG](pilot-private-postgres.md) e o [plano ativo](pilot-two-phases.md).
**Não é aceite público nem recuperação coordenada completa.**

## Lista operacional

1. [x] Credenciais PostgreSQL de produção.
   - [x] Preparador exclusivo implementado/testado.
   - [x] Arquivos novos gerados na VPS, sem importar DEV.
2. [x] PostgreSQL privado.
   - [x] Serviço instalado/saudável, sem porta publicada.
   - [x] Bases/roles; controle até 00022 e plataforma até 00001.
   - [x] SCRAM/roles sem elevação; core sem auth; leitor analítico sem CONNECT no controle.
3. [ ] Custódia de produção.
   - [x] Chave MFA original criada, preservada e fixada no banco.
   - [x] Namespace tenant inicializado, sem tenants fictícios.
   - [x] Projeção auth publicada, arquivo 0400/65532:65532.
   - [ ] Projeção tenant e mounts/validação na API real; dependem da rede provisionada.
4. [x] Proteção básica do material atualmente criado.
   - [x] Originais/arquivos selecionados privados, com permissões verificadas.
   - [x] Credenciais PG criptografadas com age e manifest verificado.
   - [x] Original MFA + marker do namespace em arquivo tar criptografado, criação
     exclusiva via FD/noclobber, pipeline com pipefail, chmod/fsync/checksum.
   - [x] Cópias individuais control/analytics: pg_dump custom → age, sem dump
     plaintext em disco/argv/env; arquivos 0400/root e checksums.
   - Atualizar a cópia básica quando forem emitidas contas/credenciais tenant.
5. [ ] Piloto gratuito.
   - [ ] Plano/rede; lojas/permissões; confirmação de identificadores/fusos.
6. [ ] Administrador.
   - [ ] Bootstrap interativo com e-mail/nome e senha escolhidos pelo operador.
   - [ ] Enrollment/teste de passkey na origem pública.
7. [ ] Publicação da aplicação.
   - [x] Imagens PG e operador/backend construídas/escaneadas fora da VPS e carregadas.
   - [ ] Release final das SPAs/API; API/Caddy; preservar HTTPS/ACME/rollback.
8. [ ] Aceite público.
   - [ ] Login/MFA; permissões/isolamento de tenant/lojas; duas telas Dash sem dados inventados.

O primeiro administrador exige intervenção humana: o CLI existente aceita senha
somente em terminal interativo, com confirmação e sem eco; não há flags, env ou
pipe de senha. Foi preparado o wizard local **não executado pelo agente**:

```sh
bash .tools/deploy/pilot-admin-wizard.sh
```

Ele captura e-mail/nome no terminal local, confirma o bootstrap e abre SSH/TTY
pinado → operador auth-only efêmero → `crmfctl user create-admin`. A senha é lida
diretamente pelo CLI, nunca pelo shell/wizard nem gravada localmente. Sem criar
conta fictícia, resetar usuário existente ou reaproveitar administrador/chave DEV.
A criação não emite sessão/passkey e não torna o acesso público disponível.

## Material real — preservar, nunca inicializar novamente

- Host `/etc/crmf/pilot/postgres-v1`: original PG root-owned/0400, views privadas
  por processo e PGROOT 0700/999:999. `crmfctl postgres prepare` exige Linux/root,
  pai privado root-owned sem symlink, destino NOVO e destinatário público pinado.
- O preparador gera seis senhas aleatórias de 256 bits, sem argumentos/env/saída
  sensível, conserva o original e sua cópia age antes de publicar as views. Não
  tem cliente de banco/rede nem mecanismo de adoção, limpeza ou rotação.
- `/etc/crmf/pilot/custody/auth-v1`: original MFA 0400/root, pin imutável no
  controle; `/etc/crmf/pilot/custody/tenants`: namespace próprio. O alias `/custody` só existe
  no operador privilegiado, não na API.
- `/etc/crmf/pilot/custody/auth-runtime-v1`: diretório do operador, somente o
  arquivo auth 0400/65532 será bind-montado read-only na API.
- `/etc/crmf/pilot/postgres-v1/backups`: artefato age/manifest de **credenciais**,
  tipo `postgres-credentials`, estritamente privilegiado; não é dump de banco e
  **não pode ser disponibilizado pela futura BKPDL-01**.
- `/etc/crmf/pilot/custody-backup-v1/originals.age`: MFA/namespace criptografados,
  0400/root, em diretório 0700. Não é snapshot control/analytics nem restauração.
- `/etc/crmf/pilot/database-backup-v1`: cópias individuais dos dois bancos,
  pg_dump custom via peer local/UID 999 do container, transmitido diretamente a
  age. Diretório exclusivo 0700/root; timeout 45s por processo, limite por arquivo
  de 16 MiB verificado e limite de escrita do job; publicação por hard link após
  pipeline bem-sucedido, fsync e chmod 0400. Não há captura automática/cron nem
  manifest de conjunto coordenado; falha conserva `.incomplete` para inspeção.
- `/opt/crmf/pilot`: Compose/metadados sem senhas e utilitário age estático,
  compilado fora da VPS e verificado com govulncheck em modo binário. O Compose
  exige imagens por ID/digest; só o PostgreSQL foi iniciado como serviço.
- A identidade privada de recuperação e sua frase permanecem fora da VPS/assistente.
  O destinatário é o mesmo já conferido pelo operador; nenhuma nova prova humana
  de chave foi solicitada. O arquivo público foi fixado por fingerprint.

Diretórios/arquivos foram criados exclusivamente e as saídas operacionais contêm
apenas caminhos, versões, hashes e namespaces públicos. Falha incerta exige
preservar e inspecionar o original, **não escolher novo caminho para regenerar**.
Strings temporárias Go não têm zeroização garantida: jobs isolados/curtos,
rootfs read-only e core dumps desativados são controles complementares.

## O que foi realmente validado

- Gerador em Linux/root com **CHOWN apenas**, sem rede; round-trip age com
  identidade sintética, escopo das views, destinos existentes/pai amplo/symlink,
  destinatário incorreto, cancelamento e 8 inicializadores → 1 criação.
- Credenciais geradas → PG Docker descartável real → migrações control 00022 e
  plataforma → logins das três roles API e core negado em auth.
- Imagens construídas e escaneadas fora da VPS com Trivy 0.76.2: zero
  HIGH/CRITICAL corrigíveis reportadas (`--ignore-unfixed`). Revalidar imagens
  se houver novo build: mesmo código não garante mesmo image ID/layer timestamp.
- Na VPS: PostgreSQL saudável após restart, UID 999/rootfs read-only, core dumps
  soft/hard 0, nenhuma porta publicada. Logins SCRAM reais com views read-only
  individuais UID 65532 e consulta apenas de metadados técnicos de privilégios.
- MFA/namespace gerados por comandos exclusivos já testados; projeção auth
  validou o original contra o pin DB e auditou sua emissão.
- Backups básicos de credenciais/chave/namespace e cópias individuais de bancos:
  produtores terminaram com sucesso; ciphertext sincronizado/checksums. Não houve
  decriptação/restore desses materiais de produção; o probe anterior era sintético.

O isolamento **entre tenants/lojas na VPS** ainda depende do provisionamento e
aceite; não extrapolar o teste de roles. Não houve seed analítico, consulta ERP,
usuário de produção criado pelo agente, API iniciada ou alteração de Caddy/DNS/
ACME/SSH. A entrada pública continua a release web anterior em manutenção.

## Correções/limites registrados

- O primeiro Compose operador tinha tmpfs em flow list sem aspas, dividindo a
  opção em outro mount. Corrigido e coberto por teste; não houve migração nessa falha.
- URLs do operador tinham parâmetro pgxpool, incompatível com o driver SQL Goose;
  removido apenas do operador e bloqueado pelo checker. A conexão falhou no
  startup antes das migrações; nenhum segredo ou pin foi recriado.
- JSON normalizado Compose omite campos zero dos ulimits: o checker exige a
  presença de core e aceita sua representação canônica vazia como soft/hard 0,
  confirmados depois no docker inspect real. Não libera ausência do ulimit.
- A primeira chamada age usou flag inexistente; não criou ciphertext. A pasta
  vazia foi inspecionada antes da execução corrigida, sem regenerar material.
- Builds/repositórios e encoding Windows tiveram falhas locais preservadas;
  imagens alteradas foram novamente escaneadas antes da transferência. Nenhum
  build foi executado na VPS nem assertiva de segurança foi removida.

Evidências privadas em `.tools/vps-prepare-*` e `.tools/vps-production-*`, além de
`.tools/pilot-production-metadata.env`. Pins/UUIDs concretos permanecem fora do
repositório público. Não confundir resultado local/host com nova CI remota.

**Item 10 continua último da Fase 2:** consistência control/analytics/custódia,
rotina/retenção/monitoramento, cópia externa/RPO-RTO e restauração isolada completa.
As cópias atuais estão no mesmo host e não comprovam proteção contra sua perda.
