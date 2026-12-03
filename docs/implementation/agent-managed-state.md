# Agente assistido — configuração protegida, identidade e envio bruto

Incremento **local/experimental**, não implantação nem aprovação de coleta de
produção. Itens7–8 continuam abertos. Nada é instalado/iniciado na VPS ou no ERP
por executar os testes/builds descritos aqui.

## Implementado

- `internal/agent/managed`: instalação nova somente, UUID original, configuração
  imutável sem senha, `secrets.bin` com semente Ed25519 + senha em DPAPI máquina.
  O envelope também vincula SHA256 dos bytes da configuração. Não contém token.
- Diretório/arquivos com DACL privada na criação; lease nativo exclusivo, SQLite
  FULL/DELETE e gravações de arquivo com Sync/Close conferidos. Arquivos ausentes,
  corrupção, perfil alterado e estado desconhecido recusam abertura. Sem adoção,
  fallback de criptografia, chave substituta, downgrade ou reparo automático.
- Windows: somente NTFS local fixo, sem UNC/SMB, ADS ou reparse points no caminho.
  Donos/ACEs de ancestrais não podem dar autoridade de substituição a terceiros.
  Não alterar ACLs globais para satisfazer o guard; escolher pai realmente confiável.
- Conta pessoal não elevada em laboratório; inicialização elevada cria propriedade
  Administradores e acesso SYSTEM/Administradores, acrescentando CRMFAgent somente
  quando seu SID resolve após o serviço existir.
  Diretório pessoal não é automaticamente adotável pela conta virtual.
- `expected_tenant_id` e `expected_store_id` são **asserções locais do operador**
  sobre a loja correspondente ao ERP configurado. Não são seletores enviados ao
  pareamento. Resposta de outra loja/rede fica incerta e não habilita envio.
- Chave protegida antes de qualquer POST. Estado `initialized → pair_attempted`
  persistido antes do pareamento; vínculo positivo somente depois. Resposta
  perdida exige consulta assinada com a chave original, nunca outro POST/chave.
- Desafio/assinatura/token por ação, token só na memória. Sem relógio Windows
  para decidir expiração. Captura nova verifica autenticação antes de ler o ERP.
- Captura assistida → selagem → preparação durável → envio. Consulta/continuação
  são explícitas. Recibo positivo conserva o arquivo: `raw_only:true`, sem
  cobertura, validação financeira ou autorização de exclusão.

Não há promessa de apagamento seguro de cópias Go/driver/OS, atomicidade entre
arquivos e SQLite, resistência a rollback da máquina inteira ou prova de queda
real de energia. DPAPI não substitui ACL/segurança do host. Perfil é imutável neste
incremento: mudar endpoint, intervalo, vínculo ou senha exige futuro procedimento
que preserve a chave original, não editar JSON/apagar estado/reexecutar `init`.

## Perfil novo, sem segredos

UUIDs abaixo são sintéticos. Obter os reais do cadastro autorizado da loja/rede;
não inferir equivalência entre UUID da loja e código `filial_id` do ERP.

```json
{
  "expected_tenant_id": "11111111-1111-4111-8111-111111111111",
  "expected_store_id": "22222222-2222-4222-8222-222222222222",
  "origin": "https://ingest.example.invalid",
  "source": {
    "host": "127.0.0.1",
    "port": 3306,
    "database": "gerente",
    "user": "crmf_agent_reader",
    "source_store": 101,
    "timezone": "America/Sao_Paulo"
  },
  "interval_seconds": 5400
}
```

Origem deve ser HTTPS canônica; confiança do SO, sem bypass de TLS/proxy/redirect.
O receptor de laboratório precisa montar autenticação e conservação bruta na
**mesma origem**. Não estão montados no servidor publicado. Intervalo local rege
somente sondagem da fila; não substitui configuração comercial autenticada.

PowerShell nativo, somente com origem/conta/dia autorizados:

```powershell
agent init --profile .\perfil.json --state <pasta-nova-em-pai-confiavel>
agent pair --state <pasta>
agent agent-status --state <pasta>
agent control-status --state <pasta>
agent heartbeat-once --state <pasta>
agent source-clock --state <pasta>
agent pair-recover --state <pasta>
agent capture-send --state <pasta> --day <AAAA-MM-DD> --track <hot-ou-cold> --connector <rotulo-local-explicito>
```

Senha e código entram pelo terminal sem eco, nunca argumento, variável de
ambiente, propriedade MSI ou log. `pair-recover` somente após incerteza e com
vínculo positivo correspondente às asserções originais. Não confirma ausência.
`capture-send` é limitado a1000linhas brutas/dia e não retoma páginas. O receptor
isolado só admite hot=hoje/cold=ontem segundo seu relógio civil; escolher uma data
localmente não cria autorização de histórico. Falha preserva bytes/intenções.

Para lote já selado, inspecionar `<pasta>\spool` com a CLI existente e usar
`transfer-prepare`, `transfer-send`, `transfer-reconcile`,
`transfer-upload-reserved` ou `transfer-complete`, sempre `--state` e
`--local-id`. Preparação também exige `--track`/`--connector`, mas não faz rede.
Nunca combinar nova captura com continuação incerta do envio anterior.

## Serviço e distribuição: parciais

`agent service --state <pasta-absoluta>` somente no SCM, conta virtual
`NT SERVICE\CRMFAgent`, prioridade BELOW_NORMAL, sem listener. O ciclo atual envia
**somente lotes explicitamente preparados**, com heartbeat mínimo observacional
em sessão compartilhada em memória. Recusa captura sem preparação,
reserva/upload incerto e instalação não pareada. Stop/Shutdown cancela trabalho,
espera quiescência e fecha o estado; não declara retomada de snapshot.

O [canal observacional v1](agent-observation-channel.md) está integrado ao handler:
configuração/clock PostgreSQL, heartbeat mínimo antes de Running e cadência nominal
de60segundos após confirmação. Fila preparada e presença compartilham a sessão;
Stop espera I/O quiescer e fecha sessão antes do estado. Requer configuração v1/heartbeat v2 e migration31 na
origem original antes de instalar essa versão; sem contrato/trust não anuncia
Running e não tenta outro servidor. O runtime publicado continua sem esses endpoints.
Ainda NÃO implementa agendamento automático de extração, relógio MariaDB,
telemetria completa, comandos remotos ou renovação de conector assinado.
[Recursos v2](agent-resource-telemetry.md) já reportam Windows/disco/spool, com
versões de ERP/conector/updater, reachability e streams explicitamente desconhecidos.
[Sondagem MariaDB de relógio](agent-source-clock.md) já existe como CLI explícita,
com NOW/UTC_TIMESTAMP no mesmo SELECT, regras pinadas, RO/RR e rollback positivo;
não é integrada ao SCM nem autoriza janelas/captura. Os [logs operacionais JSONL](agent-operational-logs.md)
já estão integrados aos handlers, com retenção/budget fixos e sem texto livre. Não inferir datas do ERP pelo relógio do host para
esconder essa ausência. Não é o serviço completo da especificação.

[Instalador e verificador de release](../../installer/README.md): MSI de
laboratório amd64/386 compilável e inspecionável, sem instalação automática.
Serviço inicia sob demanda após configuração assistida; não instala um updater
SCM sem implementação. Há agora [journal de aplicação/rollback, adaptador SCM e
prova local de saúde](agent-update-journal.md), agora com staging protegido,
download HTTPS autenticado em biblioteca, CLI assistida vinculada à instalação
original e handler SCM LocalSystem para planos já preparados. Ainda sem descoberta
de alvo/sessão integrada ao serviço, OTA completa ou validação instalada em Windows
descartável. Trial explícito adiciona diagnóstico RO de metadados antes de Running;
sem trial o comportamento comum continua somente a fila preparada. Ausência de assinatura aprovada é gate da
**distribuição de produção**, não motivo para interromper programação/testes.

## Validação e limites

Suítes nativas amd64/386 exercem DPAPI real, lease, reabertura, corrupção/ausência,
saída de processo sem Close antes/depois da intenção, código/vínculo errado e
HTTPS com confirmação perdida no pareamento/reserva/upload, sem repetir POST/PUT.
Arquivos/config/SQLite não podem conter senha/token em claro. Cenários SCM usam
canais simulados e custódia/SQLite reais: não provam instalação/conta virtual real.

Testes Windows usam base temporária privada nova sob LocalAppData quando TEMP
não satisfaz a política de ancestrais. Não modificam ACLs do perfil/TEMP, serviços,
certificados ou instalações existentes. Cleanup se limita à base nova identificada.

## Processamento e carga não habilitados

`parquet_wire_approved:false` permanece. Receptor conserva bytes opacos, não
certifica o formato. Parser isolado/limites, vínculo loja↔filial, admissão e
fencing/ordem de gerações precisam seus contratos antes do caminho real. Não
usar UUID/data de recebimento como ordem de substituição nem promover recibo bruto
a cobertura. `soldmap` confirma somente o subconjunto vendido e referência de
produto; isso não autoriza criar catálogo/vendedor, resolver CMV/metas ou sobrescrever
`fact_sale_item`. A FK para produto e a ordem entre capturas não podem ser
contornadas com dimensão fictícia, first-wins ou upsert cego. Regras pendentes
continuam indisponíveis, não zero. Nenhuma tabela analítica foi carregada aqui.
