# Plano anterior — piloto gratuito em três lojas

> **Ordem P1–P6 substituída pelo [plano em duas fases](pilot-two-phases.md), ADR0020.**
> Primeiro PostgreSQL/API/Dash e publicação; depois extração/recepção e validação.
> Documento histórico: a gratuidade foi substituída pelo plano **Essencial**,
> com CNPJ obrigatório por loja, não por rede, e fuso America/Sao_Paulo confirmado
> para as três lojas ([ADR0028](../adr/0028-store-fiscal-identity-and-essential-plan.md)).
> As referências a plano gratuito abaixo não são mais instruções operacionais.

Decisão: [ADR0019](../adr/0019-three-store-sales-pilot.md).

**Objetivo:** instalar o coletor nas lojas e ver vendas reais no Dash, com
segurança e recuperação mínimas, sem concluir toda a plataforma comercial.
As 500 unidades anteriores ficam como backlog; não são o caminho crítico do
piloto. M1 completo e a sequência linear M1 → M8 não são gates desse recorte.

## Arquitetura mínima

```text
Linx Big / MariaDB da loja — somente leitura
  → agente Windows Go (SQLite + Parquet + DPAPI)
  → HTTPS / API Go (identidade do dispositivo + recepção durável)
  → bruto em volume privado + fila River no PostgreSQL
  → worker Go (validação + deduplicação + agregação)
  → PostgreSQL analítico (schema/role por rede)
  → API autenticada → Dash React existente
```

Uma VPS, Caddy, um PostgreSQL com as bases separadas já previstas, API e worker.
Migração/provisionamento são comandos privilegiados isolados, não um daemon
extra obrigatório no piloto. Sem Redis, Kubernetes, object store adicional,
gateway de cobrança ou provedor de e-mail obrigatório. Não construir camada
multicloud: implementar somente os adapters realmente necessários ao piloto.

## Seis entregas, nesta ordem

### P1 — Contrato de vendas e PostgreSQL

- [ ] Fechar o mapeamento mínimo de venda/item, produto, vendedor e loja com as
  evidências autorizadas; confirmar chave, fuso e janela de reconciliação.
- [ ] Criar migrações novas para fato e agregados necessários ao Dash de vendas,
  preservando schemas/roles e histórico de migrações aplicado.
- [ ] Tratar custo desconhecido como NULL; CMV/lucro não bloqueiam vendas nem
  aparecem como zero. Não exigir estoque/metas/fidelidade nesta entrega.

**Pronto quando:** fixtures reproduzem líquido, bruto, desconto, cupons, unidades
e ticket conhecidos, e a conexão de uma rede não lê outra rede.

### P2 — Recepção e tratamento completos

- [ ] Implementar pareamento de uso único, autenticação Ed25519/token e revogação;
  tenant/loja são derivados da credencial, nunca escolhidos pelo arquivo.
- [ ] Receber Parquet diretamente por HTTPS, com limite de tamanho/disco, SHA-256,
  gravação durável sem sobrescrita e identidade de lote estável.
- [ ] Processar pela fila River, validar versão/tipos, guardar erro/quarentena,
  fazer upsert ou reconciliação transacional e recalcular agregados afetados.

**Pronto quando:** reenviar o mesmo lote não duplica vendas; falha entre arquivo,
banco e fila tem retomada verificável; correção na janela altera o agregado certo.
Só confirmar recebimento após persistência durável, não após mero aceite em RAM.
Readiness deve testar o armazenamento realmente configurado para o piloto, sem
exigir Blob Azure nem fingir prontidão quando o armazenamento estiver ausente.
O cursor do agente representa fila local durável, não sucesso presumido no servidor.

### P3 — Agente Windows instalável

- [ ] Implementar leitura MariaDB protegida e paginada, agendamento conservador,
  reconciliação limitada, SQLite/spool persistentes e envio com backoff/idempotência.
- [ ] Proteger senha ERP e chave do dispositivo com DPAPI/ACLs; limitar logs/spool;
  nenhuma porta de entrada ou escrita no ERP.
- [ ] Entregar pacote Windows com instalação assistida do serviço, teste de conexão,
  pareamento interativo, desinstalação e atualização manual versionada.

**Pronto quando:** instala no Windows realmente usado pela loja, reinicia sem
perder a fila e recupera dados após interrupção de rede. Não passar senhas em
argumentos/logs nem desabilitar proteções Windows para instalar. MSI/OTA ficam depois.

### P4 — Dash real de vendas

- [ ] Expor consultas autenticadas de resumo e série por dia, período e lojas
  autorizadas, com última atualização e estados de indisponibilidade verdadeiros.
- [ ] Conectar o Dash existente a bruto, líquido, descontos, cupons, unidades,
  ticket e evolução diária; reutilizar layout/gráficos em vez de redesenhá-los.
- [ ] Manter dados sintéticos isolados e ocultar/desabilitar funções ainda não
  entregues. Não apresentar CMV/lucro/metas/fidelidade como números reais.

**Pronto quando:** a primeira tela de vendas lê exclusivamente a API/PostgreSQL
alimentados pelo pipeline; filtro de loja/período confere e não cruza permissões.
Hoje usa a mesma base de vendas e informa atraso/última coleta, sem prometer tempo
real quando a loja estiver offline. Isso não significa todas as telas da fase 1.

### P5 — Publicação mínima e acesso dos parceiros

- [ ] Preparar Compose de produção e custódia VPS explícita/testada: segredos
  exclusivos/versionados, permissões por processo e nenhum fallback de desenvolvimento.
- [ ] Criar redes/lojas e plano interno gratuito por operação assistida auditada;
  implementar convite/recuperação manual de uso único sem provedor de e-mail,
  mantendo login, MFA vigente, expiração de prova e revogação de sessões.
- [ ] Publicar por release identificada com CI/testes do recorte, HTTPS, PostgreSQL
  privado, logs limitados, observação de erro/disco/fila e backup externo criptografado.

**Pronto quando:** parceiro entra pelo domínio público e vê só suas lojas; teste
negativo de outra rede passa e uma restauração foi demonstrada fora da produção.
Sem reiniciar bootstrap ou trocar senha/passkey do administrador existente.
Plano gratuito não gera cobrança nem fica sujeito a expiração de trial acidental;
configurar isso por fluxo autorizado, não por SQL manual para contornar políticas.

### P6 — Instalação e conferência nas três lojas

- [ ] Instalar e conferir uma loja primeiro, antes de replicar nas outras duas.
- [ ] Comparar totais diários ERP ↔ pipeline ↔ Dash e validar recuperação de fila,
  falta de internet e correções reconciliadas.
- [ ] Instalar as demais lojas e observar sete dias, registrando divergências,
  atrasos e aceite específico do piloto.

**Pronto quando:** três agentes instalados, dados fluindo, totais reconciliados,
acessos isolados e recuperação demonstrada. O aceite é do piloto, não do M1–M8
completo nem da capacidade de 100 lojas/200 usuários/300 dispositivos.

## O que confirmar na preparação, sem inflar o escopo

- Se as lojas forem de parceiros independentes, cada parceiro terá rede/schema
  próprios; não agrupá-los numa rede por conveniência técnica.
- Confirmar Windows/arquitetura, versão ERP, filial física/lógica, fuso, usuário
  MariaDB somente leitura e janela inicial autorizada com o responsável da loja.
- A cópia local continua limitada ao recorte já autorizado: janeiro–abril/2026,
  sem maio. Passar por agente → API → worker → PostgreSQL, sem seed analítico.
  Não presumir que seus IDs representam as lojas parceiras ou autorizar coleta
  em campo apenas porque houve autorização para consultar a cópia restaurada.
- Dimensionar/medir a VPS para esse piloto; não contratar upgrade implicitamente.
  Definir RPO/RTO compatíveis e registrar o risco de um único host antes da abertura.
- Indisponibilidade de ERP, fila cheia, falta de disco ou falha global de storage
  devem ser explícitas; preservar o que já foi recebido e pausar quando necessário.

## Fora do caminho crítico

Cobrança/Pix/boleto; QG completo; CRUD comercial de planos/overrides; autoatendimento
por e-mail; gestão avançada de passkeys; todos os papéis/telas; estoque; CMV/lucro;
metas/fidelidade; MSI/OTA/updater; object store gerenciado; arquitetura multicloud;
ensaio de 300 dispositivos. Nada disso foi marcado como concluído ou eliminado
permanentemente. Segurança do recorte e correção dos valores visíveis continuam gates.

## Estado atual

Há fundação, autenticação, cadastro/provisionamento e layouts aproveitáveis.
O agente ainda é um esqueleto; ingestão/tratamento analítico e Dash real não estão
concluídos. Todas as entregas P1–P6 acima estão pendentes; este documento é ajuste
de prioridade, não implementação, deploy, autorização de acesso real ou medição.
