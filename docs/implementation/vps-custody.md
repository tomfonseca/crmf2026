# Custódia nativa VPS — implementação em andamento

Decisão: [ADR0022](../adr/0022-native-vps-custody-and-local-backup-staging.md).
[Publicação do piloto](pilot-vps-release.md). Código testado não equivale a
segredos criados ou serviços implantados na VPS. Estado real posterior em
27/11/2026: [PG/custódia parcialmente instalados](pilot-vps-installation.md),
com originais e cópias criptografadas básicas; não reinicializar.

## Chave de autenticação — leitor implementado/testado localmente

Opt-in explícito: `APP_ENV=production`, `AUTH_ENABLED=true`,
`AUTH_KEY_PROJECTION_FILE` absoluto, `AUTH_KEY_VERSION` UUID canônico não nulo e
`AUTH_KEY_SHA256` hexadecimal minúsculo de 64 caracteres, fixado separadamente.
O digest é do material decodificado de 32 bytes, não do arquivo JSON. O
[gerador privilegiado](production-key-initialization.md) passou nos testes locais;
as [projeções assistidas](runtime-projections.md) também passaram em fixtures
Linux/PostgreSQL e mount read-only real. Chave MFA/pin e projeção auth foram
aplicados na VPS; recuperação completa e mounts da API ainda pendem.
O startup nativo agora também exige o pin imutável da migração control 00022.

A projeção JSON tem exatamente três campos: `purpose` = `crmf-auth-mfa-v1`,
`version` = versão fixada e `key` = base64 canônico de 32 bytes. O leitor exige
Linux, arquivo regular privado (sem permissões para grupo/outros), no máximo
1024 bytes e identidade Lstat/open consistente. Rejeita symlink, duplicação de
campos, campos desconhecidos, JSON extra, propósito/versão/digest incorretos,
cancelamento e material ausente. Não cria nem repara arquivos. O deploy ainda
deve montar somente esse arquivo em volume **read-only**, com diretórios privados.

As três fontes são mutuamente exclusivas: projeção VPS, Vault versionado com
managed identity ou arquivo legado estritamente DEV. `AUTH_KEY_FILE` continua
proibido em produção; não há fallback para CLI/default credential, Vault ou
arquivo local após falha. Mailpit segue proibido em produção. A configuração do
backend continua exigindo origens HTTPS próprias por realm.

Testes nativos de configuração/legado passaram; os casos positivos, permissões,
symlink e corrupção do novo leitor foram executados em container Linux local
sem rede, UID 65532, read-only root e capabilities removidas, junto das regressões
Vault/DEV. Logs privados: `.tools/vps-custody-auth-{red,green,linux}.log`.
Nenhuma chave original foi lida, copiada, recriada ou alterada.

## Credenciais do provisioner — adapter implementado/testado localmente

`TENANT_VPS_CUSTODY_DIR` e `TENANT_VPS_CUSTODY_ID` selecionam exclusivamente a
custódia Linux de produção; não podem coexistir com Vault ou diretório DEV.
`InitializeNativeCustody` é uma operação privilegiada explícita: aceita somente
um diretório NOVO sob pai privado, publica namespace exclusivo e sincroniza
arquivos/diretórios. Não adota diretório existente, mesmo vazio. O comando
`crmfctl custody init-tenants` foi implementado/testado localmente e executado
na VPS nova, sem tenants fictícios. `tenant provision` usa agora o seletor único de fontes.

`NewNativeFiles` só abre diretório já inicializado com namespace fixado. Cada
segredo vincula propósito, namespace, tenant UUID, slug e versão UUID; outro
vínculo, JSON duplicado/corrompido, symlink, permissões abertas e troca do diretório
falham fechados. `Create` publica arquivo privado completo via hard link sem
substituição, com fsync; oito chamadas concorrentes produziram exatamente uma
criação e sete conflitos. Material danificado nunca é regenerado. Erro de fsync
pode representar escrita já concluída: inspecionar/reabrir via `Get`, não apagar.

A API continua usando apenas a projeção read-only já existente, não este writer.
Nenhuma pasta global foi montada na API. O formato nativo tem namespace próprio e
não promove/adota os arquivos de desenvolvimento. Testes Linux isolados passaram;
o primeiro red detectou o pai de fixture criado por `testing.T.TempDir` com modo
0755 sob umask 022: a fixture passou a preparar 0700, mantendo a recusa no código.
Logs privados: `.tools/vps-custody-native-{unit,linux,linux-red}.log`.

## Perfil de runtime/readiness — implementado/testado localmente

[ADR0023](../adr/0023-explicit-read-only-pilot-runtime.md):
`RUNTIME_PROFILE=pilot-dash` exige explicitamente `APP_ENV=production`, autenticação
habilitada com projeção VPS fixada e `DASH_CREDENTIALS_FILE` absoluto. Nesse recorte
sem ingestão, Blob não é uma dependência aplicável; sua configuração misturada é
rejeitada em vez de receber um probe falso. O perfil foundation padrão mantém
sua configuração e probe reais, inclusive falha quando a dependência não responde.
O modo worker é recusado no perfil pilot-dash antes de abrir pools.

Continuam reais as verificações dos bancos de controle/analytics e autenticação;
a projeção é validada no startup e cada tenant é resolvido/verificado ao acessar
o relatório. Isso não certifica todos os tenants, ingestão ou aceite público.
Go unitário completo, lint e integrações PostgreSQL/HTTPS passaram. Logs privados:
`.tools/vps-runtime-{unit,lint}.log`, `.tools/vps-custody-{integration,https}.log`.
Compose, mounts reais e publicação continuam pendentes.

## Identidade de recuperação — prova humana concluída

O assistente PowerShell `scripts/prepare_backup_key.ps1` prepara uma identidade
Ed25519 NOVA e dedicada, com frase secreta digitada/confirmada pelo operador no
prompt mascarado do ssh-keygen. Não usa argumentos/env para senha, não modifica
SSH/admin/MFA existentes, não instala a chave em authorized_keys e não a adiciona
ao agent. O diretório novo no PC tem ACL restrita ao usuário antes da geração.
Se já existe material, interrompe sem sobrescrever; chave sem frase não é ativada.

A identidade privada criptografada fica em `%USERPROFILE%\\.crmf-backup-recovery`;
somente o destinatário PÚBLICO é copiado para `.tools/pilot/backup-recipient.pub`.
O formato de destinatário SSH Ed25519 é suportado pelo padrão/ferramenta age,
conforme a [documentação primária](https://github.com/FiloSottile/age#ssh-keys).
O [módulo de backups criptografados](encrypted-backups.md) agora passou no teste
pg_dump/age/pg_restore em Linux descartável com chave sintética. A chave pública
REAL foi conferida, sem abrir a privada pelo agente. O operador executou o
helper `scripts/verify_backup_recovery.ps1`; o registro público foi comparado ao
probe em 27/11/2026. Material básico criptografado já existe na VPS;
restauração do conjunto de produção continua pendente.

O operador informou a criação e o destinatário público foi validado. O
assistente **não foi executado pelo agente** e a privada não foi aberta:
frase de recuperação só pode ser usada pelo operador, fora do chat. Preservar
identidade e frase independentemente do host; perdê-las pode tornar os backups
irrecuperáveis. Não enviar o arquivo privado, mesmo criptografado, para o chat
ou para a VPS. Os arquivos de backup continuam no destino VPS definido pelo usuário.

## Próximos recortes

- Preservar chave/namespace reais já inicializados; veja
  [geração exclusiva e pin no banco](production-key-initialization.md).
- Aplicar os comandos de [projeção explícita](runtime-projections.md) já testados
  localmente, preservando chaves e proteção básica de backups.
- Recuperação coordenada do conjunto completo: **item 10, último da Fase 2** do
  [plano ativo](pilot-two-phases.md), reordenado pelo operador.
- Concluir API/mounts com o Compose/orçamento já aplicados ao PostgreSQL.
- Instalação/mounts/permissões reais na VPS e restauração com os materiais corretos.
