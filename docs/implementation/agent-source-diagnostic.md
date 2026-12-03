# Agente Windows — diagnóstico local da fonte

Primeiro incremento do item 7 do [plano ativo](pilot-two-phases.md). Implementa
`agent diagnose`, não captura, serviço instalado, lote, pareamento ou envio.
A especificação do agente continua vigente; o item 7 permanece aberto.
Agora há também o comando separado [capture-local](agent-local-capture.md),
experimental/sem envio; isso não muda o caráter metadata-only de `diagnose`.
O [source-clock protegido e assistido](agent-source-clock.md) reutiliza esse
preflight antes de amostrar NOW/UTC da origem; não é agendamento/captura automática.

## Uso assistido

Compile com `make agent` (ou `python scripts/tasks.py agent`). Em PowerShell,
use um arquivo JSON **sem segredos**, por exemplo:

```json
{
  "host": "127.0.0.1",
  "port": 3306,
  "database": "gerente",
  "user": "crmf_agent_reader",
  "source_store": 4,
  "timezone": "America/Sao_Paulo"
}
```

```powershell
.\bin\windows-amd64\agent.exe diagnose --config .\source-diagnostic.json
```

A senha é digitada exclusivamente no terminal nativo, sem eco. Não há flag,
variável de ambiente, DSN livre ou arquivo de senha. Redirecionar stdin é
recusado; Git Bash/Mintty pode não oferecer o terminal nativo necessário: use
PowerShell. O buffer de entrada é limpo ao terminar; o driver precisa de uma
cópia em memória durante a conexão. Não existe garantia de apagamento seguro
da memória gerenciada pelo Go/driver.

Configuração exige os seis campos exatos, sem duplicatas, null, documentos
adicionais ou mais de 4 KiB. Host aceita somente IP numérico loopback, inclusive
`::1`; não aceita DNS, LAN ou Internet. Esta restrição evita transportar a senha
para uma fonte remota sem um caminho TLS aprovado. O primeiro perfil é MariaDB
**10.4.x**, schema `gerente`, timezone do piloto. Outros perfis não são inferidos.

O comando **não** cria/recupera contas, concede privilégios, abre portas, muda
rede do Docker ou altera `read_only` global. Requer endpoint TCP local já
autorizado e um usuário próprio somente leitura. Uma cópia socket-only não se
torna acessível pelo Windows por executar esse comando. Não desbloqueie nem
redefina uma identidade de sondagem aposentada para adotá-la no agente.

O administrador autorizado deve provisionar a conta separadamente, sem entregar
senhas ao assistente. Este incremento aceita exatamente SELECT em
`gerente.movment`, sem GRANT OPTION, outras tabelas, privilégios globais/de schema/
de coluna ou roles ativas/disponíveis. Usuários administrativos são recusados.
Não há instrução para alterar automaticamente uma instalação ERP existente.

## O que é comprovado

`Diagnose` de `internal/agent/source` usa conexão dedicada, pool máximo 1, deadlines de conexão/
leitura/escrita e limite total de 20 segundos. Não há repetição de aplicação.
Em transação **READ ONLY / REPEATABLE READ**, com instruções limitadas a 5 s:

- confere usuário efetivo e privilégios próprios por metadata, sem `SHOW GRANTS`
  (que poderia revelar hash de autenticação), nem leitura de credenciais;
- lê somente metadata das 12 colunas candidatas, PK e índice de paginação;
- passa a declaração real ao construtor estrito `soldmap.New` e exige InnoDB;
- aceita índice BTREE não único `filial_id(filial_id,data_hora)` ou sua extensão
  por `movment_id`, sem prefixos; isto não é EXPLAIN ou prova de desempenho;
- exige confirmação de ROLLBACK antes de emitir um relatório positivo.

Nenhum SELECT de linhas comerciais, cliente final ou XML é executado.
Identificadores SQL são fixos; filtros de conta são parâmetros. Não há DDL,
DML, `SET GLOBAL`, CALL, modificação de cursor ou acesso à VPS.

Qualquer falha retorna relatório zero e erro sanitizado, sem DSN, senha,
endereço, identidade ou mensagem bruta do driver. O JSON de sucesso explicita
`scope=connection_metadata_only`, `business_rows_read=0` e
`production_capture_approved=false`. CLI: saída 0 = diagnóstico positivo,
1 = diagnóstico não confirmado, 2 = uso/configuração/terminal inválido.

Esse resultado não é autorização para captura: não prova existência/vínculo da
filial configurada, tenancy, plano, lookback, freshness futura, snapshot de
metadata, completude, MVCC sob escrita ou correção financeira. O adapter
[capture-local](agent-local-capture.md) tem seus próprios limites, revalidação e
conservação do bruto; ainda não autoriza coleta de produção.

## Evidências e limites deste incremento

Testes unitários exercitam contrato fechado, opções do driver, RO/RR,
privilégios/roles excedentes, drift de coluna/PK/índice/engine, erro tardio,
ROLLBACK incerto e ausência de relatório parcial. CLI verifica comandos offline,
recusa de segredo em flags, sanitização e limpeza do buffer de senha.

O ensaio opt-in abaixo cria **seu próprio** MariaDB 10.4.34 em tmpfs, com nome,
CID, imagem e label conferidos. Publica somente uma porta loopback efêmera e
inicia esquema vazio inventado e insere201 linhas sintéticas para testar também
a captura local em duas páginas; não recebe DSN nem alvo externo. Senha temporária
é gerada em memória e enviada por stdin, nunca argv/ambiente/log. Ao final,
remove somente esse container sintético. Requer Docker local e imagem já
presente: não faz pull automático.

```sh
CRMF_AGENT_SOURCE_FIXTURE=1 go test -tags=integration ./internal/agent/source -run TestMariaDBDiagnosticTCP -count=1 -v
```

Foi executado no Windows contra TCP real, incluindo recusa após conceder INSERT
e após alterar um tipo de coluna na fixture. O ensaio mantém a fixture
**globalmente gravável**, comprovando que o agente exige a própria sessão RO,
sem modificar a disponibilidade de escrita do ERP.

Durante o desenvolvimento esse ensaio identificou `charset` incorretamente
tratado como variável de servidor no uso direto de `mysql.NewConnector`.
A correção usa a opção tipada `mysql.Charset`; o ensaio real passou depois dela.

Continuam pendentes: custódia DPAPI/ACL de serviço e configuração persistente,
pareamento, vínculo e sequência de produção, wire homologado, upload, serviço
Windows e instalação assistida. Captura/Parquet/SQLite e inspeção/abandono local
assistidos estão no [incremento separado](agent-local-capture.md), sem envio. Nenhuma dessas
etapas é implementada implicitamente pelo diagnóstico interativo.
