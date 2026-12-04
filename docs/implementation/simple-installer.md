# Instalador simplificado do agente (piloto)

Substitui, para o piloto, a jornada de 40 telas, o bootstrap do updater e a
edição LAB. O código antigo continua no repositório até ser arquivado.

## O que a pessoa na loja faz

1. Abre `CRMF-Agente-<versão>-x64.msi` e confirma o UAC.
2. **Conectar à loja**: digita o código de pareamento do QG e a senha do usuário
   de leitura do ERP. Porta (3306) e usuário (`crmf_leitura`) vêm preenchidos.
3. **Instalando**: o MSI copia o agente, registra o serviço e roda a configuração.
4. Aparece uma mensagem com o resultado: "Loja conectada" (rede e loja vindas da
   central) ou o que deu errado. Depois, a tela "Instalação concluída".

Se algo falhar, os arquivos ficam instalados. **Menu Iniciar → CRMF → Configurar
CRMF** abre a mesma configuração no console (pede o UAC) para tentar de novo.

## Como funciona

- `installer/simple/CrmfAgente.wxs`: MSI WiX padrão, sem extensões. Instala
  `agent.exe` em `Program Files\CRMF Agente`, registra `CRMFAgent`
  (`NT SERVICE\CRMFAgent`, início automático) e cria o atalho. `MajorUpgrade`
  cuida das atualizações; em atualização a tela de conexão é pulada.
- Após registrar o serviço, duas ações elevadas obrigatórias preparam a execução:
  `setup-service-recovery` configura a API nativa SCM (reinício em 60 s na primeira,
  segunda e demais falhas, reset em 86400 s, inclusive saídas não zero sem crash);
  `setup-logs --state ...` cria/valida o sidecar privado completo, com marcador e ACL
  para SYSTEM, administradores e o SID fixo de `NT SERVICE\CRMFAgent`.
  Falha nessas ações impede concluir o MSI. Não iniciam o serviço, acessam ERP ou
  criam identidade. As tabelas MSI ServiceConfig não são usadas (aviso WiX WIX1149).
- O sidecar permanece em `C:\ProgramData\CRMF.logs`, fora do inventário de estado
  para preservar rollback. Diretórios existentes inseguros/parciais não são adotados.
  O JSONL registra início e resultado de ciclo; o resultado inclui `duration_ms`.
  Eventos de Aplicação 100/101 indicam falha de ciclo/heartbeat, e 102 identifica a
  etapa que interrompeu a execução para inspeção, sem texto do ERP. O evento 104
  registra falhas cold. Eventos 101/104 incluem etapa e motivo fixos (`http_404`,
  `day_still_hot`, `checksum_mismatch`, etc.), nunca corpo HTTP ou erro do ERP;
  o mesmo par etapa/motivo gera no máximo um evento a cada 15 min por processo.
- `agent setup` (`cmd/agent/setup.go`), rodado pelo MSI como SYSTEM:
  1. se o serviço já está rodando, não faz nada;
  2. se já existe `C:\ProgramData\CRMF`, retoma: pareado → só inicia o serviço;
     pareamento incerto → confirma com a chave original; só iniciado → pareia;
  3. senão: valida o código na central (`/v1/devices/install/prevalidate`, não
     consome o código), testa o ERP (`source.Diagnose`), grava a configuração
     protegida (`managed.Create`, DPAPI), pareia e inicia o serviço.
  Nunca apaga nem substitui estado existente.
- Resultado sem segredos em `C:\ProgramData\CRMF-Setup\resultado.json`;
  `agent setup-result` mostra a mensagem. Sucesso grava
  `HKLM\SOFTWARE\CRMF\Agente\Configured=1`.

## Gerar o MSI (Windows)

```
python scripts/tasks.py installer  # versão 0.4.2, x64 e x86; não instala
# Para outra versão:
python scripts/build_simple_installer.py --version 0.4.2
python scripts/build_simple_installer.py --version 0.4.2 --architecture 386
```

Saída em `dist/`. `--origin` troca a central (padrão `https://api.crmfarma.app.br`).

## Arquivos privados sob SCM (F6b)

O descritor anterior usava `Token.IsElevated()` para escolher `BA` como dono.
Ele confundia token completo de serviço com associação habilitada ao grupo
Administradores: atribuir `BA` sem essa autoridade pode falhar com
`ERROR_INVALID_OWNER` (1307), mesmo tendo Full Control no diretório. A correção
consulta `CheckTokenMembership` no token efetivo: instalador administrador mantém
`BA`; conta virtual usa seu próprio SID. SYSTEM/BA/serviço continuam sendo os
únicos principais permitidos; o SID do serviço não é duplicado na DACL.
**A reprodução SCM local permanece pendente até executar o teste elevado**;
1307 é a causa prevista por esse caminho, não um código recuperado do campo.

`Begin` cria o Parquet privado antes do INSERT. Falha confirmada da transação
remove apenas esse arquivo novo; commit incerto preserva-o e bloqueia o handle.
Na abertura com escrita, somente `reading` sem arquivo, com rows/bytes zero e
sha vazio é abandonado pelo protocolo existente (migração aditiva v2, sequência
preservada). Arquivo existente, mesmo vazio, não é recuperado automaticamente.
Inspeção read-only não altera o catálogo. Evento 103 informa o abandono sem IDs,
caminhos ou valores de origem; se o Windows Event Log estiver indisponível,
o marcador durável `abandonment` ainda registra a decisão.

Diagnóstico usa etapas fixas `spool_criar_lote`, `spool_criar`, `spool_abrir`,
`spool_verificar`, `privatefs_criar_arquivo`, `privatefs_criar_diretorio`,
`privatefs_trava`, `privatefs_dono`, `privatefs_dacl`, `privatefs_pais`,
`privatefs_tipo`, `privatefs_local`, `privatefs_token`, `privatefs_seguranca`,
`privatefs_descritor` e `log_abrir`, com `win32=N` (zero = recusa de política/sem
código nativo). Não interpola mensagens nativas/SQLite nem caminhos do ERP.
MSI registra `%SystemRoot%\System32\EventCreate.exe`, REG_EXPAND_SZ, CustomSource=1
como `eventlog.InstallAsEventCreate`; teste nativo `FormatMessage` verifica todos
os IDs usados. Isso valida o recurso de mensagens, não uma instalação/consulta
real do Visualizador nesta sessão.

Autoteste em terminal Windows **administrador**, Go no PATH, sem ERP/rede:

```powershell
$env:CRMF_SERVICE_INTEGRATION = '1'
go test ./internal/agent/privatefs/servicetest -run TestVirtualServicePrivateFiles -count=1 -v
```

Ele gera um executável de teste com SID calculado de `CRMFAgentTest` (override
somente por linker, nenhum seletor runtime do agente), prepara spool e marcador
de log elevados em nonce próprio sob Program Files e registra a conta virtual
real. Confere o SID usuário do token SCM, executa Open/Begin/Append/Seal e grava
JSONL em dois inícios, verifica recibos/bytes e remove serviço/nonce ao final.
Não altera `CRMFAgent`, evidência local ou ProgramData. Sem elevação, opt-in falha
explicitamente; a suíte comum faz skip. O workflow Windows exige ambos os arches.

Leituras auxiliares F6b: pacotes privatefs/spool/runlog/managed, serviço e testes
vizinhos, testenv, build/MSI/CI, harnesses, glossário e ADR0044 (necessários para
preservar custódia, formato e instalação).

## Lote hot e prazo do ciclo (F9)

O sincronizador automático grava cada página já lida por `StageSyncBatch`, sem
encadear Begin/Append/Seal/Prepare canceláveis. Antes de admitir a página, respeita
cancelamento/prazo. Depois, somente a gravação local usa `context.WithoutCancel`:
Parquet completo, fsync/close e uma transação SQLite para lote ready, request,
inline pending e intenção de checkpoint. Não publica reading nem ready sem intent.
Uma falha confirmada da transação remove apenas o arquivo novo; commit incerto ou
falha real de disco preservam evidência e exigem inspeção. Não há garantia de
transação distribuída filesystem/SQLite contra energia perdida/exclusão externa.

O prazo de 90 s continua valendo para ERP/rede e para admitir novo trabalho. Se
vencer durante a gravação local, ela termina; a rede não é iniciada com contexto
expirado, e o próximo ciclo retoma a mesma chave pending. O checkpoint só avança
após recibo confirmado. O limite de linhas/bytes por lote não foi ampliado.
As APIs diagnósticas de captura parcial mantêm preservação para inspeção; não
fazem parte dessa unidade de gravação do sincronizador automático.

## Limites aceitos no piloto

- MSI sem assinatura: o Windows mostra o aviso do SmartScreen.
- A senha do ERP vai do MSI ao `agent setup` pela linha de comando de um processo
  SYSTEM (não visível a usuários comuns; propriedades ocultas nos logs do MSI).
- Sem updater automático: atualizar = rodar o MSI novo.
- Servidor do ERP precisa ser este computador e o banco `gerente` (regra já
  existente em `source.Config`).
- A coleta contínua depende do que o serviço do agente já faz hoje (presença e
  envio de lotes preparados); o instalador não muda isso.
