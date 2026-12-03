# Projeções por processo

Parte do [item 5](pilot-vps-release.md), seguindo
[ADR0022](../adr/0022-native-vps-custody-and-local-backup-staging.md) e o
[pin da chave nativa](production-key-initialization.md).
**Auth e primeira projeção tenant publicadas na VPS em 27/11/2026.**
API real promovida a pilot-dash com três arquivos individualmente read-only,
sem fonte global/credenciais migratórias; [estado atual](pilot-dash-first-tenant.md).
As três lojas já foram conferidas. A [admissão assistida](first-network-admin.md)
já foi publicada, preservando as projeções originais; execução humana e
acesso/navegação do cliente foram aceitos conforme o estado atual vinculado acima.
A [projeção de assinatura de dispositivos](device-signing-custody.md)/ADR0033 é
um incremento independente somente em fonte/fixture: original próprio e pin
público imutável, sem acesso à custódia MFA ou montagem adicional no piloto.

## Operação privilegiada explícita

Dois comandos Linux, sem endpoint HTTP e sem segredo em argumentos/saída:

- `crmfctl custody project-auth --source <arquivo-mestre-original> --directory <NOVO-diretório>`
  exige `APP_ENV=production` e conexão isolada `crmf_migrator` em
  `PROVISION_CONTROL_DATABASE_URL` (preferir serviço libpq não secreto com
  arquivos privados). Recusa fontes DEV/Vault; lê versão/digest do banco e
  valida o envelope original antes de copiar. Nunca gera outra chave.
- `crmfctl custody project-tenants --tenant-id <UUID> [--tenant-id <UUID>] --directory <NOVO-diretório>`
  exige produção e namespace nativo explícito (`TENANT_VPS_CUSTODY_DIR`/`ID`), sem
  fonte Vault/DEV misturada. Aceita 1–100 UUIDs canônicos únicos; não projeta
  automaticamente todas as redes. Metadados/pins vêm de control e senhas apenas
  da custódia nativa correspondente; rede desconhecida, suspensa, pendente ou
  vínculo divergente falha. `crmf_core`/`crmf_auth` não podem executar a exportação.

Os comandos escrevem somente o arquivo privado; stdout contém metadados públicos
como caminho, versão/digest ou UUIDs selecionados, nunca chave/senha. Os eventos
`auth.production_key_projected` e `tenant.credentials_projected` entram no audit
sem segredos. Erro tardio de filesystem/audit/commit pode deixar arquivo publicado:
preservar/inspecionar; não sobrescrever ou declarar sucesso após erro.

## Publicação e entrega ao runtime

`internal/privateprojection` publica só `auth-key.json` ou
`tenant-credentials.json`, até 64 KiB, em diretório **NOVO** 0700 sob pai privado,
absoluto e sem symlink. Usa operações ancoradas em `os.Root`, temp exclusivo,
fsync, hard link sem substituição e sincronização dos diretórios.

Os arquivos ficam 0400, UID/GID **65532:65532**, como a imagem Go atual; o
pai fica com o operador. É uma cópia nova, não hard link do segredo-mestre:
a publicação não muda dono, permissões ou bytes da custódia original.

**Montar somente o arquivo, read-only, no serviço destinatário.** Nunca montar
o diretório global nem entregar credenciais de migração à API/worker comum.
0400 sozinho não basta: o dono poderia executar chmod; o bind mount read-only
e capabilities removidas bloqueiam isso. O UID 10001 da entrada web não é o UID
65532 do backend. Uma mudança de UID exige rever explicitamente este contrato.

O escritor termina os bytes/modo e cria o hard link ainda como operador, antes
de transferir o novo inode para o runtime. Isso evita precisar de FOWNER ou
burlar protected_hardlinks; o teste do escritor root usa somente CHOWN. O
serviço não é iniciado/montado automaticamente antes da confirmação da operação.

Uma projeção é um snapshot explícito, não uma sincronização/rotação automática.
O manager continua resolvendo sessão, rede/status e pins atuais em cada acesso;
uma projeção não concede acesso por si só nem permite escolher schema pelo HTTP.

## Provas executadas

- Go completo, CLI, lint sem issues e auditorias de dependências passaram.
- Publisher Linux: pai privado, symlink, nome restrito, cancelamento, arquivo
  completo/privado, recusa de substituição e 8 concorrentes → só 1 publicação.
- PostgreSQL descartável, UID 65532, sem rede, root filesystem read-only e
  capabilities removidas: chave projetada igual à original e ao pin do banco;
  chave de outro banco recusada; reprojeção do original recuperado sem regenerar;
  runtime role sem exportação; só a rede selecionada presente; rede suspensa
  recusada e auditoria confirmada. Regressões auth/HTTP/HTTPS/PG passaram; os
  testes opcionais Mailpit não foram executados neste harness PostgreSQL.
- **Dois containers reais**, sem rede, usando volume sintético novo: escritor
  root com CHOWN publica; runtime UID 65532 com capabilities removidas lê somente
  o arquivo montado read-only. Tentativas de chmod/escrita falham e o diretório
  global não existe no container. O volume de fixture foi removido ao final.
- O primeiro teste de escritor mínimo falhou pela transferência de propriedade
  antes de chmod/link; a ordem foi corrigida, sem adicionar FOWNER nem relaxar
  permissões. A evidência red foi preservada.

Logs privados `.tools/vps-projections-{go,regressions,publisher,mount,mount-red,lint,python,security}.log`.
A imagem `tests/integration/Dockerfile.postgres-projections` é só fixture local;
não é imagem de produção nem prova de capacidade da VPS.

## Limites / próximos passos

Isto comprova geração das projeções e seu isolamento de filesystem em fixtures.
A reprojeção dos originais **não é restauração de bancos nem do conjunto completo**.
Backup/recuperação coordenada de bancos + chaves + credenciais, cópia externa
do conjunto e restauração completa ficam no **item 10, último da Fase 2** do
[plano ativo](pilot-two-phases.md). O item 5 segue com proteção básica de chaves/
backups e o restante da publicação. PG privado, chave MFA/pin, namespace,
projeções auth/tenant e cópias básicas reais já existem. A API pilot-dash carregou
a projeção selecionada e as três lojas foram conferidas; faltam acesso de cliente e aceite Dash. RPO/RTO e risco do host único ainda não
foram aceitos. Nenhuma fonte DEV foi promovida e nenhuma chave privada do
operador foi aberta ou copiada para os testes.
