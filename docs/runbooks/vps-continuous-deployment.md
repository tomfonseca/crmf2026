# CI/CD automático para a VPS

## Política

Após um merge em `main`, o evento `push` executa o CI completo. Somente com
os cinco jobs do CI verdes (`backend`, `integration`, `images`, `web` e
`web-e2e`, que rodam em paralelo), `ci.yml` chama `deploy-vps.yml`.
Não há aprovação manual por release web/API: a revisão/merge passa a ser a
aprovação de publicação. PRs nunca recebem acesso SSH nem publicam artefatos.
Push direto também dispara o fluxo; proteger `main` com PR obrigatório e os cinco
checks é uma configuração de governança do GitHub, não alterada pelo workflow.

Fluxo: **main → CI → build no runner → scans → transferência SSH → readiness →
HTTPS**. Releases usam SHA completo e image IDs imutáveis, nunca `latest`.
Deploys são serializados sem cancelar um deploy em execução; commits que já
foram superados na `main` não substituem uma revisão mais nova. O GitHub pode
substituir uma execução pendente pela mais recente; a política é convergir para
a última `main` aprovada, não publicar necessariamente cada SHA intermediário.
Se o CI falhar, a VPS permanece na release anterior, e é preciso corrigir o erro.

## Escopo e preservação

- Atualiza SPAs QG/Dash e os serviços Go **já existentes e explicitamente
  cadastrados** na configuração privada da VPS (API, dispositivos, workers etc.).
- Não instala/reinicia PostgreSQL, não inicia serviços permanentes novos, não
  publica MSI/OTA e não libera uma capability de negócio por inferência.
  Migrações opt-in usam containers efêmeros do perfil `operator`, sem dependências.
- Compila fora da VPS pequena. Não transfere checkout, `.tools`, `.env`, dumps,
  credenciais de banco, chaves de autenticação ou dados ERP para o GitHub.
- Para não trocar o roteamento real pela antiga manutenção `deployment_pending`,
  exporta a imagem edge instalada e a usa como base do build externo. Conserva
  o Caddyfile, as configurações e os downloads fora de `/srv/qg` e `/srv/dash`;
  esses dois diretórios são substituídos integralmente pelos novos bundles.
  Downloads não podem residir nesses diretórios; confirmar isso na habilitação.
  O executável Caddy é reconstruído com as dependências fixadas em
  `deploy/vps/proxy`. Antes do scan, o CI compara módulos registrados, hash do
  Caddyfile e configuração adaptada; diferença bloqueia a publicação.
- Essa base precisa conter **somente** configurações públicas e estáticos:
  conferir antes da habilitação. Segredos/estado ACME devem permanecer em mounts,
  nunca em camadas de imagem. Os scans incluem vulnerabilidades e segredos.
- O receptor recusa o candidato se o edge tiver mudado desde a exportação.
  Alterações em Caddy/proxy precisam de publicação operacional própria da nova
  base; este workflow não promove mudanças de roteamento do repositório.
- Compose e todos os overlays ativos, projetos, mounts, redes, variáveis, chaves,
  PostgreSQL e volumes ACME permanecem os originais. O override contém só images.
- O receptor aceita apenas processos existentes `/server api|devices|worker|auth-mail`;
  recusa migradores, provisioners, operadores e instaladores como alvos de CD.
- `up --no-deps --no-build --pull never --wait` atualiza apenas os serviços cadastrados.
  Falha parcial ou HTTPS inválido restaura os image IDs anteriores em ordem
  inversa. Nunca executa `down`, remove volumes ou reverte dados.
- Pode haver uma breve indisponibilidade ao recriar containers; não é blue/green.

## Permalinks autenticados do Dash

A lista explícita `@dashboard` do edge deve incluir `/visao-geral` e `/hoje`,
além de `/meu-desempenho`, `/minhas-metas` e `/usuarios`. Ela serve somente o
shell da SPA; as APIs continuam exigindo sessão e grants. Validar acesso direto
**e recarregamento** dessas páginas, não apenas navegação pelo menu.

O CD preserva o Caddy instalado: alterar `Caddyfile.pilot` no Git não promove
novas rotas. Na operação autorizada, acrescentar somente os caminhos faltantes
à configuração vigente, preservando as rotas de dispositivos/instalador e todas
as demais regras. Não substituir o arquivo instalado pelo template inteiro.
Validar a configuração, registrar imagens de rollback e o override ativo sob o
lock do CD, e conferir HTTPS, autenticação e preservação de assets/processos.
Depois disso, novas releases herdam a base corrigida pela exportação normal.

## Habilitação única — acesso autorizado à VPS necessário

O código não adivinha nomes/arquivos da instalação real. Obtenha o inventário
atual por SSH autorizado; documentos antigos não comprovam a configuração ativa.
Não copie a chave privada pessoal do operador para o GitHub e não altere o sshd.
A chave pessoal local pode ser desbloqueada pelo assistente existente
`.tools/deploy/authorize-vps-ssh.sh`; a entrada da senha é somente local.

1. Na VPS, confirme Python **3.10+**, Docker Compose com `--wait`/overlays atuais,
   disco para duas imagens e healthchecks reais de todos os serviços alvo.
   Confira os arquivos de configuração do Caddy e os downloads conforme acima.
2. Instale `deploy/vps/receive-release.py` como
   `/usr/local/sbin/crmf-receive-release`, `root:root`, modo `0755`.
3. Preencha `deploy/vps/cd.example.json` com o inventário real e instale como
   `/etc/crmf/cd.json`, `root:root`, modo `0600`. O exemplo é **um template**, não
   a configuração da VPS. Liste todos os Compose/overlays, na ordem atual, e
   todos os serviços Go ativos que devem receber a mesma release. Não liste
   PostgreSQL, migradores, bootstrap ou serviços ainda não habilitados.
4. Confira que as migrações do checkout estão aplicadas antes de preencher
   `schema_sha256` com a saída de:
   ```sh
   python scripts/vps_release.py schema
   ```
   Essa saída é fingerprint dos nomes/conteúdos SQL, não prova de execução.
5. Gere uma chave SSH **exclusiva de CD** num diretório privado temporário.
   Adicione **somente a pública** ao `authorized_keys` do usuário autorizado da
   VPS, com comando forçado e forwarding/PTY desabilitados:
   ```text
   restrict,command="/usr/local/sbin/crmf-receive-release" ssh-ed25519 <CHAVE_PUBLICA_CD>
   ```
   O receptor precisa de permissão Docker e leitura das configurações privadas;
   normalmente é uma chave restrita do root existente. Isso é acesso privilegiado:
   proteja o ambiente/secrets e os arquivos do receptor contra escrita por CI.
   Não conceda shell genérico, SCP, sudo irrestrito ou acesso à chave pessoal.
   Só são aceitos `export-edge` e `deploy <SHA-completo>` por esse comando forçado.
6. Crie o ambiente GitHub **`vps-production`**, permitido somente à branch `main`,
   **sem required reviewers** para a publicação ser automática. Configure nele:

   | Tipo | Nome | Valor |
   | --- | --- | --- |
   | Variable | `VPS_HOST` | Host/IP autorizado, sem prefixo SSH |
   | Variable | `VPS_PORT` | Porta SSH existente |
   | Variable | `VPS_USER` | Usuário da chave de CD |
   | Secret | `VPS_SSH_KEY` | Privada exclusiva de CD, sem passphrase, protegida pelo GitHub |
   | Secret | `VPS_KNOWN_HOSTS` | Entrada de host key **já verificada**, incluindo `[host]:porta` para porta não padrão |

   Configure arquivos sem imprimir o conteúdo no terminal/chat:
   ```sh
   gh api --method PUT repos/tomfonseca/crmf2026/environments/vps-production
   gh variable set VPS_HOST --env vps-production --body '<host>'
   gh variable set VPS_PORT --env vps-production --body '<porta>'
   gh variable set VPS_USER --env vps-production --body '<usuario>'
   gh secret set VPS_SSH_KEY --env vps-production < /caminho/privado/chave-cd
   gh secret set VPS_KNOWN_HOSTS --env vps-production < /caminho/privado/known_hosts-verificado
   ```
   Não use `ssh-keyscan` sem validar a fingerprint por canal autorizado.
   Remova a privada temporária após confirmar o armazenamento no GitHub.
7. Faça um merge pequeno e acompanhe CI e o environment deployment. A primeira
   publicação deve ser observada para confirmar readiness/HTTPS e preservação do
   estado. Ausência de secrets/acesso/inventário bloqueia; não é sucesso silencioso.

## Migrações e mudanças de infraestrutura

**R1 (Dash):** a API não usa mais `CRMF_RECEIVED_SALES_LATEST` nem
`CRMF_PROTOTYPE_BATCH_ID`. O overlay versionado
[`compose.device-pipeline.yaml`](../../deploy/vps/compose.device-pipeline.yaml)
não os injeta. Promova o overlay corrigido junto à release via gestão da
configuração do host: o receptor de imagens não copia arquivos Compose.
Não é necessário editar `cd.json` se o overlay for atualizado no mesmo
caminho; revise `groups[].compose_files` se o caminho mudar. Se a instalação
injeta as variáveis em outro arquivo, retire também essas entradas antes da
recriação normal da API. A R1 não altera o inventário de migrações.

Sem `migrations` no `cd.json`, o comportamento anterior é preservado: qualquer
fingerprint SQL divergente bloqueia antes de carregar imagens. `schema_files`
sozinho não habilita migração. Nunca atualizar fingerprint apenas para contornar
um gate; ele não comprova execução de SQL.

Com opt-in explícito do operador, o manifesto contém `schema_files` (mapa de
`migrations/<escopo>/<arquivo>.sql` → SHA-256), `schema_manual` (nomes marcados) e o
fingerprint agregado original. Todos os arquivos aprovados devem permanecer
idênticos; novos arquivos só podem ter número **maior que o máximo aprovado do
respectivo escopo**, sem versões duplicadas. Alteração, remoção ou backfill exige
procedimento manual autorizado. A imagem runtime é a mesma construída e escaneada
pelo CI, com o SQL embutido; não se executa SQL recebido solto pelo SSH.

O teste `tests/test_migration_policy.py`, incluído no job backend, recusa SQL novo
com `DROP TABLE`, `DROP COLUMN`, `RENAME`, `ALTER COLUMN … TYPE`, `TRUNCATE` ou
`DELETE FROM` antes de `-- +goose Down`. A exceção explícita é a **primeira linha**
`-- crmf:manual-migration`: permite CI/revisão, mas impede aplicação automática
quando esse arquivo é novo. Os sete arquivos históricos com esses termos ficam
fixados por SHA-256 em `tests/fixtures/migration-policy-history.json`; não ampliar
essa baseline para liberar migração nova. A checagem é conservadora, não um parser
SQL nem prova de compatibilidade: a revisão ainda deve conferir locks, defaults,
constraints e compatibilidade com o runtime anterior.

Sob o mesmo lock de CD, antes de qualquer `up`, o receptor:

1. Descobre o PostgreSQL existente pelo grupo `api`, registra ID/StartedAt e faz
   `pg_dump --format=custom` de control e analytics por pipe para `age -R`.
   Exige sucesso dos dois processos e ciphertext >256 bytes; só então renomeia
   `.incomplete` para `.dump.age` (0400). Não grava dump plaintext.
2. Registra hashes dos arquivos de custódia e uma cópia privada do `cd.json`.
3. Carrega/verifica a revisão do runtime candidato; override só de imagem para
   `migrate`/`operator-root`. Executa control sempre; platform só se houver arquivo
   novo nesse escopo, usando Compose/env do grupo `api`.
4. Se houver novo tenant SQL, lê redes `ready` e reprovisiona apenas as abaixo do
   último número, com slug/razão social/CNPJ/plano **exatamente lidos do banco**.
   Usa o env/Compose de operador configurado e custódia original. Rede incompatível
   com provisionamento idêntico bloqueia; nunca inventa identidade/plano/segredo.
5. Confere control/platform, `schema_version` e goose de cada rede `ready`, hashes
   inalterados e PostgreSQL sem reinício. Grava inventário/fingerprint novos por
   rename atômico, root:root/0600, **antes** da ativação normal das imagens.

Falha antes da aprovação para sem trocar serviços ou gravar o `cd.json`, conserva
cópias e `migration.log` privado no diretório `<backup_root>/<tentativa-release>` e
emite erro curto, sem credenciais no stderr. Não executa Down nem recuperação
automática de dados. Migração parcial exige inspeção do operador e pode ser
retomada forward-only pelo mesmo provisionamento. Falha posterior na ativação
reverte **somente imagens**; o schema aprovado permanece (compatível com as imagens
anteriores). No retry sem SQL novo não se repetem backups/migrações.

Backups locais não comprovam recuperação nem substituem cópia externa. Monitorar
espaço e definir retenção/download autorizado; não apagar evidência de falha.
Mudanças de mounts/serviços/rotas/custódia exigem preparação operacional própria.
O gate separado de release assinada do agente/instalador não muda.

### Habilitação de migrações — uma vez pelo operador

**Não executar durante outra janela operacional.** Aguardar sua conclusão e
conferir o inventário/configuração vigente; os exemplos não atestam o estado real.
Nenhum acesso, instalação ou deploy na VPS é feito por esta tarefa de código.

Em um checkout **revisado e correspondente ao schema já aplicado/aprovado**, gere:

```sh
python scripts/vps_release.py schema
python scripts/vps_release.py schema-files > /caminho/privado/schema-files.json
```

Compare as versões nos bancos (inclusive cada rede) e o fingerprint com o
`cd.json` real. Não usar um checkout que inclua migrações ainda pendentes para
inicializar a lista aprovada. Preserve todos os grupos, probes, overlays e campos
atuais. Acrescente `schema_files` com o **mapa completo** gerado e `migrations` com
o inventário autorizado. Fragmento ilustrativo de `cd.json` (placeholders não
passam na validação; não substituir a configuração inteira por este fragmento):

```json
{
  "schema_sha256": "<fingerprint do schema já aplicado>",
  "schema_files": {
    "migrations/control/00001_baseline.sql": "<SHA-256; incluir TODOS os arquivos control>",
    "migrations/platform/00001_baseline.sql": "<SHA-256; incluir TODOS os arquivos platform>",
    "migrations/tenant/00001_baseline.sql": "<SHA-256; incluir TODOS os arquivos tenant>"
  },
  "migrations": {
    "operator_env_file": "/opt/crmf/pilot/control.env",
    "operator_compose_files": [
      "/opt/crmf/pilot/compose.yaml",
      "/opt/crmf/pilot/compose.control.yaml"
    ],
    "tenant_custody_dir": "/custody/tenants",
    "tenant_custody_id": "<UUID original da custódia; não gerar outro>",
    "backup_recipient": "/opt/crmf/pilot/backup-recipient.pub",
    "age_binary": "/opt/crmf/pilot/tools/age",
    "custody_hash_files": [
      "/etc/crmf/pilot/postgres-v1/credentials.json",
      "/etc/crmf/pilot/custody/tenants/.namespace",
      "/etc/crmf/pilot/custody/tenants-runtime-v1/tenant-credentials.json"
    ],
    "backup_root": "/etc/crmf/pilot/cd-backups"
  }
}
```

`tenant_custody_dir` é o caminho **dentro** de `operator-root`, também vindo da
configuração (não adivinhado pelo receptor); os demais caminhos são absolutos da
VPS. O grupo `api` deve ser único e seu Compose deve conter `postgres`/`migrate`.
O projeto Compose de operador é o mesmo desse grupo; seus arquivos/env devem
conter `operator-root` e os mounts de custódia originais. Confirme `age` instalado,
recipient público correto e chave privada de recuperação preservada fora do
host. Inclua na lista de hashes todos os originais/projeções cuja preservação
deve bloquear o deploy; cada arquivo listado deve existir.

Instale a configuração revisada como root:root/0600, **sob o lock**
`/run/lock/crmf-cd.lock` (sem upload por CI). Faça backup da configuração anterior
e valide usando `validate_config` do receptor novo antes de substituir. Com o
checkout revisado na VPS, o passo único de instalação/atualização do receptor é:

```sh
sudo flock /run/lock/crmf-cd.lock sh -eu -c 'install -o root -g root -m 0755 deploy/vps/receive-release.py /usr/local/sbin/crmf-receive-release.new; mv -f /usr/local/sbin/crmf-receive-release.new /usr/local/sbin/crmf-receive-release'
```

Não altera chave/forced-command/sshd nem reinicia serviço algum. Observar o
primeiro deploy autorizado; instalação/habilitação não é aceite implícito de
restore, custódia nova ou mudança de infraestrutura.

## Estado, rollback e operação

`/opt/crmf/cd/releases/current` é um arquivo que aponta para a última tentativa
bem-sucedida. Ela contém `release.json`, `images-N.json` e `rollback-N.json`.
Os comandos Compose originais + `-f images-N.json` são a configuração final de
cada grupo; usá-los em reinícios operacionais para não voltar aos IDs do `.env`
antigo. Não editar os `.env` de custódia para substituir imagens.

Rollback assistido usa os mesmos comandos de cada grupo com
`-f rollback-N.json up -d --no-deps --no-build --pull never --wait`, na ordem inversa da
publicação. Nunca executar `down -v`, downgrade de schema ou reset/rekey.
Se o rollback automático também falhar, o job falha explicitamente e exige
intervenção. Conserve imagens anteriores; não execute `docker image prune -a`
sem conferir releases/rollback. Arquivos tar são removidos ao finalizar uma
tentativa, inclusive em falha; metadados e overrides de rollback são conservados.
A retenção desses metadados e das imagens deve ser acompanhada no disco da VPS.

## Verificação local (sem acesso à produção)

```sh
python -m unittest discover -s tests -p test_vps_cd.py -v
git diff --check
```

Os testes exercitam integridade, gate legado, acréscimos por escopo, marca manual,
ordem backup→migração→aprovação→ativação, falhas em cada etapa anterior à ativação,
pipefail do backup, preservação de custódias/PostgreSQL, skip de rede atualizada,
aprovação atômica e rollback de imagens sem Down. A política estática roda com:

```sh
python -m unittest discover -s tests -p test_migration_policy.py -v
python scripts/tasks.py test-backend
```

Não substituem o primeiro ensaio real com a instalação autorizada.
