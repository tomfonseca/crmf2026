# Agente — transferência durável e DPAPI

Incremento dos itens7–8. Módulos agora integrados à
[CLI assistida com configuração/identidade protegidas](agent-managed-state.md) e
a um serviço parcial de fila preparada. **Sem perfil publicado, serviço completo,
instalação real validada, wire aprovado ou carga analítica.** Itens7–8 seguem abertos.

## Tarefas deste incremento

- [x] Persistir UUID da requisição e destino antes da rede.
- [x] Vincular o spool inteiro à origem HTTPS e identidade originais.
- [x] Registrar intenção antes de POST e PUT, sem reset/replay automático.
- [x] Consultar resposta perdida e reconciliar confirmação SQL explicitamente.
- [x] Conferir identidade, anúncio e recibo; preservar o lote local.
- [x] Transporte específico TLS1.3/HTTP1, limitado, sem proxy/redirect/cookies/retry.
- [x] Primitiva DPAPI nativa em escopo máquina, ligada à identidade da instalação.
- [x] Testar Windows amd64/386, processo sem Close, Linux e TLS/PostgreSQL reais sintéticos.
- [x] Integrar configuração/segredos, pareamento e token por ação à CLI assistida.
- [x] Integrar captura/envio e recuperação explícita na CLI, com DPAPI nativa.
- [ ] Completar agendamento/configuração/heartbeat do serviço; fila preparada já implementada.
- [ ] Implementar serviços, installer e updater/rollback, com releases assinados.
- [ ] Homologar wire, operação de produção e carga analítica.

## Estado local — SQLite v3

`spool.PrepareTransfer` verifica o lote ready, deriva tamanho/hash/linhas/janela
sem valores financeiros convertidos e aloca UUID aleatório da requisição. O alvo
é uma origem HTTPS canônica fornecida pelo cliente restrito e a identidade device/
tenant/store previamente autorizada. Token/chave privada/senha nunca entram no
registro. O destino é fixado para o **spool inteiro**, não adotado de resposta.

Migração aditiva v1/v2 → v3 na mesma transação da primeira preparação explícita:
reutiliza a migração de abandono v2 quando necessária, adiciona `transfer_identity`
e `transfers` e preserva arquivos, lotes, sequência AUTOINCREMENT e abandonos.
Inspeção/open não migram. Binários antigos recusam v3: rollback de release exige
uma versão anterior compatível, nunca apagar/rebaixar o banco para fazê-la abrir.
Abandono posterior não rebaixa o schema nem remove os registros de transferência.

Fluxo local:

```
prepared → reserve_attempted → reserved → upload_attempted → raw_received
```

`AdvanceTransfer` faz compare-and-set contra o registro integral observado.
Uma escrita SQL incerta inutiliza o handle; fechar/reabrir/inspecionar, nunca
repetir presumindo rollback. Não há volta para prepared/reserved depois de uma
tentativa nem troca de UUID/destino/conteúdo. Open/inspeção conferem registros,
lotes selados e descritores. `spool-inspect` também mostra as transferências,
sem linhas da origem, tokens ou chaves.

Essa primitiva de persistência não autentica evidência sozinha: o coordenador
abaixo deve conferir a resposta antes de confirmar estado. Acesso administrativo
ao arquivo/host continua parte da confiança. Cópias/rollback do conjunto não são
fenced por um contador externo; não há prova de recuperação coordenada.

## Coordenador — internal/agent/transfer

- `Prepare`: persiste alvo/descritor/UUID; zero rede.
- `Send`: somente prepared. Persiste reserve_attempted, faz um POST, confere toda
  resposta e persiste reserved. Só então lê o lote selado novamente e segue para
  a tentativa de envio. Reinvocar Send em estado diferente é erro, não retomada.
- `UploadReserved`: continuação **explícita** permitida apenas sem intenção de PUT
  anterior. Reconfere o payload e persiste upload_attempted antes de um único PUT.
- `Reconcile`: um GET por requisição original ou batch ID; somente evidência
  positiva e totalmente coincidente avança o estado. 404/timeout/não confirmado
  não autorizam POST/PUT, novo UUID, reextração ou reset.
- `Complete`: ação explícita; primeiro exige recibo remoto selado coincidente e
  depois pede a reconciliação de metadata SQL. Nunca envia o corpo novamente.

Uma reserva recuperada não envia bytes implicitamente. Um bruto selado remoto
em state uploading também não vira conclusão só por GET. Após reinício,
requisições com intenção persistida continuam bloqueadas para escrita cega.
Captura interrompida e transferência de lote selado continuam operações distintas.

Mesmo raw_received não altera o lote local ready/`local_only:true`, não apaga
bytes e não autoriza excluir a origem. Erros retornam zero resultado e mensagem
sanitizada, não um prefixo de sucesso ou dados de rede/SQL.

## Cliente restrito — deviceclient.NewRaw

Capacidade separada de `deviceclient.New`: a fachada original mantém somente as
cinco operações de identidade, sem bearer/upload/request editors. NewRaw recebe
Config explícita e identidade completa, sem cliente HTTP mutável, destino por
requisição ou callbacks de transporte.

Reutiliza TLS1.3/HTTP1, raízes verificadas/clonadas, proxy/Jar nil, conexões novas,
GetBody nil, redirects recusados, ciclo de vida/concorrência/deadlines e limites
de respostas do transporte original. Não há loop de retry. Só cinco operações
raw tipadas: Reserve, InspectByRequest, Inspect, Upload e Complete.

Headers e caminhos são reconstruídos/validados em allowlist. Bearer é efêmero,
limitado e nunca logado/persistido. Payload máximo 4 MiB; resposta até 8192 bytes,
sem cookies/compressão/trailers e com no-store. Parser `rawprotocol.Decode` exige
os dez campos exatos, rejeita duplicatas/nulls/case variants/objetos extras e
valida também o anúncio aninhado. IDs de device/tenant/store na **resposta** vêm
do servidor e precisam coincidir com o cliente; continuam proibidos como seletores
no corpo/URL da requisição. Recepção raw_only e deletion_authorized=false são
obrigatórias. Contagem do anúncio não é homologação financeira.

## DPAPI — internal/agent/custody

`Seal/Open(installationUUID, bytes)` usam CryptProtectData/CryptUnprotectData
nativos, `CRYPTPROTECT_LOCAL_MACHINE` no seal e `CRYPTPROTECT_UI_FORBIDDEN`, com
entropia de domínio/UUID da instalação. Exigem UUID original, plaintext 1–4096
bytes e ciphertext até 16384. Corrupção, identidade divergente ou OS indisponível
falham sem fallback, nova chave ou adoção. Fora de Windows o módulo recusa operar.

**Não persiste secrets.bin nem configura ACLs.** Machine DPAPI não isola usuários
locais que consigam ler o ciphertext: configuração/diretórios/arquivo precisam
DACLs do serviço instalado, SYSTEM e administradores, antes de gravar segredos.
O módulo `managed` acrescenta persistência/ACLs e identidade original; validação
sob conta virtual realmente instalada continua pendente. A limpeza dos buffers
nativos é limitada pelo teto do módulo e precede LocalFree; cópias Go/driver/OS
não têm garantia de zeroização.

## Validação e próximos gates

Ensaios só com identidades/dados sintéticos e PostgreSQL isolado. Cobrem envio
completo, perda do SUCCESS após commit de reserva e upload, consulta depois de
reabrir, falha SQL após selar bytes e Complete explícito, e 404 sem autoridade de
retry. POST e PUT continuam únicos nos casos de perda. Spool tem testes nativos
de saída de processo sem Close em três estados persistidos e rollback de migração
com trigger sintético. DPAPI é exercitado de verdade no Windows amd64/386; não
é prova entre contas de serviço, restauração de máquina ou queda elétrica.

A distribuição exige certificado/serviço **aprovado** de assinatura Authenticode
para agente, updater e MSI, além da custódia independente das assinaturas de
release. Não instalar certificado autoassinado na confiança do Windows, criar
identidade substituta ou retirar a verificação para contornar falta de acesso.
Inventário de certificados é runtime, não garantia permanente documentada aqui.

O wire continua `parquet_wire_approved:false`, a origem real requer endpoint e
conta autorizados e a camada analítica precisa suas regras/fences homologados.
Nenhum desses gates é suprido pelos testes dos módulos acima. Produção, ERP real,
credenciais existentes e serviços Windows não foram modificados neste incremento.
