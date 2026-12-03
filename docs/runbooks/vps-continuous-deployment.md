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
- Não instala PostgreSQL, não habilita perfis, não inicia serviços novos, não
  publica MSI/OTA e não libera uma capability de negócio por inferência.
- Compila fora da VPS pequena. Não transfere checkout, `.tools`, `.env`, dumps,
  credenciais de banco, chaves de autenticação ou dados ERP para o GitHub.
- Para não trocar o roteamento real pela antiga manutenção `deployment_pending`,
  exporta a imagem edge instalada e a usa como base do build externo. Conserva
  Caddy/configurações e arquivos fora de `/srv/qg` e `/srv/dash`; esses dois
  diretórios são substituídos integralmente pelos novos bundles. Downloads não
  podem residir nesses diretórios; confirmar isso na habilitação.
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

Trocar imagem não é uma autorização genérica para migrar bancos de clientes.
O receptor compara o fingerprint SQL com o aprovado na VPS **antes de carregar ou
recriar serviços**. SQL novo/alterado bloqueia deploy até o operador executar o
procedimento autorizado de migração forward-only, conferir compatibilidade com a
versão anterior e atualizar `schema_sha256`. Nunca atualizar o fingerprint apenas
para contornar o gate. A próxima execução do CI do mesmo SHA pode então publicar.
Mudanças de mounts/serviços/rotas/custódia precisam de preparação operacional e
atualização explícita da configuração. A automação de aplicação não muda o gate
separado de release assinada do agente/instalador.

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

Os testes exercitam integridade, recusa de schema divergente, mudança concorrente
da base, publicação por ordem e rollback de falha parcial/readiness/HTTPS.
Não substituem o primeiro ensaio real com a instalação autorizada.
