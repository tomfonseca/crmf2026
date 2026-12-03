# Gerações de leitura — inspeção implementada e protocolo proposto

[ADR0036](../adr/0036-generation-descriptors-are-not-replacement-authority.md),
[ensaios SQL](linxbig-source-consistency.md), piloto itens6–8.
**Implementado apenas:** inspeção pura de descritores em `internal/readgeneration`.
**Proposto, não implementado:** estados duráveis, alocação/ordem, captura coerente,
retomada, recebimento autenticado, finalização e aplicação analítica abaixo.
Este módulo continua sem SQL ERP, endpoint, migração, worker ou mudança no anúncio v1.
Separadamente, a [captura local limitada](agent-local-capture.md) agora exerce
RO/RR, Parquet e estados SQLite em modo experimental assistido. Seus IDs/contador
locais não implementam binding/época/seq/registry de gerações de produção nem
aprovação de cobertura, deleção, wire ou transferência.
O [experimento PostgreSQL descartável](read-generation-ledger-experiment.md) agora
exercita ordem/replay/rollback/commit incerto em laboratório, compilado só com
integration e bloqueado para bancos/perfis normais. Não é registry de produção.

## 1. Decisões de interface implementadas

`InspectDescriptors(Manifest, []ObservedPart) (Inspection, error)` tem zero I/O,
relógio, geração de chave/ID, conexão, retry ou estado global mutável. Retorna
contagens e digest de descritores; não há `Complete`, `CanApply` ou `CanDelete`.
O chamador deve manter os argumentos imutáveis durante a chamada.

Manifesto **interno tipado**, versão interna1, não um wire/JSON aceito pela API:

- Binding de rede/loja/device; ID de geração; sequência positiva até MaxInt64.
- Stream sales_items; track hot/cold; versão sintática do conector; fuso explícito
  com validação de gramática apenas (não lookup IANA ou aprovação da configuração).
- Janela de datas locais inclusivas, 2000–2100, no máximo31dias. Aritmética de
  datas civis não presume que um dia tenha24horas reais na zona histórica.
- Lista ordinal de1–256 partes. IDs de parte são locais/imutáveis, **não batch IDs
  do servidor**. O registry futuro deve ligar cada parte à geração e ao recibo raw.
- Cada parte declara índice1-based, ID, linhas, bytes e SHA256 binário32bytes.
  Totais da geração são conferidos, no máximo1milhão de linhas e256MiB **no total**,
  não por parte multiplicado por256. Tetos defensivos, não capacidade/entitlement.
- Partes/observações duplicadas, faltantes, extras, trocadas de geração ou binding,
  divergência de índice/contagem/tamanho/hash e overflow são recusados com
  `read generation descriptors invalid` e resultado zero, sem retorno parcial.
- Observações podem chegar em qualquer ordem; manifesto deve estar ordinal.
  Nenhuma slice é retida. SHA não é recalculado sobre payload por esta função.

`ObservedPart` deve vir de registry/binding resolvidos e de leitura independente
verificada do bruto/Parquet. Construir o struct **não verifica arquivo algum**.
Nem `rawbatch.Receipt` sozinho prova contagem, schema ou origem de dados Parquet;
nenhum decoder/admission adapter dessas observações foi implementado aqui.
O [preflight físico](parquet-envelope.md) agora confere bytes/hash/framing do
bruto conservado, mas deliberadamente não mede Rows nem constrói ObservedPart.
O [decoder físico em laboratório](../../experiments/parquetdecode/README.md) já
mede linhas de colunas primitivas permitidas em fixtures isoladas, não seu vínculo
registry/mapper/entitlement. Também não constrói ObservedPart ou cobertura.

Uma geração vazia precisa ao menos uma parte conservada com arquivo não vazio e
contagem validada zero. Ainda assim `Inspection.Rows == 0` significa concordância
de descritores, **não venda zero conhecida nem cobertura completa**. A função não
confere duplicatas de itens entre partes, datas reais das linhas, mapeamento ERP,
custos/metas, plano, autorização, revogação ou frescor/ordem de sequência.

Digest canônico: domínio `CRMF/read-generation-descriptors/v1\0`; UUIDs binários
rede/loja/device/geração; sequência uint64 big-endian; strings data inicial/final,
fuso, conector, stream, track com tamanho uint16 big-endian + ASCII; totais linhas,
bytes e número de partes uint64 big-endian; para cada parte ordinal, índice uint64,
UUID, linhas/bytes uint64 e SHA256 binário. Versão é fixa pelo domínio. SHA256
compromete esses descritores; não assina a geração nem prova snapshot. O vetor
público foi calculado independentemente com Python hashlib/uuid/struct.

## 2. Proposta: captura local e envio são retomadas diferentes

Estados candidatos: `allocated → reading → sealed → transferring → received →
validated → applied`. Nomes/modelo/contrato persistentes ainda não publicados.

1. Uma única extração por loja/dispositivo. Persistir ID e reservar sequência
   antes de iniciar a visão da origem. A sequência ordena **início de leituras
   serializadas**, nunca horário do Windows, criação/chegada de upload ou UUID.
2. Uma geração não mistura sessões/visões. Persistir cursor de página serve para
   diagnóstico, não para ressuscitar transação MariaDB encerrada. Erro, cancelamento,
   limite, rows.Err ou perda de sessão antes de encerrar a leitura impedem seal.
3. Se a captura for interrompida, manter as partes/estado incompleto e abrir nova
   geração/visão/sequência quando a política permitir. Não completar com páginas
   de outra transação, adotar órfãos ou reutilizar automaticamente uma identidade
   incerta. Perda/rollback do estado local exige diagnóstico; não zerar sequência.
4. Captura coerente ainda requer escolher e medir estratégia/budget: transação
   READ ONLY/REPEATABLE READ limitada passou nos cenários sintéticos, mas retenção
   MVCC, duração e tamanho operacional não estão homologados. Não escolher
   transação longa ou CDC como implementados por este desenho.
5. Só selar depois de EOF validado no mesmo contexto de leitura, fim limpo,
   validação das linhas e conservação durável de todas as partes/manifesto. EOF e
   COUNT isolados não bastam. Fsync/ACL/SQLite/publicação atômica Windows ainda
   precisam implementação e testes de crash; renomear arquivo não é transação DB.
6. Depois do seal, **envio** pode continuar após reinício, usando exatamente os
   mesmos bytes, IDs, digest e manifesto. Isso não retoma a leitura da origem.
   Resultado de recepção incerto exige consulta autenticada de estado antes de
   decidir novo envio/publicação; sem recriar partes, chave ou pareamento.
7. Spool e captura têm tetos globais/device/configuração e expiração explícitos.
   Ao atingir teto, geração incompleta/erro, nunca truncamento tratado como EOF.
   Descarte local somente após confirmação durável e política de retenção; não
   apagar spool por409 genérico ou só por igualdade de SHA sem o binding exato.

O anúncio v1 de nove campos continua inalterado e não carrega esse protocolo.
Será preciso versionar eventual wire separado; não esconder manifesto em um
campo extra aceito permissivamente pelo decoder existente.

## 3. Proposta: ordem, replay e fencing conservadores

Candidato a validar em registry/transactions futuros:

- `DeviceID` atual funciona como época do vínculo: troca/revogação invalida a
  autoridade anterior; não comparar sequências numéricas de devices diferentes
  como se fossem a mesma história. Binding atual precisa ser obtido no servidor.
- Sequência é por device/loja e não pode ser reaproveitada para outra geração ou
  outro digest. Mesmo ID/mesmo manifesto só é replay quando o registro durável
  confirma estado/recibo compatível; corpo ou binding diferente é conflito.
- Para sales_items, fence/watermark conservador por **loja inteira**, não somente
  janela: mudança de data atravessa janelas. Aplicar sequência posterior impede
  uma anterior atrasada de recolocar o fato na data velha ou apagar a visão nova.
- Custo desse candidato: uma geração antiga de janela não sobreposta também pode
  ficar obsoleta. Não certificar cobertura que não foi aplicada; solicitar nova
  captura quando autorizada. Não trocar integridade por throughput silencioso.
- Não há alocador/SQLite/watermark/registry de produção implementado; existe apenas
  o experimento de ledger isolado referido acima. A função de inspeção é
  sem estado e aceita sequências individualmente válidas fora de ordem; não pode
  ser usada para afirmar monotonicidade ou resolver replay sozinha.

Alternativas não aprovadas: ordem de chegada/created_at (não ordem da origem),
fence só por janela (não cobre mudança de data), contador no servidor a cada
leitura (exigiria conectividade antes da captura offline), relógio/UUID como ordem
(não prova causalidade). O candidato local depende da custódia e durabilidade
Windows; cópia antiga do estado nunca é motivo para fast-forward/reset automáticos.

## 4. Proposta: recebimento não aplica partes isoladas

O registry futuro vinculará observações a bytes brutos imutáveis e a uma geração,
sem aceitar seletores de rede/loja/device do corpo como autoridade. Antes de
aplicar, precisa de todas as partes, manifesto consistente, Parquet/schema/keys
validados no conjunto, autorização atual de dispositivo/plano/conector/histórico,
janela permitida e visão da origem homologada. Declaração autenticada do agente
não é prova criptográfica de que o ERP foi lido corretamente.

Uma geração com itens de outra loja, data inválida, referência fora do histórico
ou geração incompleta fica em estado explícito de erro/pendência; não descartar
linhas e chamar o resto de completo. Revalidação de admission não é função do
hash. Janeiro–abril/2026 continua dependendo da decisão de lookback Essencial.

Aplicação precisa co-confirmar fatos, identidade/versão do fence e recibo analítico
no banco tenant; reprocessar as datas/grãos antigos **e** novos. Duplicidade de
cupom exige recomputar DISTINCT sobre o grão completo. Recebimento no controle,
commit tenant e publicação platform são bancos/transações diferentes: não alegar
atomicidade distribuída. Coordenação com revogação/política, perda de commit e
reconciliação do estado controle↔tenant↔platform continuam desenho/implementação
pendentes, sem marcar `processed` por suposição ou publicar visão parcial.

Substituição por ausência só será autorizada para geração completa, homologada e
não obsoleta no escopo exato. Não há DELETE/tombstone, loader ou coverage permit no
módulo atual. A ausência de uma PK numa janela pode ser mudança de data, exclusão
ou falha; não some essa ambiguidade com mais um booleano `complete` do cliente.

## 5. Testes e próximos passos

Testes usam somente valores/UUIDs sintéticos pela interface pública da função:
vetor de digest independente, partes incompletas/trocadas, ordem de chegada,
totais/overflows, empty-payload rows, tetos e fuzz. Nenhum mock de internals,
Parquet fictício apresentado como validado ou banco/prova de snapshot inventados.

O experimento isolado já exercita estado durável/ordem/replay, atomicidade com
trabalho SQL sintético e perda real do ACK de COMMIT. Ainda falta fonte de
observações verificadas e adapter de produção; depois integrar captura/estado
local, recepção e commit/reagregação. Esse laboratório não substitui esses testes.
Passo6 continua parcial; CMV/autoria/parciais/metas permanecem suas próprias
pendências e a recuperação coordenada segue item10 último.
