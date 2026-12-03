# Backups criptografados

[ADR0024](../adr/0024-encrypted-backup-artifacts.md),
[publicação do piloto](pilot-vps-release.md) e
[demanda de tela de download](backup-download.md).

## Implementado e testado

`internal/backup` e `cmd/crmfbackup` pertencem à operação privilegiada; a API não
os expõe nem recebe identidade privada. A biblioteca age v1.3.2 está fixada no
Go module; a CLI oficial age também é tool fixada, para o teste humano local.
Usa-se a identidade Ed25519 dedicada já criada pelo operador, sem regenerar ou
reutilizar sua chave SSH de login. Documentação primária:
[age/SSH](https://github.com/FiloSottile/age#ssh-keys).

- Destinatário público é validado e sua impressão digital fixada por processo.
- Diretório existente privado, sem symlinks; artefato recebe UUID do servidor.
- Producer escreve diretamente no encryptor; pg_dump nunca vira arquivo plaintext
  no backup. Limite de ciphertext por artefato (default CLI 1 GiB, máximo 10 GiB),
  contexto limitado e erros genéricos. Orçamento global/disco/retenção ainda pendem.
- Captura control/analytics exige pg_dump custom (`PGDMP`) e sucesso do processo;
  entrada vazia, erro de pg_dump, interrupção, budget e arquivo truncado não viram
  manifest de sucesso. O manifest só aparece após fechamento age, fsync e hard
  links sem substituição. Falha tardia é escrita incerta: inspecionar, não apagar.
- O arquivo `.age` e manifest `.json` são privados. Open valida esquema canônico,
  integridade, tamanho e symlinks, mantendo o mesmo descriptor verificado. Checksum
  detecta corrupção, não substitui a autenticação age nem assina metadados.
- CLI `create` é Linux/operador-only e usa apenas serviços libpq fixos
  `crmf_backup_control`/`crmf_backup_analytics` em PGSERVICEFILE e PGPASSFILE privados.
  Não herda PGOPTIONS/PGPASSWORD nem imprime stderr/conteúdo de erro do processo.
- Não há restore automático, delete/retention, agendamento, API ou tela de download.

## Provas executadas

1. Chave pública real do operador conferida; a privada **não foi aberta pelo agente**.
2. Testes de streaming com destinatário SSH, chave errada, corrupção, manifests
   ambíguos, limites, produtor falho, ausência de conteúdo e cancelamento.
3. Linux não privilegiado, root read-only e **sem rede**: initdb descartável →
   pg_dump real → age → verificação do artefato → decriptação autenticada completa
   → pg_restore em outra base descartável. Valores `-1.2345`, NULL e zero explícito
   foram preservados. Nenhuma base/volume CRMF persistente foi acessado nesse teste.
4. Probe sintético foi criptografado para a chave pública REAL em
   `.tools/pilot/recovery-probe/`; não contém dados de produção ou segredos.

Logs privados: `.tools/vps-backup-{unit,go,lint,postgres-linux}.log`.
O caso PostgreSQL usa identidade sintética em memória; a correspondência com a
identidade real do operador foi conferida pelo passo humano abaixo: o registro
público de sucesso foi validado contra o probe em 27/11/2026, sem abrir a privada.

## Prova humana executada — procedimento reproduzível

No PowerShell: `& .\\scripts\\verify_backup_recovery.ps1` a partir da raiz do repo.
O helper chama a CLI oficial age e pede a frase somente no terminal local;
a chave privada permanece no PC. Ele verifica hash/identificação do probe antes,
compara o plaintext sintético esperado depois da autenticação completa e remove
somente o plaintext temporário criado por essa execução, nunca a identidade.

Sucesso gera apenas `.tools/pilot/backup-recovery-verified.json`, com ID, hashes e
hora do teste; não persiste frase ou conteúdo privado. Não executar este helper
pelo agente, capturar passphrase em logs ou enviar o arquivo privado ao chat/VPS.

## Trabalho pendente por fase

**Fase 1, item 5 — proteção básica aplicada ao material atual em 27/11/2026:**
credenciais PG novas foram seladas pelo preparador; a chave MFA original e o
marker tenant também têm cópia age privada na VPS. A identidade privada segue
fora do host. Há também cópias individuais control/analytics (pg_dump custom →
age, sem plaintext em disco), ainda sem restauração/coerência do conjunto.
Cópias do mesmo host não são offsite. Atualizar ao emitir contas/credenciais; veja
[instalação parcial](pilot-vps-installation.md).

O tipo `postgres-credentials` é privilegiado e contém segredos: seu armazenamento
é separado dos dumps e **não pode entrar na futura BKPDL-01**. As bibliotecas não
fornecem autorização HTTP por si só.

**Fase 2, item 10 — backup e recuperação coordenada completa**, movida para o
último item do [plano ativo](pilot-two-phases.md) por solicitação do operador:

- Rotina completa, retenção, monitoramento e teste com os bancos publicados.
- Consistência entre control/analytics/custódia: dumps individuais não fornecem
  snapshot atômico entre bases. Definir quiescência/coordenação antes de rotular
  um conjunto como restaurável. Custódia exige recuperação privilegiada separada
  e não entra na futura tela pública de download.
- Download/conservação de uma cópia fora da VPS, RPO/RTO e restauração do conjunto
  completo em ambiente isolado; armazenamento local não protege da perda do host.

Existem cópias criptografadas básicas de custódia e dumps individuais na VPS,
não um conjunto coordenado de recuperação dos bancos/chaves/credenciais. O item 5, BKPDL-01 e o item 10 continuam abertos.
