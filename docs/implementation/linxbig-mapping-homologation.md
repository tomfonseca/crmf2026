# Linx Big — homologação do mapeamento (passo 6)

Escopo: [piloto em duas fases](pilot-two-phases.md),
[modelo do Dash](../design/dash-data-model.md),
[política de evidência privada](../data/README.md).

Progresso: [issue #54](https://github.com/tomfonseca/crmf2026/issues/54).

**Em execução, não concluído.** Isto é matriz de homologação, não release de
conector, extração instalada ou autorização de carga. A evidência real permanece
nos artefatos privados indicados em docs/data/README.md; não copiar registros para
este documento, testes, imagens, grafo público ou issues. Sem SQL de produção
aprovado ou migração nova. Itens 7–9 não são implicitamente concluídos.

## 1. Pré-condição operacional

Pasta física visível no Windows/healthcheck SELECT 1 não comprovam acesso às
tabelas: a montagem pode estar desconectada no WSL ou no namespace privado do
daemon. A intervenção autorizada restabeleceu ambos e provou um bind novo
read-only. O encerramento anterior terminou139, não shutdown limpo. Antes da
reabertura existe preservação fria privada, no mesmo volume, com hashes origem/
destino e guardas da instância original; isso não certifica integridade/restore.

Consultas novas só podem começar após confirmação de reabertura da instância
original e das tabelas usadas no ensaio. A contagem global de tabelas/triggers
não deve ser confundida com a prontidão desse escopo: nesta retomada a sondagem
global atingiu SQL20s/erro1969 e permaneceu sem confirmação; metadata das cinco
tabelas do escopo foi verificada separadamente. Nenhum contador foi inventado
ou timeout aumentado para apresentar sucesso. Falha deixa evidência e interrompe a série,
sem reimportar/reparar/reiniciar repetidamente ou apontar para banco sintético.
Não usar ausência de tabelas sob erro de montagem como prova de base vazia.
Estado do runtime é registrado em checkpoints privados, não congelado aqui.

## 2. Matriz mínima de linhagem

Campos abaixo têm identificação estrutural/evidência histórica, não aprovação
universal de semântica. Cada fato é vinculado à loja resolvida pelo servidor;
`filial_id` da origem deve corresponder ao pareamento, nunca escolher tenant.

| Destino/conceito | Origem ou regra | Condição/limite |
| --- | --- | --- |
| Identidade estável do item | `(filial_id,movment_id)` | não usar ID global presumido, data ou posição da página como identidade |
| Identidade do cupom | `(filial_id,numlanc)` | chave composta opaca, não pessoa única nem soma de vendedores/grupos |
| Produto | `produto_id` → `produto.Produto_id` | referência ausente/zero requer política explícita, não descartar fato via INNER JOIN |
| Autor comercial candidato | `usuario_id` | evidência empírica; distinção balconista/caixa ainda exige comprovação funcional; cadastro não concede acesso |
| Grupo detalhado | `produto.grupo_id` → `grupo.grupo_id` | classificação atual não prova histórico; `produto.grupo` não é substituto |
| Quantidade | `quanti_uni` | tipo original precisa coincidir com metadata aprovada; preservar sinal |
| Líquido | `valor_tot` | DECIMAL exato, não somar/subtrair cancelamento novamente após classificação |
| Bruto | `preco_cad * quanti_uni` | multiplicação decimal exata; não usar float ou arredondamento por item |
| Desconto | bruto − líquido | preservar negativos e recusar overflow do destino, sem truncar/clamp |
| Venda candidata | `oper IN (2,3) AND E_S='S' AND apagado='N' AND cancelado='N'` | confirmado em recortes privados; não filtrar `valor_tot > 0` |
| Estado bruto | `oper,E_S,natureza,cancelado,apagado` | extrair também estados não vendidos para investigar correções, não rotular toda exclusão como devolução |
| Data/hora original | `data_hora` DATETIME representa hora local da loja | confirmado funcionalmente pelo operador; preservar valor original, sem usar timezone do Docker/OS |
| Instante canônico | interpretar hora local em `America/Sao_Paulo` nas lojas do piloto e converter para UTC | usar IANA da loja; não tratar DATETIME como UTC nem aplicar offset fixo a todo o histórico |
| Data comercial | data civil local da venda, não data UTC convertida | janela semiaberta local `[início,fim)`; eventual fechamento comercial diferente de meia-noite precisa regra própria |
| Custo/CMV | nenhuma fonte homologada até aqui | NULL/indisponível; `movment.pmc` não é custo aprovado; não usar custo atual como fallback histórico |
| Metas/ciclo/calendário | família candidata, vigência/alocação não comprovadas | manter indisponível, não aplicar cadastro atual a período anterior |
| Fidelidade | flag existente sem regra funcional homologada | desconhecido não vira ausência de programa/zero conhecido; não coletar clientes |

A biblioteca pura [salesbatch.DeriveAmounts](../../internal/salesbatch/README.md)
já calcula preço-base×quantidade e bruto−líquido exatos, recusando resíduos/overflow
do numeric(14,4). Isto não escolhe colunas/tipos reais, classifica status ou homologa
SQL/driver/CMV. Vetores/composição com hora local são sintéticos, sem consulta ERP.

O [soldcore candidato](../../internal/linxbig/soldcore/README.md) já liga a
metadata privada existente (quantidade INT/preço e líquido DECIMAL(11,2), NULLs)
a escopo de filial explícito, chaves compostas estáveis e helpers de horário/
valores. Só aceita o predicado sold estrito; demais estados retornam erro, não
classificação implícita nem permissão para ignorar bruto. Não produz Item completo,
aprova SQL/raw/driver/schema runtime ou inventa produto/vendedor/CMV. Sem consulta
nova/registro real em fixture; isto não conclui a homologação do conector.
Guard CheckMetadata agora valida a declaração do subconjunto exato de11colunas/
tipos/NULL/PRIMARY, sem extras, emitindo CheckedShape obrigatório no construtor e
fingerprint no Candidate. Não lê catálogo vivo, atesta origem/freshness/conexão/
role ou confere ranges/presença do decoder. Profile fabricado não vira autoridade;
reader real/metadata drift e contrato SQL/raw continuam pendentes.
ProjectValues agora liga células textuais nomeadas/anuláveis ao kernel, validando
presença, limites32/64/8bits ANTES de casts, NULLs/formato e filial. Foi confrontado
com as páginas REAIS privadas já conservadas do dia amostrado nas três lojas:
contagens, cupons e valores exatos bateram com agregados SQL independentes salvos.
Não é fixture pública, nova consulta, snapshot atual ou Item completo; estados
fora do perfil não são descartados para selar cobertura. A tentativa nova de
homologação RR/indexação/medição parou ANTES do SQL por indisponibilidade do volume/
configuração original Windows; [impedimento71](https://github.com/tomfonseca/crmf2026/issues/71), sem restart/remount/credencial alternativa.
Na retomada observada, a configuração voltou a ser visível e2SELECTs de sessão/
metadata foram executados, sem ler movimentos: a tabela esperada não apareceu.
Âncoras de filesystem existem no Windows e faltam no container e num bind novo
read-only, com arquivo InnoDB de tamanho divergente. Não é prova de base vazia,
perda definitiva ou reparo concluído. Gate local fecha novas consultas até prova
de que daemon/processo veem a árvore ORIGINAL. O registro71 inclui a recuperação
controlada posterior, sem disponibilizar registros reais. Detalhes/estado ficam
no checkpoint/gate privado, não em disponibilidade permanente presumida pelo
documento. O helper principal requer pin atual de processo/start epoch e confere
live âncoras host×container e metadata da configuração antes de ler credenciais;
não reutiliza sucesso histórico como autoridade. Preflight não é atômico com
SQL subsequente nem prova coerência de captura/persistência da montagem.
Confirmações/decisões funcionais necessárias para fechar TODO o item6 estão na
[issue70](https://github.com/tomfonseca/crmf2026/issues/70), CMV na57. Não reduzir
escopo/rotular ausências como zero para declarar conclusão.

O [soldmap parcial](../../internal/linxbig/soldmap/README.md) já acrescenta
produto_id INT NOTNULL ao guard declarado e gera Item canônico real do subconjunto
sold. Referência de produto é chave fonte escopada pela filial, não catálogo
resolvido/UUID destino; zero/negativos explícitos são preservados. Seller/Group
continuam nil/desconhecidos. Replay privado passou pelo MapValues e pelo
Summarize reais: contagens/cupons/quantidades/valores bateram com SQL independente
salvo nas três lojas, com custo NULL/unvalidated. Não comprova captura coerente
atual, contrato raw/Parquet/driver, dimensão histórica ou mapeador completo;
estados não homologados seguem erro+zero e bruto preservado, sem selar cobertura.
Separadamente, um ensaio live privado de um dia já conferiu driver/catálogo reais,
páginas e SQL nativo na mesma visão READ ONLY/RR por loja, com resumo canônico
exato nas três lojas e todos os estados brutos conservados. O
[perfil/SQL candidato versionado](../../connectors/linxbig/sold-subset/v1/README.md)
é o recorte técnico ensaiado, não conector aprovado. Isso não mede MVCC/undo sob
escrita concorrente, janelas longas ou grants mínimos. Regras ainda pendentes não
são consideradas homologadas pelo êxito do subconjunto vendido.

A [ponte Parquet→mapper de laboratório](../../experiments/parquetdecode/SOLD-MAP.md)
já liga um perfil físico fixo ao soldmap/resumo reais com fixtures sintéticas.
Preserva posição de NULL/colunas, converte DECIMAL assinado sem float/rescale e
recusa estado fora do perfil, duplicata, overflow ou corrupção tardia com saída
zero. Até5000linhas/1MiB texto; e_s→E_S é alias explícito experimental, não wire
ERP homologado. Não houve Parquet ERP real, ativação, supervisor/IPC/quarentena
persistente ou permissão para descartar outros estados/selar cobertura.

Não filtrar dimensões históricas pelo status atual para apagar fatos antigos.
Nome de vendedor é opcional e não é necessário ao ensaio de paginação. Documentos,
contatos, identificadores de cliente final, credenciais, receitas médicas/cartão
ou XML não pertencem à projeção, mesmo existindo na tabela original.

### 2.1 Confirmação funcional: hora local da loja

O operador confirmou expressamente que `movment.data_hora` contém **hora local
da loja**. Isso resolve a dúvida de representação do campo no piloto; o fuso
IANA das três lojas já é `America/Sao_Paulo`. A fonte desta conclusão é confirmação
funcional humana, não dedução de metadata/horário do container ou cruzamento
independente com relógio externo. Nenhum registro foi regravado por essa decisão.

O mapeador deve preservar o DATETIME bruto e interpretar seus componentes na zona
da loja para produzir o instante canônico. Exemplo **sintético**:
`2026-04-01 23:30:00` local → `2026-04-02T02:30:00Z`; data comercial continua
`2026-04-01`. A consulta ERP usa os limites locais; converter limites para UTC só
onde o contrato/destino exigir. O último dia local de abril pode ter instante UTC
em maio sem trazer vendas de maio para o recorte comercial.

Não hardcodar `+3h`: usar regras IANA, inclusive no histórico com horário de verão.
Limites de dia são meias-noites locais consecutivas, não necessariamente24h em
anos com transições. Hora local inexistente/ambígua exige evidência adicional ou
quarentena explícita; não corrigir/pinçar silenciosamente um dos instantes. Datas
zero/invalidade também não são normalizadas para outra data. A biblioteca pura
[internal/storetime](../../internal/storetime/README.md)/ADR0038 já implementa o
perfil DATETIME(0), data civil preservada/UTC único e recusa de gap/fold com regras
IANA do piloto pinadas por digest, sem lookup do host. Ainda não há integração
com driver/schema/mapeador, quarentena persistida ou carga. A confirmação não
homologa calendário de metas nem fechamento comercial diferente da data civil.
ResolveWindow(from,through) agora constrói1..31datas civis INCLUSIVAS em limites
semiabertos locais/UTC, resolvendo ambas as meias-noites sem normalização. Não
somar24h ao instante: dia pode ter25h, intervalo de2dias47h; início/fim inexistente
ou ambíguo retorna erro+ZERO. Limite exclusivo de2101-Jan1 só fecha2100-Dez31,
sem ampliar o perfil de linhas/admissão. Este builder é puro, não captura/coerência/
cobertura, e não foi homologado com nova paginação ERP nesta retomada.

## 3. Cursor: paginação não é captura de alterações

A metadata histórica identifica PK `(filial_id,movment_id)` e índice
`filial_id(filial_id,data_hora)`. Não existe coluna de alteração confiável em
movment no conjunto inspecionado. O exemplo `alteracao_em` da spec é placeholder,
não campo disponível. `MAX(movment_id)` e overlap fixo de2min não garantem captura
de alterações antigas, cancelamento tardio, mudança de data ou remoção física.

Candidato para homologar, **não configuração publicada**:

1. Janela explícita por loja, primeiro1dia; EXPLAIN antes de SELECT. Janelas7/30dias
   recebem ensaio próprio, nunca deduzir custo de1dia para um ano inteiro.
2. Página de investigação no máximo200, sem OFFSET, ORDER BY data_hora,movment_id.
   Primeira página sem cursor artificial para não excluir IDzero/negativo sem
   diagnóstico. Próximas páginas usam a comparação lexicográfica equivalente:
   `data_hora > último_horário OR (data_hora = último_horário AND movment_id > último_id)`.
3. O cursor contém os dois valores, a janela e a loja. Horário isolado perde
   empates. PK sozinha não é tempo de alteração. Exigir plano indexado para a
   consulta concreta; índice secundário InnoDB contém PK, mas isso não substitui
   EXPLAIN da versão/instalação real nem prova ausência de filesort em todas elas.
4. Extrair projeção explícita sem filtro sold/cancelado/apagado na origem. Aplicar
   a classificação no mapeador homologado; caso contrário, um item que virou
   cancelado pode desaparecer da coleta sem corrigir o analítico anterior.
5. Janela finita totalmente recebida não equivale a snapshot consistente. Mudança
   concorrente de data pode cruzar o cursor/limite. READ COMMITTED entre páginas,
   entrega parcial ou overlap não autorizam apagar fatos ausentes.
6. A futura extração/carga precisa protocolo explícito de geração/completude,
   revarredura e correção de janelas, incluindo as antigas; e tratamento de
   exclusão física sem dedução a partir de timeout, página parcial ou silêncio.
   Política de snapshot/CDC disponível, tamanho/duração de transação, frequência
   hot/cold e custo operacional permanecem para homologação/implementação.

Dimensões: a presença de dtalteracao não implica índice utilizável, timestamp
não nulo ou histórico de versões. Snapshot paginado por PK com revalidação é
candidato seguro para investigar cadastros; não anunciar cursor incremental
confiável de produto/grupo/usuário sem EXPLAIN e prova de atualização/exclusão.
Cadastros compartilhados não são automaticamente copiados por cada dispositivo
nem autorizam identidade global de vendedor entre lojas.

### 3.1 Cancelamentos tardios: janela fixa é insuficiente

O complemento da investigação executou **62 novas consultas**, incluindo
**30 EXPLAIN**, todas com sucesso; máxima1,147s, mantendo SQL20s/client27s e
LIMIT≤200. As três lojas foram investigadas por janelas indexadas de1/7/30dias e
meses disjuntos de janeiro–abril/2026. Nenhuma janela de movimentos de cancelamento
foi ampliada para maio. Referências originais anteriores a janeiro foram lidas
somente por PK para explicar a dependência, não para ampliar os indicadores.
Dados e contagens de negócio permanecem no relatório privado.

Ficou comprovado, no recorte, que cancelamentos podem referenciar originais
**mais antigos que7 e30dias**, inclusive anteriores ao período comercial filtrado.
Logo, a sugestão inicial de overlap/janela fria fixa não é garantia de correção.
O índice existente `cancelamento_movment.filial_movment_canc` começa por
`(filial_id_canc,movment_id_canc)`: permite partir dos movimentos novos da janela
por `movment.filial_id(filial_id,data_hora)`, localizar os vínculos e reconsultar
originais pela PK `(filial_id,movment_id)`. Essa cadeia foi confirmada com EXPLAIN;
não foi criado índice, trigger, log ou mecanismo CDC na origem.

Nos vínculos ativos do recorte, originais/estornos estavam ambos `cancelado='S'`,
com quantidades/valores simétricos. A consulta de cobertura não encontrou venda
com flag de cancelamento sem algum vínculo ativo, mas isso é observação da cópia,
não constraint ou prova de cobertura universal do ERP. Índices de vínculo não
são UNIQUE: futuras páginas devem permitir cardinalidade múltipla e orçamento
explícito, nunca assumir um único original/estorno por lookup ou multiplicar fatos
por JOIN para calcular faturamento.

Consequências para homologar o futuro protocolo (não implementado):

- Evento novo pode exigir refresh de uma chave antiga e reprocessar sua data
  comercial, mesmo que fora da janela recente. O vínculo é sinal para buscar
  estado autoritativo atual; não é comando suficiente para inventar status.
- Recalcular datas afetadas pelo estado antigo **e** novo do fato, preservando
  identidade do item mesmo quando muda a data. Cupons exigem DISTINCT no grão
  correto, não subtração cega de soma de vendedores/linhas.
- Não descontar o estorno de novo sobre líquido já filtrado, nem transformar
  valor negativo em devolução: vendas negativas válidas foram observadas também
  neste recorte, não apenas no gabarito histórico.
- O lookup antigo continua subordinado ao tenant/loja autenticados e à política
  de histórico/admissão. Referência fora do escopo/plano gera estado explícito
  de pendência/cobertura, não bypass, descarte silencioso ou completude fictícia.
- A mudança do vínculo/flag sem movimento novo, alteração de data, remoção física
  e relações faltantes continuam exigindo estratégia de reconciliação. O índice
  reverso não transforma esta solução candidata em CDC completo.
- Ausência numa página, falha de lookup, limite ou lote parcial não autorizam
  apagar fatos. Substituição de janela requer protocolo autoritativo de
  completude/geração e transação idempotente, a implementar nos itens7–8.

Não foram encontrados registros de `movment_qtde_original` ligados aos movimentos
de venda do recorte, nem operação7/E nas janelas investigadas. Isso não homologa
cancelamento parcial nem prova ausência de devoluções por outra representação.
Essas regras e a métrica separada `total_cancellation` permanecem não aprovadas.
Nenhuma linha ERP/PostgreSQL foi alterada; nenhum mapper/worker foi ativado.

### 3.2 Custo histórico/CMV: candidatos, lacunas e conflitos

Foram executadas **52 novas consultas**, incluindo **23 EXPLAIN**, todas com
sucesso, mantendo SQL20s/client27s/LIMIT≤200. Máxima7,196s na primeira variante;
páginas da variante com JOIN agrupado tiveram máxima2,724s. Metadata e índices
foram revalidados. O dia01/04/2026 foi paginado integralmente nas três lojas e
conferido com contagens independentes. Janeiro/fevereiro/março receberam apenas
amostras das primeiras200 vendas do primeiro dia de cada mês: **não cobertura
mensal** nem ensaio completo de7/30dias de custo. Sem vendas de maio.

Hipótese estritamente diagnóstica: `fillogica_id = filial_id` da venda, histórico
não apagado, maior `datahora <= data_hora` em comparação civil. Igualdade de loja
lógica e semântica/ordem dos registros continuam dependentes da instalação e do
método de custeio; a comparação não homologa valuation nem, por si, representação
temporal do histórico. O horário local de `movment.data_hora` já está confirmado,
não é nova pergunta. Não selecionar um custo por maior ID para esconder empates.

Para cada item, a investigação contou **todos** os históricos no timestamp
candidato: quantidade de linhas, valores distintos exatos, mínimo/máximo e fontes
físicas. Encontrou lacunas, valores zero, timestamps com custos diferentes e
repetições do mesmo valor; são situações distintas. Mesmo um valor único nessa
hipótese não é custo homologado. A identidade histórica é
`(historico_id,filfisica_id)`, não ordem temporal global aprovada.

O índice `logprod(fillogica_id,produto_id)` permitiu lookup por loja lógica/produto;
a página de itens usa `movment.filial_id`. A variante com JOIN agrupa no grão
original do item e não soma quantidades/receita multiplicadas por históricos.
Duas variantes foram comparadas campo a campo na mesma primeira página, com
resultado idêntico. Essa medição da cópia não garante vazão na instalação ativa.

Conclusões e pendências:

- Há candidatos cuja filial física difere da lógica; exigir igualdade apagaria
  cobertura. `filial_ativa` não forneceu configuração nesta cópia. Não detectar
  automaticamente a relação física/lógica ou a loja dona do agente.
- Custo atual difere do candidato histórico e pode ter alteração civil posterior
  à venda. Não usar como fallback. Igualdade eventual também não prova vigência.
- `dash_cmv` não apresentou agregado para01/04/2026 nas três lojas, embora existam
  vendas. É ausência de referência, **não CMV zero nem divergência numérica**.
  Não é gabarito oficial ou fonte alternativa homologada por ter nome sugestivo.
- Produtos com custo ausente/conflitante não recebem zero ou desempate por ID.
  Custos zero exigem confirmação funcional, não equivalem a ausência. Nenhuma soma
  parcial foi promovida a CMV completo; `cost_amount` continua nullable e o CMV
  permanece indisponível enquanto a regra/fonte não for homologada.
- Multiplicações e testes de overflow foram diagnósticos com aritmética decimal
  exata, sem float/arredondamento/clamp. Checks sintéticos do classificador privado
  não implementam mapper, parser de fuso, tratamento DST ou loader de produção.

Para fechar CMV/ADR falta uma referência funcional autorizada: qual relatório
ERP/método de custeio é o oficial e seu gabarito comparável. Evidências financeiras
reais ficam apenas no ambiente privado, nunca em issue pública/fixture/CI. SQL da
hipótese e resultados permanecem privados; não há conector aprovado ou carga.

### 3.3 Mutações e completude: experimentos em banco sintético

A [suite SQL de consistência](linxbig-source-consistency.md) acrescenta casos
controlados em MariaDB10.4.34 descartável: empates/IDszero/negativos, mudança de
data antes/depois do cursor, remoção física, mutações atômicas com contagens iguais
e conjuntos errados, alteração antiga sem sinal quente, referência reversa com
filial externa não resolvida e tentativa de DML em transação READ ONLY.

A hipótese READ COMMITTED falhou ao exigir visão estável; o vermelho foi
preservado. Uma mesma transação READ ONLY/REPEATABLE READ passou no cenário e
preservou a visão inicial também com inserção/remoção concorrentes. Abrir outra
transação com o cursor antigo **não retoma** essa visão. Portanto, nem EOF+COUNT,
nem isolamento configurado sem continuidade de transação certificam completude.

São **9 testes principais**, com subcasos, repetidos20vezes no escopo executado.
Nenhuma consulta no ERP real nesta campanha. Só fixture tmpfs/networknone, sem
credenciais/volumes persistentes. Não homologa transação longa, CDC, protocolo de
geração/ordenação/retomada, tombstones ou worker; custos e retenção MVCC precisam
medição real. Não demonstra role somente leitura nem fronteiras HTTP de admissão.
O documento detalha os limites e a reprodução. A [proposta de gerações](read-generations.md)
separa inspeção de partes (função pura implementada) de snapshot, ordem durável e
autoridade de substituição (ainda não implementados). Não muda anúncio v1/API ou
resolve completude por digest. O [experimento de ledger](read-generation-ledger-experiment.md)
usa PostgreSQL e metadata/trabalho sintéticos para testar ordem/replay/commit;
não é observação de falha no ERP ou implementação de pipeline real.
O [preflight de bytes/envelope](parquet-envelope.md) foi acrescentado sem decoder,
medição de linhas, SQL ERP ou mapeamento de produção. O
[decoder físico separado](../../experiments/parquetdecode/README.md) agora mede
linhas de fixtures primitivas sob limites de processo. O
[perfil DECIMAL](../../experiments/parquetdecode/DECIMAL.md) verifica P/S/storage e
magnitude assinada sem float, não rescale ou semântica financeira. Contrato ERP, valores,
binding/registry, política e supervisão de produção continuam pendentes. Passo6 continua parcial.

## 4. Evidência executada e critérios de conclusão

Em 27/11/2026, após a recuperação automática normal do InnoDB, foram executadas
**42 consultas de homologação, todas com sucesso**, incluindo **14 EXPLAIN**;
máxima **2,451s**, sem aumentar SQL20s/client27s ou LIMIT200. O ensaio confirmou
metadata de tipos/índices, projeção mínima, páginas sem duplicata e empates de
horário no dia inicial de abril/2026 das três lojas. A enumeração paginada desse
dia foi completa no teto delimitado e bateu com aggregate independente, inclusive
três fronteiras reais entre páginas com o mesmo timestamp. Somatórios
decimais e cupons distintos da enumeração também bateram com SQL independente.

Agregados1/7/30dias de abril foram executados e satisfizeram a identidade exata
bruto − desconto = líquido. LEFT JOINs de diagnóstico preservaram fatos e não
encontraram referências ausentes de produto/vendedor/grupo no recorte ensaiado;
isso não prova integridade de todo o histórico ou autoria funcional. Nenhum nome
ou identificador de cliente final integrou a projeção. Resultados reais só nos
artefatos privados. Tipos divergentes, plano inicial sem índice ou erro encerram
o ensaio; não há fallback para outro banco nem repetição/overwrite de evidência.

A prontidão global não foi certificada: a sondagem documentada de contagem
global alcançou o limite20s e foi retida como falha, fora das42
consultas aprovadas. A instância foi iniciada uma vez; a observação de180s do
operador expirou durante o startup, seguida de observação explícita mais longa,
**sem segundo start** ou force-recovery. Readiness do escopo e queries reais
passaram depois. Restart policy original foi restaurada após a validação; logs
consultados não mostraram novo segfault/erro de montagem ou inicialização de base.

Limite explícito de páginas impede extração irrestrita; ao atingir teto, a janela
seria incompleta, não sucesso de cobertura. Decimais são exatos e overflow é
contado, nunca arredondado para caber. Planos7/30dias e seus agregados executados
não equivalem a extração paginada integral desses períodos ou medição de vazão
completa; tampouco a performance em instalação ativa. Dados parados de uma cópia não provam CDC,
semântica de eventos vivos ou comportamento sob carga da instalação real.
A [sondagem operacional posterior](linxbig-source-consistency.md#sondagem-operacional-privada-de-janelas--não-é-extração-integral)
mediu novamente dia/semana/mês nas três lojas, com contagem e até200chaves por
ponta em uma transação READ ONLY/RR por combinação, catálogo/índice/planos e
rollback conferidos. Não paginou integralmente períodos maiores, mapeou seus
valores, mediu undo sob escrita/cache frio ou comprovou grants mínimos.

A conferência final das três lojas continua item9, via agente→ingest→worker→API,
não soma manual/seed em tabelas analíticas. Janeiro–abril/2026 exclui maio; o
lookback comercial precisa decisão explícita antes dessa admissão/reconciliação.

Sessões somente leitura, SQL20s/client27s, LIMIT≤200 e projeções explícitas.
Preservar erros/planos/resultados apenas nos artefatos privados. Novas credenciais
não são passadas em argv/env/logs. Falha de fonte não vira relatório vazio.

A representação do horário original está resolvida pela confirmação funcional
acima. O passo6 permanece aberto enquanto não houver evidência suficiente para fechar:
autoria comercial; devoluções/parciais e ajustes;
metas/vigência/hierarquia; custo histórico/cobertura/conflitos; estratégias de
alteração/exclusão e validação/performance da instalação. É possível aprovar um
recorte de vendas sem custo/metas apenas com escopo explicitamente delimitado,
nunca chamando as demais métricas de homologadas por omissão.

Integridade completa do ERP, capacidade, coleta instalada, indicadores reais,
proteção externa e recuperação coordenada não são comprovados por este documento.
O item10 continua por último; cópia fria de proteção durante reparo local não o
antecipa nem o conclui.
