# Assinatura de dispositivos — original, cópia cifrada, pin e projeção

[ADR0033](../adr/0033-independent-device-signing-custody.md),
[protocolo isolado](device-authentication.md), [projeções](runtime-projections.md).
Progresso: [issue #44](https://github.com/tomfonseca/crmf2026/issues/44).
O incremento original foi implementado/testado **somente no fonte e em fixture
descartável**, sem chave real ou publicação naquela etapa. Atualização:
[suporte central publicado em 2026-11-30](central-device-support.md), com primeira
custódia independente, preservação cifrada, pin e projeção; custódia MFA anterior
inalterada e nenhum dispositivo criado. O snapshot novo não conclui instalação
Windows, mapeamento/extração/ingestão ou recuperação coordenada do conjunto:
item 10 continua por último.

## Material e fronteiras

`internal/devicesigning` gera seed Ed25519 independente (CSPRNG, 32 bytes) e UUID
aleatório explícito. O envelope nativo contém **somente** purpose
`crmf-device-session-signing-v1`, version canônica e seed base64 padrão canônico.
Não aceita key/MFA, release, segredo DEV, chave do agente, Vault/latest, adoção,
rotação, reparo ou caminhos alternativos. Não imprimir envelope, chave ou DTOs.
Buffers mutáveis são limpos; strings temporárias/GC não têm zeroização garantida:
isolamento, ausência de core dumps e custódia do host permanecem necessários.

Migration **00027** cria `core.device_signing_custody`: singleton, versão e chave
**pública**, jamais seed/privada. Core tem só SELECT; auth não recebe essa tabela.
Update/delete/truncate são recusados inclusive ao owner. Inicialização exige
`crmf_migrator` isolado não superuser, pin ausente e plano de dispositivos vazio:
sem dispositivos (inclusive revogados), tentativas, desafios, sessões, códigos
consumidos ou auditoria de device. Não inspeciona/adota/resetta a custódia humana.
Locks NOWAIT são específicos do pin/estado de dispositivos, não um lock global
compartilhado com operadores de outras custódias. Rotação/recuperação demanda
migração explícita futura, nunca apagar pin/estado para passar na guarda.

## Operadores explícitos

`crmfctl custody init-device-signing --directory <NOVA pasta privada>
--recipient-file <pública SSH Ed25519> --recipient-fingerprint <fingerprint público>`
exige APP_ENV=production, URL do migrator isolado e Linux UID/GID 0. Não forneça senha
na URL/argv/env: use a projeção pgpass individual do operador. Nenhuma chave bruta
é aceita por flags/env. A fingerprint é conferida antes de produzir material.
Pai privado root:root 0700, caminho absoluto canônico sem symlinks e diretório
novo; o operador não usa pastas DEV nem tenta novamente automaticamente.

A transação reserva o pin sem commit, publica primeiro uma cópia age completa em
`encrypted/` com manifest/digest conferidos, depois original root:root 0400 e
fsync de arquivo/diretórios, e só então commita pin + `device_signing.initialized`.
Saída contém somente versão, SHA256 **da pública**, caminho e manifest cifrado.
Falha/timeout em qualquer estágio é estado incerto: preservar tudo, conferir
DB/artefatos originais por canal privilegiado e **não tentar outro diretório ou
nova chave**. Não há procedimento automático de recuperação/rekey.

`crmfctl custody project-device-signing --source <original pinado>
--directory <NOVA pasta privada>` lê pin no banco, valida exclusivamente o
original root:root 0400 e publica `device-signing.json` UID/GID 65532, modo 0400,
com `device_signing.projected` auditado. Só monta-se esse arquivo **read-only**,
nunca pasta de originais, backups, migrator ou pgpass do operador no runtime.
Se a auditoria/commit falhar após publicação, o arquivo é preservado e a mesma
pasta não pode ser sobrescrita. Modo 0400 não substitui bind read-only.

Cópia age básica no mesmo host não comprova cópia externa, restore coordenado,
RPO/RTO, perda do host ou sucesso com destinatário humano real. A privada de
recuperação não é pedida/carregada pelo operador. Teste de decriptação aqui usa
apenas identidade sintética descartável.

## Configuração fechada e leitor de runtime

`config.LoadDeviceSigning` é capacidade standalone explícita. Exige produção,
`DEVICE_SIGNING_PROJECTION_FILE` absoluto/canônico, `DEVICE_SIGNING_VERSION` UUID
canônico não nulo e `DEVICE_SIGNING_PUBLIC_SHA256` hexadecimal minúsculo exato.
Configuração parcial, seed/key/file alternativos, Vault e activation flag são
recusados sem ecoar valores. Não lê ambiente ou arquivos implicitamente.

`deviceauth.NewPinnedSigner(ctx, corePool, config)` combina papel core restrito
(sem atributos privilegiados nem membership de outros roles),
configuração e pin DB com o arquivo antes de construir/clonar `NewSigner`.
Leitor Linux UID65532 exige arquivo regular 0400, UID/GID65532, link único, limite
1024 bytes, sem symlink de arquivo/ancestral, identidade Lstat/fstat coerente,
JSON exato sem duplicatas/null/campos extras/trailing, propósito/versão e pública
derivada correspondentes ao digest e ao pin. O original root não é uma projeção.
O wrapper limpa sua cópia da privada; não gera ou carrega substituta.

**`config.Load` recusa qualquer variável desse propósito nos perfis foundation,
pilot-control e pilot-dash**, inclusive `DEVICE_AUTH_ENABLED=false`: configuração
reservada não é silenciosamente ignorada nem habilita uma superfície pela metade.
O comando explícito `server devices` usa `LoadRuntime` e o pin antes de construir
o signer; os perfis humanos não ganham essas rotas implicitamente. O
[ingresso isolado](device-ingress.md) aplica budgets/concorrência e deadlines.
O listener/gateway foi publicado para identidade/presença, incluindo a
[confirmação positiva de matrícula incerta](device-pair-state.md), sem matrícula
real nesta publicação. Isso não habilita recepção de lotes nem comprova o ciclo
instalado ou recuperação de uma matrícula incerta real. A
[limpeza agendada](device-maintenance.md) existe em fonte/fixtures, sem wiring
automático no servidor ou migração persistente. A gestão
QG foi publicada no fluxo assistido do snapshot referido acima; aceite autenticado
e operação do agente continuam separados.

## Testes reproduzíveis

Compilar `internal/devicesigning` com `-tags=integration`; sem
CRMF_DEVICE_KEY_TEST=1, PGHOST exato e marker de cluster conferido antes de migrar,
a suíte não opera. Harness `tests/integration/device-signing.sh INIT_SQL ROLES_SQL`
cria PG socket-only como UID999 em container descartável sem rede externa;
rootfs read-only, tmpfs e recursos limitados, cap-drop ALL com somente CHOWN para
a etapa de projeção. O runner invoca o mesmo binário separadamente como root e
UID65532, sem su, setuid, leitura de credenciais reais ou privilégios extras.

Prova: quatro inicializadores concorrentes/um vencedor, preservação cifrada com
decriptação sintética exata, custódia humana sintética inalterada, recusa de estado
prévio/reinicialização/replacement, ACLs/pin imutável, original não alterado,
source com purpose errado/symlink/hardlink, auditoria falha após publicação com
retenção, runtime sob papel/UID corretos, prova Ed25519 contra a pública pinada,
roles/versão/digest/envelopes/modos/links/cancelamento inválidos recusados.
A fixture libera travessia/leitura **apenas da pasta de projeção sintética** para
emular /run/secrets; não é prova de bind mount read-only, ingresso, capacidade,
ERP, instalação de agente ou recuperação da produção.
