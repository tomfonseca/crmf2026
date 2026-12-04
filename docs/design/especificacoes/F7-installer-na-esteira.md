# F7 — instalador na publicação automática

## Decisão

Manter a réplica `installer-v2` com comando `/server devices`. Embora o binário
seja o mesmo, ela tem pgpass/projeção de assinatura somente, sem analytics, raw,
janela de captura ou projeção tenant. Mover as rotas para `devices` ampliaria a
exposição desse processo e exigiria alterar o Caddy instalado. Manter endereço,
rotas e custódia é o menor risco; não há terceira imagem nem build independente.

`compose.installer.yaml` descreve essa réplica isolada, healthcheck exec (imagem
sem shell), limites e imagem `CRMF_API_IMAGE`. O exemplo de CD inclui o serviço
como `runtime`: o receiver fixa o mesmo ID imutável/commit para API, devices e
instalador, espera saúde e reverte cada imagem anterior em falha parcial ou HTTPS.

## Inventário público obrigatório

O bundle adapta o Caddyfile herdado da imagem instalada, sem rede e read-only,
e registra seus upstreams estáticos. O receiver adapta o Caddyfile do edge
**instalado**, exige inventário igual e verifica se cada destino corresponde a
um runtime explicitamente publicado, usando endereços/aliases de seus containers.
A verificação precede load, migrações e troca. Backend omitido, destino desconhecido,
proxy dinâmico ou configuração concorrente bloqueiam a publicação, sem sucesso parcial.
O contrato atual é HTTP interno na porta 8080; outro transporte requer revisão.

O receiver e `cd.json` continuam root-owned e fora do controle de CI. Na futura
instalação autorizada desta versão, o operador deverá conferir nome/projeto/overlays
**reais** da réplica e incluí-la nos grupos aprovados (inclusive se estiver em outro
projeto). O exemplo não é evidência da configuração real. Não há autodiscovery que
adote processos ou altere custódia. Depois dessa habilitação, cada release atualiza
a réplica automaticamente. Nenhum arquivo/configuração da VPS foi alterado aqui.

## Falhas de prevalidate

- 401 `installation_code_rejected`: desconhecido, expirado, usado, revogado ou
  vínculo inválido, sem distinguir existência/expiração.
- 409 `installation_store_unavailable`: destino não elegível, só após prova válida.
- 503 `installation_plan_unavailable`: configuração de plano inválida/indisponível.
- 429 `installation_attempts_limited`: orçamento compartilhado com pair, Retry-After 60.
- 503 `installation_central_unavailable`: falha de infraestrutura/erro desconhecido.

Não altera erros/recibos de observação do updater. O cliente TLS aceita somente
pares conhecidos de status/tipo, sem repetir requisições; títulos remotos nunca
são exibidos. O setup diferencia código recusado, loja, plano, tentativas e central,
e para antes de criar estado ou iniciar serviços. Erro legado/desconhecido vira
central indisponível, não instrução para trocar o código.

## Validação local

- `python scripts/tasks.py lint-backend`: verde.
- `python scripts/tasks.py test-backend`: Go e unittest verdes; testes opt-in externos não solicitados.
- `python scripts/tasks.py build-backend`: verde.
- Testes offline da esteira: bundle a partir do edge, omissão de cada runtime,
  ordem antes de load/migração, healthcheck, mesma imagem, rollback parcial/HTTPS.
- Testes Go: classificação HTTP, transporte TLS real sem retry/títulos remotos,
  setup sem escrita em falha. Integração nova cobre plano 30 s, desconhecido,
  expirado/revogado, plano inválido, loja suspensa e orçamento de tentativas.
- `bash tests/integration/sales-ingestion.sh`: binários Linux de integração
  compilados; execução PostgreSQL **bloqueada** por daemon Docker local ausente.
  Não iniciar serviços nem usar o PostgreSQL/ERP existente como substituto.
- Sem alterações em web, contratos OpenAPI ou SQL; gen/E2E web não aplicáveis.

Leituras extras necessárias: workflow VPS, protocolo central do instalador,
política de lojas/planos, cliente TLS/protocolo, setup e testes vizinhos,
queries geradas de pareamento e harness sales-ingestion/device-auth.
Sem VPS, push, migração real, ERP, MSI ou modificação do Caddy instalado.
