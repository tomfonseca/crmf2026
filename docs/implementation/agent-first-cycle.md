# Primeiro ciclo integrado — fonte e fronteiras de execução

## Publicação central posterior — snapshot 2026-11-30

A [central 0.1.4](agent-0.1.4-central.md) foi publicada após autorização expressa,
com pipeline ativo e autorização de captura **desabilitada**. Prontidão e
preservação confirmadas independentemente, sem suíte de testes nem E2E. Novos
agente/updater/MSIs/WPF 0.1.4 foram compilados coerentemente. Posteriormente o
operador autorizou remover a 0.1.0 e instalar limpa a **0.1.4 amd64 via MSI LAB**;
a instalação foi confirmada Manual/Parada, sem configurar/parear/coletar ou executar
o agente. Assinatura foi explicitamente adiada como débito técnico; bootstrap
WPF/publisher continuam bloqueados e não foram usados como atalho.
Não usar o candidato 0.1.3, cujo rótulo de conector era inválido no protocolo.
O ID lógico do mapper continua `linxbig-sold-map/v1`; o `connector_version`
transportável é `linxbig-sold-map-v1`. Não reescrever lotes antigos para adotá-lo.

## Empacotamento posterior

O [candidato 0.1.3](agent-0.1.3-candidate.md) foi posteriormente compilado e
empacotado, sem execução dos binários produzidos ou das suítes de testes, sem
instalação/publicação. Os parágrafos de entrega inicial abaixo registram o estado
anterior ao build; não devem ser interpretados como ausência atual dos artefatos.
A transição 0.1.0 → 0.1.3 foi definida como substituição assistida com preservação,
não implementada como upgrade automático nem autorizada para execução neste PC.

## Estado da entrega inicial de código

Implementação em fonte de **configuração protegida → pareamento → ativação com
opt-in → uma captura → HTTPS autenticado → recepção → processamento → leitura nas
telas existentes**. Não é aceite operacional nem coleta contínua.

Por solicitação do usuário, **não foram executados testes, builds de instalação,
instalação, migrações, publicação, consultas ao ERP ou chamadas à central** nesta
entrega. Houve somente edição/formatação de fonte e regeneração do contrato Go.
A validação funcional fica para o E2E autorizado; não há alegação de CI verde.

A instalação original 0.1.0 e seu journal permanecem intocados. **Ela não contém
estas funcionalidades.** O novo código exige uma release coerente de agente,
updater/MSI e bootstrap, com versão própria. O bootstrap continua recusando
continuação sobre versão diferente; não foi criado upgrade/adoption/reset oculto.
A transição preservada da instalação 0.1.0 tem princípios definidos, mas ainda
exige vínculo com os recibos da versão alvo, implementação operacional e
autorização antes da execução local. Não executar pacotes LAB antigos para tentar essa transição.
As dívidas de assinatura e ciclo de vida Windows continuam em
[windows-agent-technical-debt.md](windows-agent-technical-debt.md); nenhum gate foi
removido ou aprovado nesta entrega.

## Integrações implementadas

- `cmd/server/device_pipeline.go`: opt-in explícito no processo `server devices`.
  Exige em conjunto raiz raw privada existente, projeção privada de credenciais
  tenant e endereço analytics. Ausência completa mantém somente identidade/presença;
  configuração parcial falha. Não cria diretórios, migrações, chaves ou credenciais.
- `tenancy.Manager.ResolveDeviceIngest`: resolve pool restrito e filial pela
  inscrição **pareada**, dispositivo ativo e loja ativos, com tenant/store/device
  exatos. Filial NULL ou não positiva não autoriza. Nunca deriva de código comercial.
- `GET /v1/devices/capture-authorization`: exige janela explícita da central,
  sessão/política atuais e vínculo imutável. Consulta o tenant antes da captura e
  recusa dia já ocupado por lote/fato/agregado/cobertura, inclusive lote assistido.
- Captura local confere filial e data dessa autorização antes de ler linhas de
  negócio. O ciclo também confere trilha e conector e observa o relógio da fonte;
  não usa o relógio Windows como data de negócio.
- Reserva, upload e confirmação continuam preservando bytes/hash/UUID originais.
- `POST /v1/batches/{id}/processing`: lê exclusivamente o lote raw autenticado,
  decodifica com a filial resolvida e importa pelo pool tenant restrito.
- `GET /v1/batches/{id}/processing`: consulta o ledger sem reimportar SQL.
  Recibo raw e `processed` são separados; **nenhum autoriza exclusão**.
- `CRMF_RECEIVED_SALES_LATEST=1`: opt-in da API humana para selecionar o último
  lote processado da loja nas leituras existentes do Dash/QG. Mantém escopo e
  transação somente leitura. Sem esse opt-in, seleção do protótipo permanece igual.
  Sem agregados de venda elegíveis, não fabrica zeros, CMV ou desempenho pessoal.
- WPF aceita perfil assistido sem `download_url` e oferece opt-in **desmarcado**
  para primeiro ciclo, com dia/trilha explícitos na ativação. Sem opt-in, apenas
  ativa o serviço; ativação não é exibida como confirmação de processamento.

## Registro durável local

`managed.ArmCycle` admite apenas spool vazio e cria `cycle/plan.json` uma vez,
vinculado a instalação, SHA da configuração, identidade, dia, trilha e conector.
Não acessa ERP/rede e não inicia serviço. Não existe reset/rearm/substituição.
A pasta torna o estado incompatível com leitura silenciosa por binário antigo.

Para `capture`, `prepare`, `send` e `process`, grava intenção privada sincronizada
antes do efeito e resultado privado separado depois da confirmação. Na retomada:

- resultado positivamente registrado: passa ao próximo estágio sem repetir efeito;
- intenção sem resultado, resultado inválido ou fechamento incerto: interrompe;
- nunca reextrai, repareia, troca UUID ou repete POST/PUT/importação automaticamente;
- processamento incerto: consulta explícita somente leitura, preservando a intenção.

Comandos da **nova release**, não do agente 0.1.0 instalado:

```text
agent cycle-arm --state <estado-protegido> --day <AAAA-MM-DD-autorizado> --track <cold|hot> --connector linxbig-sold-map-v1
agent cycle-once --state <mesmo-estado>
agent cycle-inspect --state <mesmo-estado>
```

São referências de interface, **não instrução para executar agora**. `cycle-arm`
autoriza escrita local; `cycle-once` captura/envia/processa; `cycle-inspect` consulta
apenas o lote originalmente registrado. Se houver intenção sem resultado, preservar
arquivos e investigar: ausência de ledger não autoriza repetir a escrita.
O SCM executa o ciclo armado em seu tick de fila. Sem plano, mantém a fila de lotes
preparados; depois de concluído não cria outro lote automaticamente.

## Configuração candidata de publicação

`deploy/vps/compose.device-pipeline.yaml` é overlay candidato para as camadas
originais, com imagem imutável revisada e bind mounts preexistentes. A publicação
posterior usou overlays mínimos sobre a configuração efetiva preservada, não
aplicação cega desse template.
Manter namespace raw **novo**, separado do lote assistido, UID 65532/modo 0700,
volumes/journals persistentes e projeções somente leitura privadas.

Variáveis do processo devices:

| Variável | Finalidade |
| --- | --- |
| `DEVICE_RAW_ROOT` | Namespace raw privado já preparado |
| `DEVICE_TENANT_CREDENTIALS_FILE` | Projeção tenant restrita, não custódia do provisionador |
| `DEVICE_ANALYTICS_DATABASE_URL` | Endereço-base analytics; pool substitui user pela role tenant e usa sua projeção |
| `DEVICE_CAPTURE_WINDOW_FILE` | Janela explicitamente autorizada, privada, absoluta, JSON canônico |

A projeção de janela tem, nesta ordem, `device_id`, `tenant_id`, `store_id`, `day`
e `track`. Os três UUIDs devem ser os originais do dispositivo realmente reservado
e pareado; a data deve ser uma **nova janela autorizada**. Não há exemplo com UUID
ou dia real para evitar transformar documentação em autorização de captura.

`deploy/vps/Caddyfile.device-pipeline` contém snippet candidato para importar no
`route` da API **antes** do fallback `/v1/devices/*` e de `/v1/*` humano. Declarar
o snippet antes de sua importação, após as opções globais do Caddy. Preservar as
rotas exatas de identidade/presença e assets Dash. Não publicar probes/readyz nem
expor porta de banco/ERP. O template isolado não modifica o gateway; a imagem
corrigida foi publicada na etapa posterior documentada acima.

## Limites que não podem ser confundidos com entrega completa

- O mapper/importador atual aceita **um dia civil, até 1000 linhas raw e 4 MiB**.
  Isso não implementa janela intradiária arbitrária nem atualização incremental.
- Importação admite o primeiro lote de uma loja/dia; rejeita sobreposição. Portanto
  **não** foi habilitado agendamento quente/frio contínuo sobre esse importador.
  Essa evolução precisa de semântica de atualização/reconciliação própria.
- Recepção raw, processamento, reconciliação financeira, cobertura e validação são
  provas distintas. `processed=true` não transforma dados em validados.
- Não foi criado endpoint permanente para a cópia ERP, desbloqueado leitor,
  salvo segredo, reservado/pareado dispositivo, iniciado serviço ou reutilizado lote.
- Build, publicação central e instalação limpa MSI LAB 0.1.4 foram realizados
  posteriormente. Assinatura/distribuição confiável ficaram como débito técnico.
  Restam permissões reais de configuração/pareamento/ativação e de **nova janela**,
  e execução do E2E.
  DPAPI/ACL/conta virtual permanecem sem aceite real.
