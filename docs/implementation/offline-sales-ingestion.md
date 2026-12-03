# Ingestão de vendas — preparação offline

[ADR0030](../adr/0030-offline-sales-ingestion-primitives.md),
[plano do piloto](pilot-two-phases.md), itens 6–8. O operador autorizou avançar
continuamente sem a base MariaDB disponível. Este incremento não acessa o ERP,
VPS, credenciais ou identidades reais. A Fase 1 do piloto continua aceita;
**itens 6, 7 e 8 não foram concluídos** por estas bibliotecas.
Primeiro checkpoint: [issue #41](https://github.com/tomfonseca/crmf2026/issues/41).
Incremento seguinte: [autenticação de dispositivo isolada](device-authentication.md),
ADR0031, serviço/HTTP opt-in com cliente gerado e TLS/PostgreSQL descartáveis.
Não está montado no router padrão ou publicado; falta custódia/wiring de produção.
Incremento posterior: [receptor bruto isolado](raw-receiver.md), com reserva,
streaming autenticado e confirmação explícita. Conserva bytes opacos sem aprovar
wire, processamento ou exclusão da origem; também não está publicado.

## Interfaces implementadas

### Anúncio: internal/batchmeta.Decode

- `BatchAnnouncement` v1 em `api/ingest.openapi.yaml`, inicialmente só componente;
  agora reutilizado pelo receptor isolado, com limite/política mais restritos.
  Cliente/modelos Go regenerados e especificação embutida conferida por teste.
- JSON limitado a 4096 bytes, nove campos obrigatórios, sem nulls, duplicatas,
  propriedades desconhecidas, documentos extras ou seletores de rede/loja/device.
- Stream inicial sales_items; track hot/cold; SHA256 hexadecimal minúsculo;
  tamanho 1–256 MiB, contagem declarada 0–1.000.000, versão sintaticamente limitada.
- Janela inclusiva válida de no máximo 31 dias, anos 2000–2100. Isso não aplica
  política de plano, disponibilidade de conector, relógio/fuso da loja, janela
  fria fechada ou autorização histórica: serão verificadas pelo serviço autenticado.
- Linha anunciada zero não comprova janela completa nem venda zero.

### Canônico: internal/salesbatch.Summarize

- Entrada interna de **uma loja**, produzida futuramente por mapeador homologado.
  Não é formato de upload: o bruto continua Parquet. Não há seletor de tenant/loja,
  nomes, documentos, custos ou metas na estrutura Item.
- Chaves de item/cupom/produto opacas, vendedor/grupo opcionais, data comercial,
  instante com fuso explícito e estados canônicos sold/cancelled/returned.
- Não presume correspondência dessas chaves/estados às colunas do ERP, nem deriva
  data comercial do instante: conversão de DATETIME/fechamento continua pendente.
- Até 5.000 itens por chunk; chaves estáveis duplicadas são rejeitadas. Validação
  de datas/chaves/UTF8/decimais/status e net=gross-discount antes de retornar resultado.
- Inteiros int64 escalados por 10.000, sem float/rounding, com faixa numeric(14,4).
  A soma limitada a 5.000 entradas cabe em int64; resultados fora do domínio
  persistível são rejeitados, sem retorno parcial. Grupos validam apenas líquido/
  quantidade persistidos, não um bruto que sua tabela não armazena.
- Vendas negativas válidas preservadas. Só estados já mapeados como sold compõem
  realizado; isso não homologa devoluções/cancelamentos do Linx Big.
- Cupons distintos por loja/dia e vendedor/dia; não há cupom somável no resultado
  de grupo. Grupo é folha, sem expandir ancestrais ou supor hierarquia de metas.
- Custo permanece NULL/unvalidated, vendedor/grupo desconhecidos permanecem NULL.
  Sem datas inventadas de processamento, metas, calendário, fidelidade ou cobertura.
- Saída determinística e independente da ordem. Entrada vazia não cria dia zero.

**Importante:** os agregados são de um chunk. Não somar seus cupons entre chunks
para formar o dia. O futuro loader deve deduplicar sobre todos os fatos do dia,
tratar correção de data, cancelamentos, concorrência, ordenação e replay durável
na transação real. Estas funções não gravam banco nem são um worker completo.

### Bruto: internal/rawbatch.Store

- Linux apenas, raiz pré-existente explícita, privada/0700, de propriedade do UID
  executor e sem symlink. Identidade da raiz é revalidada; sem fallback/repair.
- Reference contém UUIDs de rede/loja/device/lote **resolvidos no servidor**. Não
  constrói principal ou autentica dispositivo: o chamador deve validar o vínculo.
- Caminho interno relativo: tenant_uuid/store_uuid/batch_uuid.parquet, com recibo
  batch_uuid.receipt.json. Nenhum nome de arquivo/caminho vem do corpo do anúncio.
- Put escreve por fluxo, no máximo tamanho anunciado+1, verifica bytes e SHA256,
  fsync e publicação exclusiva por hard link, arquivos 0400. Recibo só é publicado
  após o bruto íntegro. Originais jamais são substituídos.
- Replay compatível retorna o mesmo recibo; conteúdo/binding diferente conflita.
  Concorrência pode observar estado intermediário e retornar ErrUncertain; não
  deve ser repetida automaticamente. Inspecionar antes de decidir qualquer escrita.
- Inspect confere os dois arquivos, formato canônico do recibo, vínculo, modos,
  tamanho e hash completos; confirma fsync do diretório antes de retornar completo.
  Órfãos/corrupção/symlinks permanecem incertos, sem adoção ou reconstrução.
- Recibo significa bruto conservado, **não lote processado**. A extensão parquet
  não valida seu conteúdo: os testes desse módulo usam bytes sintéticos opacos.
- Chamador ainda precisa de autenticação, revogação, limites globais/device de
  disco e requisições, deadlines de I/O, política ao vivo, backup básico do bruto,
  validação real de Parquet/colunas proibidas e controle transacional dos lotes.
  Cancelamento é cooperativo entre leituras; não interrompe um Reader bloqueado.
- Windows recusa esse adapter sem relaxar ACLs; spool Windows/DPAPI é etapa distinta.

### Preflight físico: internal/parquetenvelope.Inspect

[ADR0037](../adr/0037-byte-framing-before-parquet-decoding.md) e
[detalhes](parquet-envelope.md): tamanho/SHA256/EOF exatos, PAR1 e span de footer
limitado. `rawbatch.Store.InspectParquetEnvelope` relê o arquivo conservado real,
sem paths/handles públicos ou mudança no Inspect opaco. Não parseia metadata/
páginas, mede linhas ou fabrica ObservedPart; footer pequeno não limita a memória
de um decoder futuro. Erros preservam arquivos/recibos originais.

### Kernel candidato Linx — não é mapper/SQL de produção

[internal/linxbig/soldcore](../../internal/linxbig/soldcore/README.md) recebe perfil
tipado observado em metadata privada autorizada (quantidade INT, preço/líquido
DECIMAL(11,2), flags/líquido NULL preservados), confere filial esperada explícita e
projeta o predicado sold estrito em chaves fonte/horário/valores. Não transforma
outros estados em cancelado/devolução/não-venda/sucesso vazio; erro exige conservar
origem, não pular linha/selar cobertura. Candidate NÃO é Item: faltam referências
produto/dimensões/status/driver/metadata runtime/rawschema/registry/policy. Não há
novo wire, SQL ERP, endpoint, carga ou permissão deduzida de chaves/valores.
CheckMetadata agora exige declaração exata do subconjunto de11colunas/NULL/tipos/
PRIMARY, devolve CheckedShape opaco obrigatório no construtor e fingerprint no
Candidate. Recusa campos extras e divergência sem normalizar. Declaração pode ser
fabricada; não atesta catálogo vivo/sessão/freshness/autorização/presença/range do
decoder/privacidade dos bytes. Adaptador de metadata real ainda não integrado.
ProjectValues agora valida células nomeadas/NULLs/formatos/ranges32/64/8 antes dos
casts e chama o projetor. Conferência com páginas ERP reais PRIVADAS conservadas
bateu com totais/contagens/cupons SQL independentes salvos; sem nova consulta ou
completude/snapshot live. Homologação adicional bloqueada no acesso original71,
na primeira tentativa antes de SQL; retomada fez2SELECTs de metadata sem ler
movimentos e comprovou âncoras diferentes host×daemon, gate agora fechado/71.
Aprovação funcional70/CMV57 ainda pendente. ResolveWindow já constrói limites
semiabertos locais/UTC de1..31datas inclusivas, sem24h/dia/normalização de DST,
sem nova promessa de captura/recepção/cobertura.

### Derivação exata dos valores — biblioteca pura

[salesbatch.DeriveAmounts](../../internal/salesbatch/README.md) recebe operandos
explícitos limitados e deriva bruto=preço-base×quantidade, desconto=bruto−líquido;
usa racionais exatos e exige saída integral na escala4/numeric(14,4). Preço-base
não é saída armazenada e pode ter precisão extra quando o produto final é exato;
não arredondar por item, truncar ou preencher ausentes com zero. Erro retorna zero.
Não escolhe campos ERP, status/custo/chaves ou autoridade. Composição sintética
com storetime/Summarize preserva data local/cupom/negativos/NULLs, não é ingestão
E2E ou mapper pronto. Envelope UTC do resumo admite só±24h nas bordas externas
da data civil2000..2100, não ano UTC como se fosse ano comercial/admissão.

### Hora civil local — biblioteca pura, sem carga

[internal/storetime](../../internal/storetime/README.md)/ADR0038 interpreta o
DATETIME(0) local no perfil IANA do piloto pinado por digest, preserva bruto/data
civil e exige UTC único. Erro de data/zone/gap/fold retorna zero sem ajuste, escolha
ou retry. Caller precisa preservar origem e diagnosticar/quarentenar, não pular
linha e selar geração completa. Driver/schema/mapper/quarentena persistida,
política/registry e limites de dia ainda não estão integrados. Vetores de testes
são sintéticos, não casos inválidos encontrados no ERP.

### Decoder físico experimental — módulo separado

[experiments/parquetdecode](../../experiments/parquetdecode/README.md) decodifica
colunas primitivas planas permitidas e conta linhas reais em workers Linux
scratch limitados. Exige recursos/capabilities reais, não só flag; detecta metadata
inconsistente, regiões sobrepostas e limites de página/valores. Módulo separado,
não importado pelos runtimes/API; sem schema/mapper ERP, ObservedPart ou política
viva. Testes sintéticos não são ocorrências do ERP nem certificação de parser
contra todo input hostil. Supervisor/IPC/per-job deadline de produção pendentes.
O [perfil DECIMAL](../../experiments/parquetdecode/DECIMAL.md) já valida precisão,
escala e cada inteiro assinado efetivamente decodificado (INT32/64/bytes/fixed,
P≤38/16bytes), sem float ou arredondamento. Não rescaleia/multiplica/soma valores
nem aprova colunas/custo/contrato do ERP ou o destino numeric(14,4).

### Gerações: internal/readgeneration.InspectDescriptors

[ADR0036](../adr/0036-generation-descriptors-are-not-replacement-authority.md) e
[protocolo proposto](read-generations.md) acrescentam inspeção pura de manifesto
interno e observações de partes: binding/geração/ordinais, totais, limites e digest
canônico. Não verifica payload/Parquet ou snapshot, não ordena sequências de forma
durável e não autoriza aplicação/coverage/DELETE. Observações precisam de adapter
verificado futuro. Não altera anúncio v1, rawbatch.Reference ou o router.
O [ledger experimental](read-generation-ledger-experiment.md) testa ordenação e
co-commit somente em PostgreSQL scratch com trabalho SQL sintético e guardas de
fixture; não dá autoridade de aplicação ao inspetor ou substitui registry real.

## Validação e próximos incrementos

Testes públicos das interfaces, sem mocks internos, usam só fixtures inventadas.
Exercitam centésimos exatos, negativos, cupons multi-vendedor, ausência, duplicatas,
limites/overflow, ordens de entrada, metadados inválidos, replay/conflito, falha do
produtor, cancelamento, concorrência, órfãos, symlinks e corrupção no filesystem.

```sh
go test ./...
# Linux: inclui conservação privada real; Windows: verifica recusa do adapter.
go test ./internal/batchmeta -fuzz FuzzAnnouncementRoundTrip -fuzztime=10s
```

No Windows do desenvolvimento, o binário de testes Linux foi compilado e executado
isoladamente em container sem rede, rootfs read-only, UID65532, cap-drop ALL,
no-new-privileges e tmpfs limitado. Somente esse binário foi montado, não o repo,
segredos, volumes persistentes ou dumps. Não é teste de ingestão do ERP/produção.

Ordem seguinte: concluir custódia/wiring/budgets operacionais de device auth e
verificação/publicação da gestão QG já implementada em fonte/fixtures
([consulta/revogação](device-administration.md)), sem publicar consumidor parcial;
anúncio/recepção autenticados
com registro durável e fila; leitura Parquet limitada e
registro de versões homologadas; transação idempotente/reagregação PostgreSQL;
conexão ponta a ponta ao Dash com fixtures descartáveis. Não marcar esses passos
como prontos por haver componentes de contrato e cálculo.

Nenhuma migration/role/mount/variável de produção mudou; control24/tenant2 do piloto
não foram atualizados. Existe agora migration 00025 somente em fonte/fixture de
device auth, e 00026 para índice da gestão QG. Sem novo build/deploy de aplicação,
commit ou CI remoto.
A homologação SQL, cursor, CMV/metas/devoluções e reconciliação dependem da base.
Antes da conferência de janeiro–abril/2026, resolver o lookback Essencial de seis
meses explicitamente; sem mudar relógio/plano/override por conveniência. Maio fora
do recorte. Recuperação coordenada/offsite permanece exclusivamente no item 10.
