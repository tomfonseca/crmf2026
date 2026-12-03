# Preflight de bytes e envelope Parquet — não é decoder

[ADR0037](../adr/0037-byte-framing-before-parquet-decoding.md).
Implementação em `internal/parquetenvelope` e
`rawbatch.Store.InspectParquetEnvelope`. Bibliotecas sem endpoint/worker/admission
ou ativação no piloto; anúncio v1, ledger experimental e migrações inalterados.

## Duas interfaces

`parquetenvelope.Inspect(ctx, ReaderAt, size, sha256)` lê o objeto **inteiro**
fornecido pelo chamador, sem abrir/fechar/reter caminhos/handles. O ReaderAt deve
expor o objeto completo e imutável, não uma SectionReader truncada ao tamanho
anunciado, que esconderia bytes excedentes. Não é um objeto recebido da rede.

- Tamanho13..256MiB e SHA256 hexadecimal minúsculo canônico validados antes de ler.
- Hash de todos os bytes, EOF na posição exata, rejeição de truncamento e excedente.
- Header/trailer PAR1 capturados da **mesma passagem** usada no hash. Não usar
  header de uma leitura e digest de outra visão como se fossem os mesmos bytes.
- Span declarado do footer little-endian:1..64KiB, inteiramente após header e
  antes do trailer. PAR1 ausente/corrompido e PARE criptografado são recusados.
  Não carrega chaves/decryptor nem faz fallback de formato.
- Buffer próprio32KiB e leitura total até size+1. Sem alocar footer/páginas/arquivo
  inteiro. São limites desta função, não promessa de memória do decoder futuro,
  orçamento distribuído de I/O ou capacidade do host.
- Contexto conferido entre leituras e depois delas. Não preempta ReaderAt bloqueado
  ou código hostil; chamador controla lifetime/deadlines, origem e concorrência.
- Erros sanitizados `parquet envelope or digest invalid` ou
  `parquet envelope read unavailable` retornam resultado zero, sem bytes parciais,
  nomes de arquivos, paths, SQL, linhas ou erro privado do reader.

Retorna somente Bytes/SHA256/FooterBytes, sendo FooterBytes uma **declaração de
span** fisicamente limitada, não metadata decodificada. Não há Rows/ValidParquet/
CanApply. Um footer que contém lixo, mas cujo span/magic/hash concordam, passa esse
preflight: o teste demonstra isso expressamente para impedir falsa certificação.

`rawbatch.Store.InspectParquetEnvelope(ctx, Reference)` revalida a conservação
original/recibo/binding e lê o arquivo privado real inteiro, sem expor seu caminho
ou descriptor aberto. Reference continua server-resolved; não é autenticação.
Retorna EnvelopeReceipt com recibo conservado e resultado do preflight somente
após leitura/fechamento/rechecagem da raiz. Herda os guardas Linux/mode/UID/raiz do
Store; Windows continua recusando essa conservação sem enfraquecer ACL.

Existem **duas passagens completas de hash**: Inspect da conservação, seguida da
leitura do envelope a partir do arquivo reaberto. A segunda ancora o framing nos
bytes efetivamente relidos. Custo máximo de I/O é aproximadamente2×size + probes e
metadata; não alegar uma passagem, throughput, snapshot de filesystem ou segurança
contra processo privilegiado que altera o armazenamento. Deadline/budget são do
chamador. O Inspect original também confirma fsync de diretório; sem escrita de
conteúdo novo ou mudança de publicação. Falha de close/raiz não retorna sucesso.

## Conservação não vira validação

O `Inspect` existente continua aceitando bytes opacos conservados. Se o conteúdo
não tem envelope, o método novo falha mas mantém arquivo e recibo originais.
Não move para quarantine, apaga, corrige metadados, adota órfãos ou substitui dados.
Foreign binding e corrupção conservam os erros/preservação do rawbatch.

Não fabrica ObservedPart: ainda faltam contagem de linhas realmente decodificadas,
validação de schema/versão, chaves/duplicatas/datas/valores, vínculo durável entre
partID e batchID e policy viva. Também não prova fonte coerente, histórico permitido
ou cobertura de janela. Não alimentar o ledger com Rows copiado do anúncio e
chamá-lo de observação verificada. Custo/metas/autoria/devoluções continuam suas
pendências; não foram inferidos ao conferir um arquivo.

## Fixture e evidência

`internal/testparquet.TwoRows` fornece cópia de um arquivo **inteiramente
sintético**: coluna required int64 synthetic_id com valores11/22. Apache Arrow
Go18.7.0 gerou/reabriu o arquivo e um verifier de desenvolvimento separado leu os
valores. Python hashlib/struct, independentemente do preflight, calculou:
277bytes, footer188bytes,
SHA256 fdd0a90fe4898e7701915ee678fd3ff71adf0abb366e35aa86293ddeddad9f42.
A fixture está em hex para não depender de path/binário externo; cada teste recebe
uma cópia. Não é schema de upload, mapeador ERP ou documento de produção.

A biblioteca/preflight e testes normais não importam Arrow nem adicionam deps.
O gerador/verifier de desenvolvimento usou módulo privado separado e cache local,
GOPROXY=off, sem alterar go.mod/go.sum de runtime. Isso não testa Arrow contra
entrada hostil ou certifica limites de seu decoder.

Testes pela interface pública: fixture genuína, corrupção com hash recalculado,
truncamento/excedente, tamanho/hash inválidos antes de I/O, PARE, span inválido,
buffer/tail atravessando chunks, EOF permitido com leitura completa, falhas e
cancelamento sanitizados/sem retry, framing plausível com footer inválido e fuzz.
Linux cobre Put→recibo→envelope real, manutenção da conservação opaca, foreign
binding/namespace e preservação de bytes deliberadamente corrompidos na fixture.

```sh
go test ./internal/parquetenvelope ./internal/rawbatch
go test ./internal/parquetenvelope -run '^$' -fuzz FuzzEnvelope -fuzztime=10s
```

Existe agora um [decoder físico experimental](../../experiments/parquetdecode/README.md)
em módulo separado, com schema primitivo explícito, contagem realmente decodificada
e isolamento de worker scratch. Não modifica este preflight ou transforma seu
retorno em evidência de linhas. Ainda falta decoder/mapeador e supervisão de
produção antes de criar observações vinculadas a gerações. A
[ponte MapLinxSold de laboratório](../../experiments/parquetdecode/SOLD-MAP.md)
já liga decode físico a células/mapper/resumo reais com fixtures sintéticas e
resultado integral ou erro+zero; não muda este preflight, aprova wire ERP ou
implementa supervisão/IPC/quarentena persistente. Nem
assinatura PAR1, nem hash íntegro, nem footer pequeno garantem que metadata,
colunas/páginas, comprimentos declarados ou descompressão sejam seguros/válidos.
Sem SQL ERP, carga, novas chaves, migração persistente ou deploy. Passo6 continua
parcial e recuperação coordenada permanece item10 último.
