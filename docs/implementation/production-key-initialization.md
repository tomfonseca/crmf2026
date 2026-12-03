# Inicialização assistida de custódia

[ADR0025](../adr/0025-fresh-database-production-key-pin.md),
[custódia VPS](vps-custody.md) e [publicação do piloto](pilot-vps-release.md).
**Testados localmente e executados na VPS nova em 27/11/2026:** controle 00022,
chave original/pin e namespace tenant, com cópias criptografadas básicas.
Ver [estado real da instalação](pilot-vps-installation.md); não repetir inicialização.
Não executar contra o ambiente local existente nem copiar sua chave MFA.

## Comandos implementados

- `crmfctl custody init-auth --directory <NOVO-diretório-absoluto>`:
  Linux, `APP_ENV=production`, pai privado e role `crmf_migrator` isolado via
  `PROVISION_CONTROL_DATABASE_URL`. Recusa qualquer fonte/pin AUTH já configurado;
  não carrega nem substitui arquivos legados. A conexão pode ser um serviço libpq
  não secreto (`service=crmf_operator_control`) com arquivos privados de serviço/
  senha previamente instalados, nunca senha/URL secreta em argumentos ou env.
- `crmfctl custody init-tenants --directory <NOVO-diretório-absoluto>`:
  inicializa uma única pasta/namespace nativo; recusa fontes tenant já configuradas
  e diretórios existentes, mesmo vazios. Retorna apenas path/namespace públicos.
- `crmfctl tenant provision` agora usa o seletor único de custódia já testado,
  incluindo a fonte nativa de produção explícita. Não muda limites nem cria plano,
  loja, usuário, sessão ou identidade de ERP automaticamente.

Não são comandos de login HTTP ou capacidades de administradores do app.
Executar sempre em processo privilegiado separado, sem credencial de
migração nem diretório global gravável no container da API/worker comum.

**Ordem obrigatória:** banco novo autorizado → migração 00022 →
inicialização MFA → preservação/cópia criptografada básica da chave e projeções
verificadas → bootstrap do administrador → enrollment na origem pública.
O ensaio coordenado de recuperação do conjunto completo foi reordenado para o
item 10 da Fase 2 do [plano ativo](pilot-two-phases.md), sem dispensar a proteção
original da chave. Criar identidade antes da chave faz a inicialização recusar;
não apagar a identidade para reabrir esse caminho.

## Garantias do gerador MFA

1. A migração **control 00022** não gera chaves nem inicializa bancos existentes.
   Cria `auth.production_key_custody` com versão/digest, sem bytes da chave;
   `crmf_auth` tem apenas SELECT. UPDATE/DELETE/TRUNCATE são recusados também pelo
   trigger de imutabilidade; rekey exige procedimento/migração explícitos.
2. Só o migrador pode chamar a função de inicialização. Ela compartilha o lock do
   bootstrap inicial e bloqueia DML de todas as tabelas auth atuais/futuras.
   Qualquer linha — usuário, bootstrap durável, fila anônima, throttle ou outro
   estado — recusa geração. Não depende apenas de contar usuários ou passkeys.
3. Gera 32 bytes aleatórios, UUID e SHA-256; publica `auth-key.json` privado 0400
   em diretório NOVO 0700 usando temp/fsync/hard link sem substituir/directory fsync.
   O arquivo-mestre tem o envelope reconhecido pelo leitor, mas ainda **não é um
   mount de runtime**. [Projeções por processo e mounts read-only](runtime-projections.md)
   passaram nos testes locais; a projeção auth foi publicada na VPS, mas os
   mounts/validação na API e a projeção tenant ainda pendem.
4. Metadados/auditoria de inicialização só são confirmados após a publicação.
   Erro tardio pode deixar arquivo ou commit concluído: preservar tudo, inspecionar
   DB/pins/checksums e recuperar o original. Nunca apagar diretório, trocar destino
   ou gerar outra chave para contornar erro incerto. O CLI não imprime chave.
5. No startup com fonte nativa, a versão/digest configurados precisam coincidir
   com o arquivo E com a linha imutável do banco. Ausência, banco antigo sem 00022
   ou divergência falham antes de abrir o serviço HTTP. Vault/DEV não mudaram.

## Evidência e limites

Go unitário completo, lint, auditorias e testes CLI passaram. Em PostgreSQL 16
**descartável**, sem rede, root filesystem read-only, UID não root/capabilities
removidas: geração válida, envelope/pin, escrita runtime negada, imutabilidade,
recusa de estado existente/futuro, rollback por falha de filesystem e oito
inicializações concorrentes com exatamente uma criação passaram.

As regressões auth, HTTP/HTTPS e PostgreSQL foram executadas em outro cluster
igualmente descartável, com roles sintéticos; nenhuma migração foi aplicada aos
bancos persistentes locais/tenants durante essas regressões. A aplicação posterior
na VPS nova está registrada separadamente. Os testes opcionais Mailpit ficaram
sem execução neste harness. O teste de MariaDB sintético foi executado separado
na fixture local 53306; o ERP real 3307 não foi acessado.

O primeiro harness completo detectou PGPORT herdado por um cluster aninhado: o
fixture passou a fixar explicitamente sua porta/socket, sem mudar guard, timeout
ou asserção de segurança. Uma segunda falha era a ausência de MariaDB no harness
PostgreSQL sem rede; sua verificação foi separada, não removida ou relaxada.
Logs privados `.tools/vps-production-key-{unit,go,linux,regressions,synthetic-mariadb,lint,python,security}.log`;
as falhas anteriores foram preservadas.

A exportação explícita das [projeções](runtime-projections.md) passou nos testes
locais, com UID e mount read-only reais em fixture. Depois foram aplicados na VPS
PG privado, pin/chave MFA original, namespace tenant, projeção auth e cópias age
básicas. A restauração da chave/conjunto de produção não foi executada: o probe
anterior era sintético. Restam projeção tenant, acesso inicial, API e aceite público;
[detalhes](pilot-vps-installation.md).
