# Planejamento — produção inicial em VPS

> **Ordem de execução substituída pelo [piloto em duas fases](pilot-two-phases.md), ADR0020.**
> ADR0019 reduz a primeira entrega a três lojas gratuitas e Dash real de vendas,
> com upload HTTPS direto e operação assistida; os fornecedores e automações
> descritos neste plano completo não são pré-requisitos do piloto.

Decisão: [ADR0018](../adr/0018-vps-first-production-strategy.md).
Execução granular: [lista da fase 1](phase1-checklist.md).

## Destino e capacidade

- Versão inicial na VPS HostGator. AWS ou GCP serão avaliadas após o marco de
  200 usuários, ou antes se capacidade, segurança, disponibilidade ou custos
  justificarem. Definir cadastrados versus simultâneos antes do dimensionamento.
- O último inventário da VPS de homologação registrou 1 vCPU, 2 GB, sem swap.
  Isso não certifica estado atual nem capacidade para clientes em produção.
- Piloto de referência: 3 lojas e carga medida. A sugestão de 8 vCPU/32 GB e
  300–500 GB SSD/NVMe para estudar 100 lojas é hipótese de dimensionamento,
  não compra aprovada, obrigação do MVP ou capacidade comprovada.
- Quantidade de lojas, itens/dia, histórico, concorrência, I/O, filas e backups
  entram no ensaio. Os critérios funcionais M0–M8 e de isolamento permanecem.

## Arquitetura alvo

- Caddy serve SPAs compiladas e faz proxy HTTPS à API privada.
- API, worker e provisioner são processos distintos com credenciais mínimas.
- PostgreSQL de controle e analytics conserva bases, schemas e roles isolados.
  Limitar conexões globalmente, além do limite por tenant.
- Custódia de produção: modelo nativo VPS aprovado no
  [ADR0022](../adr/0022-native-vps-custody-and-local-backup-staging.md), com versões
  fixadas e permissão por processo; adapters, backup e recuperação ainda pendentes.
- Armazenamento de objetos conserva bruto imutável, prefixo definido pelo
  servidor e URLs temporárias assinadas, restritas ao objeto/método/TTL/HTTPS.
  O fornecedor/local de armazenamento é decisão pendente; não aprovar S3,
  MinIO, disco local ou qualquer serviço pago implicitamente.
- E-mail usa provedor transacional selecionado, domínio verificado e adapter
  substituível. Mailpit continua exclusivo de desenvolvimento descartável.
- Backups inicialmente em pasta privada na VPS, com
  [download pelo app solicitado](backup-download.md). Cópia externa continua
  necessária: arquivo no mesmo host ou download apenas planejado não a comprovam;
  snapshots não substituem restauração.
- Telemetria OpenTelemetry e logs estruturados não dependem de Azure Monitor.
- Single VPS é ponto único de falha: RPO, RTO e risco precisam de aceite;
  separar processos não é alta disponibilidade.

## Mudança de estratégia não é mudança automática do código

Os [adapters explícitos de custódia VPS](vps-custody.md) e o perfil de leitura
pilot-dash foram implementados/testados localmente, preservando as fontes e os
guards Azure/DEV. O processo auth-mail continua DEV/sem provedor de produção;
comandos assistidos, mounts, banco, recuperação e aceite público ainda estão
pendentes. Esses recortes não são implantação: a API pública permanece em
manutenção, com dados e volumes TLS existentes preservados.

Criação de convites (53) e quota (54) seguem comprovadas somente localmente.
O bloqueio de depender especificamente de ACS/Azure foi retirado do plano;
provedor de e-mail, domínio, custódia e aceite público continuam pendentes.
Pode-se implementar e testar o fluxo descartável local sem provisionar cloud;
nenhum envio real, custo ou mudança DNS fica autorizado por este documento.

## Ordem anterior do produto completo — não executar como gate do piloto

1. Continuar 55–63 localmente, com Mailpit e identidades descartáveis, sem
   confundir testes locais com entrega pública ou recriar o operador existente.
2. Concluir a implementação/testes locais das demais rotinas M1 (inclusive
   passkeys, assinatura e autorização). Não encerrar os gates públicos 43–46
   nem o aceite 89 antes dos adapters e da validação pública adiante.
3. Definir capacidade/risco (382–391), custódia (310, 392–402), provedor de e-mail
   (326, 403–410) e armazenamento (317–320, 411–419).
4. Implementar adapters e configuração de produção, mantendo guards existentes
   até que a substituição segura seja comprovada.
5. Preparar release, banco, redes e processos privados (309–336, 420–432,
   451–468). Antes de abrir a entrada, CI deve passar na revisão realmente
   publicada; validar migrações, backup prévio, cookies, CORS e proxies.
6. Demonstrar backup/restauração e barreiras de produção antes de abrir a
   janela controlada de validação pública (335, 491–500).
7. Abrir a entrada pública em procedimento controlado, concluir os testes
   públicos (433–435, 467) e só então registrar os aceites correspondentes. Funcionalidades
   futuras permanecem indisponíveis, sem mocks ou respostas de sucesso fictícias.
   Falha em pré-requisito mantém manutenção; falha na validação pública retorna
   a manutenção sem apagar dados ou certificados.
8. Seguir M2 → M3 → M4 → M5 → M6 → M7 → M8, sem antecipar ingestão/indicadores
   não implementados. Atualizar a capacidade por ensaios 436–439.
9. Avaliar custos/arquitetura futura (440–443); executar eventual migração
   444–450 somente após decisão e autorização próprias.

Os desdobramentos 469–490 se executam junto de seus módulos M2–M8, não após a
migração futura: separam mapeadores, agregados, assinatura, métricas e runbooks.

As unidades são referenciadas por IDs estáveis, não obrigam execução numérica:
por exemplo, a release privada depende da custódia mesmo com ID maior. A spec
mantém os gates de cada marco; somente o aceite M0 anterior possui suas
ressalvas explícitas. Itens 10–12 continuam ignorados, sem merges automáticos.

## Limites de segurança preservados

Sem cópia de `.tools/local-secrets/mfa.key`, volume de credenciais de tenants,
dados de teste ou ERP para produção; sem novo bootstrap/reset/re-enrollment do
administrador atual; sem APP_ENV=development, Vite ou Mailpit públicos. Passkeys
localhost não migram automaticamente para o RP público: definir um procedimento
de acesso de produção autorizado, sem alterar o autenticador local.

Preservar SSH/porta 22022 e recuperação do host até haver substituição revisada;
preservar DNS de e-mail, NS, CAA e volumes ACME. Builds fora da VPS. Somente
80/443 públicos para a aplicação; banco, workers e ferramentas não são públicos.
As migrações aplicadas seguem forward-only. Nenhum recurso será comprado ou
alterado por este ajuste documental.
