# Demanda registrada — download de backups no app

**Identificador: BKPDL-01. Estado: solicitado pelo usuário, não implementado.**
Memória persistente da decisão: [ADR0022](../adr/0022-native-vps-custody-and-local-backup-staging.md).
Integração com o [item 5 do piloto](pilot-two-phases.md) e a
[preparação da VPS](pilot-vps-release.md). Não altera os 500 IDs do backlog.

## Pedido do usuário

- Armazenar os arquivos de backup em uma pasta na própria VPS.
- Ter uma tela no app para baixar esses arquivos.
- Manter a demanda registrada para os próximos incrementos; não declarar a tela
  pronta ou presumir sua implementação porque o armazenamento foi escolhido.

A pasta deve ser privada, fora das raízes estáticas do Caddy e sem listagem
pública. O caminho físico, a rotina e a retenção ainda serão definidos na
implementação. Os arquivos permanecem criptografados; não foi criado diretório
nem gerado backup por este registro.

## Requisitos de segurança para a futura implementação

- Área administrativa, autorização no backend e escopo do artefato: um backup
  global/multirrede exige administrador da plataforma, não apenas administrador
  de rede, suporte ou funcionário. A posição exata da tela e seu layout serão
  definidos antes da implementação visual.
- Autenticação/MFA vigente, confirmação recente para a operação sensível e
  auditoria de quem pediu/baixou qual artefato e quando, sem conteúdo ou segredos.
- Listar metadados como data, tamanho, integridade e disponibilidade reais;
  baixar somente artefatos terminados/verificados, sempre criptografados.
- Servir por HTTPS autenticado, com `no-store`, streaming limitado e nome de
  download seguro; resolver identificadores no servidor, não aceitar caminhos
  físicos/tenant informados pelo cliente. Proteger contra traversal e symlinks.
- Manter chaves de descriptografia e custódia global fora dos downloads do app;
  recuperação das chaves exige procedimento privilegiado separado. A API comum
  não recebe o diretório gravável global de custódia para fornecer arquivos.
- Exibir loading, falta de permissão, ausência de backup, arquivo indisponível e
  falha de download sem converter erro em sucesso. Não persistir catálogo/dados
  sensíveis em localStorage/IndexedDB nem criar URL pública permanente.

## Limite operacional que a tela deve tornar claro

Arquivo na VPS é **cópia local**: perda do host/disco pode eliminar banco e backup
juntos. A tela facilita uma cópia externa manual quando o operador efetivamente
baixa e conserva o arquivo fora da VPS; concluir uma resposta HTTP não prova que
essa cópia foi guardada ou pode ser restaurada.

O requisito de cópia externa e a restauração demonstrada permanecem pendentes,
sem presumir aceite de risco, RPO/RTO, rotina ou contratação de provedor. A escolha
local permite preparar a geração/armazenamento e os adapters, mas não marca o
item 5 como publicado nem substitui as evidências de recuperação.
