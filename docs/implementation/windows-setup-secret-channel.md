# Entrada gráfica de segredos — fonte/laboratório, não homologada

O bootstrap WPF tem modo explícito `--secret-input-mode pipe-v1`. O default
continua `terminal`, compatível com os payloads antigos. Não existe fallback de
pipe para terminal após erro. Não é distribuição funcional/autorizada.

## Interface e autoridade

- `SetupSecret` recebe `SecureString` de `PasswordBox.SecurePassword`, valida
  propósito/tamanho, escreve uma única vez e limpa os buffers que controla.
  A UI não acessa `.Password` nem converte o valor para `string` C#.
- Senha e convite são mascarados; convite conserva 24 DIP/negrito/altura 48.
  Campos são limpos após tentativa, troca de perfil, resultado incerto e saída.
- `SetupFlow` exige segredo do propósito correto em Configurar/Parear quando
  selecionado esse modo. Não substitui validação do perfil, confirmação explícita
  do destino ou bloqueio terminal após efeito incerto.
- `SetupSecretTransport` inicia o filho já verificado pelo adapter, sem shell e
  sem janela. `SetupChildProcess` usa `CreateProcessW`/`STARTUPINFOEX` e lista explícita
  dos três handles stdin/stdout/stderr; não usa herança ampla como fallback. Não cria listener ou endpoint
  nomeado. O segredo passa pelo pipe local herdado, nunca por argumento, variável
  de ambiente, propriedade MSI, arquivo temporário ou log.
- A autoridade continua a do chamador e dos comandos existentes. O frame **não
  autentica o pai nem concede acesso**. Acesso ao estado, identidade persistida
  antes de parear, assinatura, destino esperado e custódia continuam obrigatórios.

## Contrato binário `pipe-v1`

| Bytes | Conteúdo |
| --- | --- |
| 0–7 | ASCII exato `CRMFSEC1` |
| 8 | Propósito: 1 = senha de setup; 2 = convite de pareamento |
| 9–10 | Comprimento do corpo, uint16 big-endian |
| 11… | Corpo UTF-8 estrito, sem NUL/CR/LF |
| depois | EOF obrigatório; bytes adicionais ou segundo frame são recusados |

Senha: 1–1024 bytes. Convite: exatamente oito bytes, sem trim/normalização.
Comprimento é conferido antes da alocação. Erros retornam mensagem fixa e limpam
buffers parciais; não incluem conteúdo recebido. Chamadores Go limpam o corpo
após o uso. A UI C# limpa cópia de caracteres, bytes e alocação de marshaling.

No agente, `setup-init`, `setup-diagnose` e `pair` aceitam `--setup-input pipe-v1`, que é um
seletor **não secreto**. Modo omitido mantém o terminal sem eco. Nesse modo novo,
a entrada deve ser pipe e é validada antes de abrir/criar estado gerenciado;
Configurar continua diagnosticando a origem em modo RO antes de criar identidade.
`setup-diagnose` usa o mesmo propósito de senha, mas retorna sem criar/abrir estado;
é diagnóstico ERP explícito, não uma sonda sem rede. Seu uso exige suporte
confirmado no payload. [Testes adicionais e limites](windows-installer-next-three.md).

`setup-input-capabilities` e `setup-input-check --purpose configure|pair` são
sondas sem estado/ERP/rede. A segunda consome apenas frame e retorna status fixo;
não chama setup/pair, não lê perfil e não cria identidade. O builder usa somente
segredos fictícios nessas sondas e em fixtures de controlador/UI.

## Falhas, limites e gates

- stdout/stderr do filho são drenados sem exibição/persistência, em buffers de
  memória limitados, não acumulados. O resultado operacional continua sendo o
  sucesso explícito do comando existente, não texto de log.
- EOF vem do fechamento do stream binário, sem `StreamWriter`/BOM. Espera do
  processo é limitada; timeout, quebra ou resultado não zero não autorizam retry.
  Não mata, reinicia ou recria estado. Um filho pode continuar após incerteza;
  conservar journal/identidade e consultar explicitamente. Contexto/timeout não
  prova cancelamento de I/O nativo. Um produtor arbitrário que não fecha o pipe
  pode bloquear a leitura: não é timeout garantido do leitor Go.
- Limpeza é melhor esforço dos buffers possuídos. Não promete apagar todas as
  cópias internas de CLR/Go, driver SQL, sistema, IME, clipboard, dumps ou memória
  sob debugger/administrador comprometido. `store.Pair`/drivers existentes podem
  exigir strings internas. Não há resistência declarada a pai/filho comprometido.
- Assinatura e custódia do executável/DLLs antes da elevação continuam pendentes.
  A lista nativa `STARTUPINFOEX` foi implementada e testada com marcador sintético,
  controle positivo e pais CLR de 32/64 bits. Isso restringe este filho, não todos
  os launchers concorrentes do processo. Ambiente/token herdados, substituição do
  binário, interceptação, acessibilidade, crash e conta virtual real continuam
  pendentes. Não é auditoria Windows completa. `wintrust.dll` e os imports nativos
  do novo helper declaram busca `System32`; isso não resolve DLLs/configuração CLR
  carregadas antes dos guards. [Achados, prova e limites](windows-installer-security-review.md).
- O metadata embutido mantém **`setup_secret_channel_approved:false`** e o adapter
  recusa operação nesse modo. Isso é adicional ao `signed:false`/bloqueio LAB.
  Compilar, passar testes ou assinar isoladamente não homologam esse canal.
- Novos agentes/updaters/MSIs usam pasta versionada separada e payloads
  correspondentes. Não substituem `bin/`, a instalação antiga ou seu journal.
  Nenhuma atualização da instalação LAB foi implementada por esse recurso.

## Build e evidência

```powershell
python scripts/build_agent_setup.py --ui wpf --secret-input-mode pipe-v1 --wpf-package-directory <cache-offline> --version <versao-lab> --central-origin https://ingest.synthetic.invalid --amd64-msi <novo-pacote>\amd64\agent.msi --amd64-agent <novo-pacote>\amd64\agent.exe --386-msi <novo-pacote>\386\agent.msi --386-agent <novo-pacote>\386\agent.exe --output <nova-pasta>\CRMF-Setup-WPF-lab.exe --lab-unsigned
```

Exige capacidades exatas nos dois agentes e interoperabilidade C#→Go com senha
ASCII/Unicode/limite, convite e rejeição de propósito trocado. Executa console
não elevado, controlador em memória e sondas sem estado, **nunca** o WinExe
operacional, setup/pair, MSI, SCM, ERP ou central. O recibo distingue suporte no
fonte e `secret_channel_security_accepted:false`.

Ver [bootstrap e demais gates](windows-wpf-bootstrap.md). Não executar esse pacote
no PC de trabalho; não contornar bloqueios Windows nem iniciar o serviço.
