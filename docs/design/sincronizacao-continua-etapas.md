# Sincronização contínua — plano de etapas para implementação

Complementa [sincronizacao-continua.md](sincronizacao-continua.md) (desenho e decisões).
Cada etapa é pequena, entrega algo testável e termina em estado verde. **Uma etapa
por vez**; só passa para a próxima depois da revisão técnica.

Specs executáveis da primeira onda (E1, E3, E5, E10, sem pré-requisitos entre si):
[especificacoes/README.md](especificacoes/README.md). Cada agente tem contexto de 270 mil
tokens; cada spec traz orçamento de leitura e ponto de parada.

## Regras para quem implementa

- Nunca fazer deploy na VPS; o push só acontece quando o operador pedir.
- Migrações são **manuais e autorizadas**: escrever e testar a migração, mas não aplicar.
- Não tocar no ERP real, no MariaDB em `E:\crmf\db` nem no contêiner `crmf-local-db-1`.
- Nunca registrar nem exibir senhas. Evidência real do ERP não entra no repositório.
- MSI fica fora deste fluxo.
- Ao terminar cada etapa: `make lint-backend test-backend` e, se tocar na web,
  `make lint-web test-web`; descrever o que mudou, o que foi testado e o que ficou fora.

## Marco 1 — Fundamentos na central e no QG

**E1. Validação do plano (QG/central).** Piso de 10 s e teto em `sync_interval_seconds`;
`history_months` entre 1 e 12; intervalo ≤ 30 s exige o módulo `realtime`. Validar na
API de planos, no banco (migração manual) e nos overrides da assinatura
(`EffectiveLimits`). Aceite: testes de política para cada regra, inclusive o bypass
da UI; mensagens em português na tela Planos.

**E2. Política efetiva para o agente.** (Parte já existe: `app.DeviceConfiguredInterval` é usada em `device_enrollment.go`, `install_preflight.go` e `operational.go`; falta devolver histórico e módulos, e o agente hoje exige `IntervalSeconds >= 60` em `internal/agent/managed/state.go:113`, o que a E13 precisa baixar para 10.) Endpoint autenticado do dispositivo devolve
`interval_seconds`, `history_from` (hoje − meses), módulos e `server_time`. Sem
política válida (tenant suspenso, sem assinatura) o agente não sincroniza.
Aceite: testes de integração com dois tenants e planos diferentes.

**E3. Registro de tentativas e falhas.** Migração `core.raw_reception_events` (a tabela `core.raw_reception_attempts` já existe e é só o contador de 120 ops/min; não alterar) (lote/requisição,
dispositivo, etapa, resultado, código curto, instante, duração; sem payload). O
receptor grava reserva, upload, processamento e recusas. Aceite: teste forçando hash
divergente e janela fora do histórico.

**E4. QG: situação e frescor.** `/v1/hq/batches` devolve tentativas e estados
`failed`/`stalled`; o Monitor de envios mostra Falhou, Parado e "há N s" por loja.
Aceite: testes de componente e Playwright (1440 e 360 px).

## Marco 2 — Modelo delta na central

**E5. Contrato v2 do anúncio.** Campos `mode` (`delta`|`snapshot`), `watermark_from/to`,
`row_hash` por linha no Parquet; compatível com v1. Aceite: testes de contrato e de
compatibilidade com o agente atual.

**E6. Fatos por linha com upsert idempotente.** Tabela de fatos por `(loja, movment_id)`
com hash de versão e histórico mínimo de mudança (migração manual). Aceite: replay
10×, lotes sobrepostos e fora de ordem dão o mesmo estado final (testes de
propriedade).

**E7. Janela por histórico do plano.** A central recusa dia/linha fora de
`history_from`. Reduzir de plano **não apaga** dados já recebidos. Aceite: testes com
plano de 6 e de 12 meses.

**E8. Caminho curto.** (Exigência da revisão da E06: `ApplyRows` é "última aplicada vence"; a E08 precisa aplicar cada lote **uma única vez** por `batch_id` e impedir que um lote mais antigo que o último aplicado à loja sobrescreva versões mais novas — por exemplo, sequência de captura no anúncio v2 ou marca-d'água monotônica por loja.) `POST /v1/batches/inline` (≤ 256 KiB, hash e Idempotency-Key no
cabeçalho): reserva, conteúdo, processamento e recibo numa transação. TTL para
reservas órfãs do caminho longo. Aceite: repetir a mesma chamada 100× não duplica.

## Marco 3 — Agente contínuo

**E9. Token em cache e retry seguro.** Reaproveitar o token até perto de expirar;
retry com backoff e teto só para `POST` com a mesma Idempotency-Key e `PUT`/inline com
o mesmo hash (autorizado). Estados sem identidade provada continuam parando.
Aceite: testes de queda de rede no meio do envio (sem duplicar, sem perder).

**E10. Leitura incremental no ERP.** Probe `MAX(movment_id)` pela PK e leitura
`filial_id=? AND movment_id>?-K` com `FORCE INDEX (PRIMARY)`, sobreposição de K IDs.
Aceite: testes contra o MariaDB nativo de laboratório; EXPLAIN registrado.

**E11. Checksum e blocos.** (Restrição vinda da revisão da E10: `Probe` e `ReadDelta` abrem cada um uma conexão e rodam o preflight completo em `information_schema`; no ciclo, probe + delta + checksum devem sair de **uma única sessão de leitura** (`ReadCycle`), com o preflight pesado cacheado por alguns minutos.) Checksum de D0 por ciclo (contagem, soma, hash agregado
dos estados) e por bloco de hora; reenviar só os blocos que mudaram. Aceite: alterar,
cancelar e inserir linha atrasada no ERP de teste; a central converge em um ciclo.

**E12. Marca-d'água e ciclo contínuo.** Marca persistida por loja, avançada só com
recibo positivo; single-flight; sem lote vazio (heartbeat leva a marca). Substitui
`cycle-arm` como caminho principal (que vira modo de diagnóstico). Aceite: serviço
ligado por 1 h no laboratório com inserções simuladas; tudo chega à central.

**E13. Intervalo vindo da política.** O laço usa o intervalo efetivo (E2); mudança de
plano vale em até um ciclo. Aceite: trocar o plano no QG muda o ritmo do agente.

## Marco 4 — Reparo, histórico e cadastros

**E14. Verificação D-1…D-7 e 12 meses.** D-1…D-7 a cada minuto; 12 meses por dia de
hora em hora, fora do ciclo. Divergência dispara reparo do dia. Aceite: teste de
divergência em dia antigo.

**E15. Reparo por geração.** Reenvio do dia como geração completa, troca atômica na
central, geração anterior retida por N dias. Exclusão física só por geração completa.
Aceite: linha apagada no ERP some só após geração verificada.

**E16. Backfill do histórico.** Do mais recente ao mais antigo, até `history_from`, em
partes de até 5.000 linhas, K dias por hora por loja, hot sempre vence. Aceite: loja de
laboratório com 12 meses carregada e conferida mês a mês com SQL independente.

**E17. Cadastros.** Produtos, grupos e vendedores por snapshot paginado por PK,
versionado por hash. Aceite: o Dash mostra nomes reais.

## Marco 5 — Capacidade, Dash e aceite

**E18. Capacidade da central.** Compactar mini-lotes em Parquet diário; retenção;
revisar limites de reservas, registro e operações por minuto; agregados incrementais
para o Dash. Aceite: simulação de lojas × ciclo de 10 s com backfill concorrente.

**E19. Dash em quase tempo real.** Atualização automática (polling ou SSE) no ritmo do
plano; histórico e nomes reais. Aceite: venda inserida no ERP de teste aparece na tela
dentro do ciclo.

**E20. Aceite final.** 24 h simuladas, depois 7 dias nas 3 lojas piloto; caos (cortar
rede, matar serviço, reiniciar máquina e MariaDB, disco cheio); conferência contínua
contra SQL do ERP; zero duplicata e zero perda.

## Dependências

E1 → E2 → E13. E3 → E4. E5 → E6 → E7 → E8 → E9 → E12. E10 → E11 → E12.
E12 → E14 → E15. E7 → E16. E6 → E17. E18 em paralelo desde E8. E19 depois de E6 e E18.
E20 por último.

## Revisão técnica de cada etapa (checklist do líder)

1. Escopo cumprido, sem extras; arquivos tocados conferem com o previsto.
2. Testes novos cobrem o caso feliz, o limite e a falha; nenhum teste removido.
3. Nenhuma credencial, dado real ou migração aplicada; mensagens sem vazar segredo.
4. Compatibilidade com agentes e centrais já instalados (anúncio v1).
5. Lint, testes e build verdes; documentação da etapa atualizada.
