# Dash — leitura pessoal das duas telas

[Plano ativo](pilot-two-phases.md), [modelo](../design/dash-data-model.md),
[ADR0021](../adr/0021-personal-dash-read-contract.md).

## Contrato implementado localmente — item 3

- `GET /v1/dash/report?from=YYYY-MM-DD&to=YYYY-MM-DD[&store=UUID]`.
- Datas inclusivas, até 366 dias, anos 2000–2100. Rejeita filtros desconhecidos,
  repetidos, vendedor/schema/rede fornecidos pelo cliente, bearer e corpo no GET.
- Cookie do realm tenant; origem exata, política MFA vigente e autorização viva.
  Sem configuração analítica: 503, nunca demonstração ou lista vazia inventada.
- Plano/módulo `core`, histórico e lojas ativas são reavaliados. Uma loja fora do
  escopo retorna 404. Cada loja informa o recorte efetivo no seu fuso; histórico
  usa subtração de meses com ajuste do último dia, não normalização para março.
- Vínculo pessoal vem exclusivamente do grant `employee` por loja. Administrador
  ou gerente sem esse vínculo recebe `seller_link_missing`, não outro vendedor.
- `user_id` vincula a resposta ao próprio contexto autenticado no browser.
- `metrics`, `series` mensal e `goals` são derivados no servidor com `big.Rat`;
  dinheiro/quantidade/percentual/contagem são strings decimais, não centavos demo.
- Snapshots preservam cobertura, qualidade de vendas, ciclos e validação das
  metas. Sem dataset processado e homologado, não publicar valores de vendas.
- Sem cobertura: `not_received`. Zero exige agregado explícito com cobertura.
  Cobertura completa de meio dia não comprova um dia inteiro. Rollup anterior ao
  processamento da cobertura não satisfaz essa cobertura. `data_as_of` vem dos
  instantes processados, nunca do relógio da requisição.
- CMV requer custo completo e período completo; cupom zero não produz ticket.
  Grupos só produzem indicadores quando conciliam exatamente com o diário do
  vendedor. Não somar cupons entre grupos ou vendedores.
- Metas só entram em indicadores com um candidato validado e ciclo exatamente
  igual ao solicitado. Sem rateio, soma de ciclos sobrepostos ou calendário
  inferido. Ritmo, projeções, comparação entre períodos e média de colegas
  continuam sem base homologada — item 6 da Fase 2 não foi antecipado.
- Grupos são agregados no SQL pelo período, não devolvidos produto a produto.
  Limites explícitos: 100 lojas, 5.000 grupos/metas de grupo por loja, 200 ciclos
  totais por loja e 10.000 grãos no conjunto. Exceder exige reduzir o recorte;
  nunca truncar e anunciar o resultado como completo.
- `export_allowed` deriva do módulo `export`; CSV é apresentação explícita dos
  dados já autorizados, sem nova leitura do ERP, e nunca usa a página visível
  como se fosse todo o resultado filtrado.

## Runtime e custódia

`DASH_CREDENTIALS_FILE` é opcional, exige autenticação habilitada e caminho
absoluto para arquivo JSON privado, montado **somente leitura por processo**.
A lista contém apenas `tenant_id`, `slug`, `version`, `password` dos tenants
explicitamente autorizados nesse runtime. Nunca inserir valores reais em `.env`,
comandos, exemplos versionados ou logs. O leitor verifica identidade/slug/versão,
formato, tamanho, duplicatas de identidade e permissões POSIX; Windows também
exige ACL do operador. Não tem `Create` operacional, fallback ou rotação.

O provisionador permanece separado e conserva a custódia de escrita; preparar a
projeção é procedimento privilegiado explícito, ainda não executado em ambiente
persistente. Os pools continuam verificando role/schema/marker e política viva.
A transação da leitura é read-only; a API não recebe credenciais de migração.
A implementação desse leitor isoladamente **não torna a autenticação ou o deploy
VPS prontos**: adapters de custódia de autenticação/provisionamento, acesso inicial,
backup externo/restauração e aceite público continuam requisitos do item 5.

## Provas locais

- `tests/integration/dashboard_api_test.go`, acoplado aos dois tenants
  descartáveis do teste de provisionamento: login restrito real, mesmos códigos
  em schemas diferentes, isolamento de lojas/colegas, ausência, zero comprovado,
  negativo com quatro casas, custo NULL, estados inválido/não homologado,
  rollup obsoleto, vínculo ausente, módulo e revogação de sessão/identidade.
- `dashboard_metrics_test.go`: exatidão, divisores zero, cobertura de subdia,
  custo parcial, ciclos ambíguos, série sem zero-fill e conciliação dos grupos.
- HTTPS local com autenticação real em `dashboard_integration_test.go`:
  principal vivo, cookie, origem, filtros/corpo, 404/503, lojas e usuário revogados.
- `projected_test.go`: leitor restrito, pinning, corrupção, permissões POSIX
  quando disponíveis, impossibilidade de escrita e cancelamento.
- Go unitário completo, integração tenant focada, HTTPS focado e lint passaram;
  evidências locais em `.tools/dash-api-*.log`. Isso não é CI remoto nem deploy.

Não houve migração persistente, seed analítico, consulta ao ERP ou mudança no
administrador, passkeys, volumes ou chaves existentes.
