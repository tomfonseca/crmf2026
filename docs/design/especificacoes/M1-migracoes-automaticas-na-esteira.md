# M1 — Migrações aplicadas automaticamente pela esteira de deploy

## Objetivo
Hoje o receptor da VPS (`deploy/vps/receive-release.py`) **recusa** o deploy quando a impressão
digital das migrações muda, e um operador aplica as migrações à mão (janelas 36 e 37A). O
operador decidiu: **as migrações devem ser aplicadas durante a esteira**, sem passo manual.

## Desenho (normativo)
1. **Só migrações aditivas e compatíveis entram no automático.**
   - O manifesto do release (`scripts/vps_release.py`) passa a listar cada arquivo de migração
     (`migrations/<escopo>/<arquivo>.sql`) com seu SHA-256, além da impressão digital atual.
   - A VPS guarda em `/etc/crmf/cd.json` a lista aprovada (`schema_files`). O receptor só segue
     no automático se **todos** os arquivos já aprovados existirem com o **mesmo** hash no release
     e os novos forem **apenas acréscimos** com número maior em cada escopo (`control`, `platform`,
     `tenant`). Arquivo antigo alterado/removido → recusa (como hoje).
   - CI ganha uma checagem estática (teste em `tests/`): migração nova não pode conter `DROP TABLE`,
     `DROP COLUMN`, `RENAME`, `ALTER COLUMN ... TYPE`, `TRUNCATE` ou `DELETE FROM` fora de bloco
     `-- +goose Down`, a menos que o arquivo tenha a marca `-- crmf:manual-migration` na 1ª linha.
     Migração marcada como manual faz o receptor **recusar** o automático (fica no caminho manual).
2. **Ordem no receptor** (sob o lock que já existe), antes de tocar em qualquer serviço:
   a. cópias cifradas `pg_dump` de `crmf_control` e `crmf_analytics` (mesmo padrão `age` dos
      scripts `.tools/deploy/janela-3x`) em pasta nova por release;
   b. hashes das custódias (lista configurável em `cd.json`), conferidos de novo no fim;
   c. `docker image load` do runtime do release (já vem no tar) e conferência da revisão;
   d. **control**: `docker compose … --profile operator run --rm --no-deps -T migrate migrate
      --scope control` com override de imagem para o runtime do release (o grupo `api` de `cd.json`);
   e. **platform**, se houver arquivo novo nesse escopo: idem com `--scope platform`;
   f. **tenant**, se houver arquivo novo: para cada rede `ready` com `schema_version` menor que o
      último número de `tenant/`, rodar o provisionamento idêntico
      (`crmfctl tenant provision --slug … --legal-name … --cnpj … --plan-id …`, valores lidos do
      banco) pelo serviço `operator-root`, com `TENANT_VPS_CUSTODY_DIR/ID` vindos de `cd.json`;
   g. conferir versões (control/platform = último arquivo; cada rede = último tenant) e custódias
      inalteradas; PostgreSQL não reiniciado;
   h. gravar `schema_sha256` e `schema_files` novos em `cd.json` (atômico, root, 0600);
   i. seguir com a ativação normal (imagens, sondas, rollback de imagens se falhar).
   Qualquer falha em a–g → **para antes de trocar serviços**, deixa cópias e log, mensagem curta
   (sem segredo) no stderr; nada de `Down`. A versão em produção continua rodando porque as
   migrações são compatíveis com ela.
3. **Configuração nova em `cd.json`**: `schema_files`, `migrations.operator_env_file`
   (ex.: `/opt/crmf/pilot/control.env`), `migrations.operator_compose_files`,
   `migrations.tenant_custody_id`, `migrations.backup_recipient`, `migrations.age_binary`,
   `migrations.custody_hash_files`, `migrations.backup_root`. Validados em `validate_config`.
   Sem a seção `migrations`, comportamento atual (recusa).

## Fora de escopo
Instalar o receptor novo na VPS (passo único do operador, documentado no runbook), mudar
migrações existentes, `Down`, o MSI.

## Leitura
`deploy/vps/receive-release.py` (232), `scripts/vps_release.py` (48), `tests/test_vps_cd.py` (203),
`.github/workflows/deploy-vps.yml`, `docs/runbooks/vps-continuous-deployment.md`,
`.tools/deploy/janela-37/2-janela-a.sh` (modelo exato dos passos a–h), `deploy/vps/compose.pilot.yaml`
(serviços `migrate` e `operator-root`), `internal/server/tenancy/provision.go` (`reserve`: o que é
"idêntico").

## Testes
`tests/test_vps_cd.py` com executor falso (sem Docker): acréscimo aprovado aplica na ordem
a→i; arquivo antigo alterado recusa; marca manual recusa; falha em cada passo a–g para antes de
trocar serviços e não grava `cd.json`; custódia alterada recusa; rede já na versão não reprovisiona;
`cd.json` sem `migrations` mantém o comportamento atual. Teste da checagem estática de migrações
(destrutivas recusadas, marca manual respeitada, migrações existentes passam).
`python scripts\tasks.py test-backend` verde; o receptor continua compatível com Python 3.10.

## Aceite
Testes verdes; runbook atualizado com o passo único de instalação do receptor novo e o exemplo
de `cd.json`; nenhuma mudança de comportamento quando `migrations` não está configurado.
