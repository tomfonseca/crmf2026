# Conector assinado — verificação inerte do candidato (item7)

`internal/agent/connector` implementa a admissão **criptográfica de bytes**, não
um loader, download, configuração publicada ou conector executável. O esquema1
aqui é um envelope do subconjunto local existente, **não** a especificação YAML
completa ilustrada em6.3 da spec, nem autorização de streams/CDC/carga.

## Entradas e autoridade separadas

- Chave pública Ed25519 da **mesma raiz de releases**, embutida por build aprovado
  no consumidor futuro. Não é a chave do dispositivo. API da biblioteca recebe a
  raiz do chamador; não tem como provar sua proveniência. Não se aceita chave no
  envelope. Integração/build/root de produção não foram criados neste incremento.
- `Selection.Version` e `DescriptorSHA256`: versão/digest exatos vindos de
  configuração **autenticada e atual**, nunca aprendidos do envelope recebido.
- `Selection.MinimumVersion`: versão mínima da **autoridade durável original**;
  comparação numérica canônica major.minor.patch, componentes0–65535. Sem valor
  há recusa, não floor zero implícito. `0.0.0` só cabe em inicialização previamente
  autorizada; perder estado original não permite inventá-la.
- Versão real canônica do agente: menor que `minimum_agent_version` ou `dev`
  recusa. Sem inferência pela hora do Windows/PG/ERP.
- Descriptor JSON bruto≤4096bytes e três readers, na ordem perfil/primeiro SQL/
  próximo SQL. Sem URL, path, arquivo ZIP/TAR, overrides de schema/tabela ou chave.

**Ainda não existe entrega dessa seleção no canal observacional**, que continua
`connector_available:false`, `capture_authorized:false`, `commands:[]`. A biblioteca
não autentica a seleção e não implementa journal/highwater, persistência, freshness,
revogação, rotação de chave, rollback ou proteção contra reset. Assinatura + floor
passado em argumento **não são anti-replay/anti-rollback duráveis**. Não conectar
a execução até essas autoridades terem adapters próprios e contrato aprovado.

## Envelope e mensagem assinada

Todos os15campos são obrigatórios, inclusive os três false. JSON fechado: sem
campos extras, aliases por caixa, duplicatas, NULL, coerção de tipo ou segundo
valor. Campos:

```text
schema_version = 1
erp = linx_big
profile = linxbig-sold-subset/v1
version = <major.minor.patch selecionada>
minimum_agent_version = <major.minor.patch>
profile_bytes = 3506
profile_sha256 = f1be2377d17a82d4c2631615583852b46b9c3990e5d33d4ed9472ae8d54049fe
first_sql_bytes = 270
first_sql_sha256 = c190bea4fa0c1e7ba22966a486cb1adbc82d7af327ff66c5a257697419e106ae
next_sql_bytes = 330
next_sql_sha256 = 74355a730ca1036e3a5531758abad16fae72f9619d8c90a7c16b0aef02675003
runtime_enabled = false
parquet_wire_approved = false
coverage_or_deletion_authority = false
signature = <Ed25519, base64url canônico sem padding>
```

Preimage: bytes UTF-8 `CRMF/connector-candidate/v1`, byteNUL, depois os14valores
acima **nessa ordem**, exceto signature, cada um seguido de LF. Inteiros decimais
canônicos e booleanos literais `false`; nenhum valor pode introduzir newline.
Teste golden fixa domínio/ordem/terminador. Domínio de release/dispositivo não é
intercambiável. O digest de seleção vincula **os bytes exatos do JSON inteiro**,
incluindo assinatura/formatação; não reserializar o JSON antes de verificar.

Mesmo uma assinatura válida não amplia o perfil: o verificador exige os tamanhos/
digests constantes dos três arquivos revisados em
`connectors/linxbig/sold-subset/v1`. SQL arbitrário ou flags true assinados são
recusados **antes de ler payload**. Alteração legítima exige revisão explícita do
perfil/evidências/implementação/pins, não aceitação genérica de SQL assinado.

## Resultado e limites de I/O

`VerifyDescriptor` devolve metadata autenticada, não verifica payload.
`Verify` chama essa etapa antes dos readers; depois lê uma vez por reader com
limite tamanho+1, SHA256 e EOF exatos. Alteração de whitespace/CRLF, truncamento,
bytes extras, reader nil, erro tardio ou cancelamento resultam em erro redigido
+ resultado zero, nunca verificação parcial. Não procura/reabre/repete reader.

`Verified` é opaco e só exporta um Report inerte: versão/digest, verified_only=true,
runtime_enabled=false, capture_authorized=false. Zero value não declara sucesso.
Não expõe SQL, payloads ou capability de executar. Consumidor é dono de Close e
deve confirmá-lo antes de persistir/reportar; contexto não interrompe reader
arbitrário bloqueado/não cooperativo. Limite de bytes não é deadline nativo.

Não lê DB/DPAPI/arquivos por conta própria, não toca estado/ciphertext/cursores,
não cria diretórios/journal nem substitui/verifica ACLs. Não muda a captura local
existente ou seu SQL interno. Catálogo/grants/RO/RR/clock/origem/vínculo/janela,
completude e wire ainda exigem verificação separada; autenticidade não é correção
financeira, catalog FK, cobertura, admissão ou autoridade de exclusão.

## Ensaios

Fixture usa perfil/SQL **públicos** e chaves Ed25519 efêmeras em memória, nunca
root de produção/dispositivo ou evidência privada. Testes cobrem bytes exatos,
assinatura/domínio/pins/compatibilidade/floor, JSON estrito, capabilities false,
SQL alterado mesmo assinado, erro/limites/cancelamento em cada reader e nenhuma
leitura antes da autenticação. Fuzz do parser com pin correspondente à entrada,
sem permitir erro parcial. Harness Linux inclui o novo pacote. Não há ensaio
instalado, assinatura aprovada, publicação, endpoint ou acesso ERP real.
