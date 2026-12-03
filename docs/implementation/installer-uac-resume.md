# Entrada UAC e retomada do instalador original

## Estado e limite de aceite

**Implementado em fonte e candidatos privados x64/x86; não homologado em instalação
operacional.** `cmd/setup-journey` agora liga custódia pré-UAC, elevação nativa,
revalidação pós-UAC, requisitos nativos e controlador gráfico com retomada por
capacidade original viva. Preview de Downloads não é substituído. O código do
editor continua vazio: entrada operacional recusa, sem criar estado ou pedir
UAC. Contratação de assinatura permanece TD-WIN-001 adiada, não gate de fonte.

[ADR0042](../adr/0042-guarded-uac-and-original-guardian-resume.md) ·
[Árvore nativa](installer-process-tree.md) · [Entry e pré-handoff](installer-native-entry.md).

**Incremento posterior:** por autorização dos passos1–2, existe agora uma
[edição LAB separada](installer-lab.md) com pacote unsigned integrado e namespace
próprio. Isso não muda o gate/editor de produção descrito aqui, não autentica
publisher e ainda não foi executado como instalação.

## Custódia antes e depois do UAC

`internal/setupelevation`:

1. `AdmitSelf` com pin DER SHA256 compilado e provider primário WinTrust.
2. Caminho do OS, drive fixo NTFS, arquivo único/regular até192MiB e ancestrais
   no-follow sem compartilhar write/delete. Mantém a origem, sem trocar ACL.
   Guarda VolumeSerial/FileIndex/SHA256; recheck antes do UAC e após handshake.
3. Requisitos somente leitura: Windows10/Server2016 build14393+ e .NET Framework
   4.8 (`HKLM` Full/Release DWORD ≥528040, view32 fixa). Sem download/repair.
4. Parent cria pipe local exclusivo/reject-remote com DACL de usuário/SYSTEM/BA.
   Sessão PID+nonce pública e limitada é a única opção **interna** aceita pelo
   filho; não contém senha/código/path/URL/conta nem constitui autoridade.
5. `ShellExecuteExW` verb runas do arquivo EXATO retido, diretório System32 do OS,
   COM STA e NOCLOSEPROCESS/NOASYNC. Não é orientação para runas manual. Um único
   pedido nativo; recusa/erro não relança nem muda credencial/confiança.
6. Parent confere PID do cliente pipe contra a handle original do ShellExecute.
   Filho confere PID nativo do servidor. Ambos verificam por OS a imagem do par,
   editor primário e os mesmos Volume/FileID/SHA256. Nenhum dado da sessão pública
   pode substituir essa verificação. Cliente usa SECURITY_IDENTIFICATION.
7. Após grant, filho cria/entra em job sem limites kill/breakaway; antes de qualquer
   escrita de instalação duplica ao pai somente QUERY/READ_CONTROL. Pai confirma
   que o job contém apenas o PID original e envia ACK uma vez. ACK perdido não
   é prova de que não houve despacho. Nenhuma handle herdada/configuração secreta.
8. Pai espera handle original **e** grupo original vazio. Query/close incertos
   mantêm processo/job/origem; não há kill/restart/reboot ou descarte em timeout.
   Brokers SCM/MSI continuam sujeitos aos fences/reconciliação próprios.

Diretamente elevado ainda precisa do mesmo editor/origem/requisitos e grupo
nativo. Em ambos os casos somente depois vêm admissão e staging BA/SYSTEM,
config/dependências CLR seladas, host WPF e worker fechado já existentes.

## Pausa, falha gráfica e nova execução

- Entry elevado cria coordenador local FIRST_INSTANCE, BA/SYSTEM, nome derivado
  da imagem original, antes de tentar o stage. Ausência desse pipe **não** prova
  quiescência e não permite preparar substituição para admissão consumida.
- WPF distingue Complete válido (0), interrupção/incompleto conhecido (72) e
  desconhecido/falha (73/erro). Complete exige todas as provas já validadas pelo
  controlador; simples saída zero nunca é aceite de serviço/banco/central.
- `RunContinuable` reserva72 apenas para controle do host gráfico, com árvore
  original comprovadamente encerrada. Nunca converte3010/erro MSI em sucesso.
- A abertura da autoridade, antes de chamar o runner WPF/backend, pode retornar74.
  Somente no primeiro handoff, após saída/árvore/close nativos confirmados, essa
  falha encerra as guardas e continua erro, sem manter guardião inutilizável.
  Arquivos e admissão consumida ficam intactos: não é reset nem permissão de nova
  preparação. Sessão retomada preserva retenção por possíveis efeitos anteriores.
  Falha do runner ou de Dispose permanece58 e não pode emitir74. Ver
  [falha inicial tipada](installer-initialization-failure.md).
- Falha conhecida da UI com árvore encerrada continua retornando **erro**, com
  `handoff_unconfirmed:true`; `ReconciliationAvailable` mantém a custódia viva,
  sem chamar isso de pausa ou etapa concluída. Lifetime/query/close nativos
  desconhecidos não ganham essa capacidade e permanecem em quarentena.
- Pausa/falha reconciliável mantém guardião nativo e pai UAC ativos, sem instalar
  serviço, auto-start ou tarefa. Confirmação gráfica avisa essa retenção; senha/
  código são limpos. Não há expiração que abandone guardas nem avanço automático.
- Abrir o MESMO instalador faz nova admissão/UAC quando necessário. O novo processo
  confere PID/editor/arquivo do guardião; ele verifica o novo cliente do mesmo
  modo. Só um pedido fixo de continuação é aceito enquanto pausado. UI ativa
  responde busy e não cria outro stage/worker. Permissão de foreground é apenas
  best-effort, sem input injetado ou ativação forçada.
- O pedido acorda o guardião original, que chama `Lease.Next`: nova consulta ao
  job original, transferência única, novo intent numerado até32, mesmo stage/
  pacote/identidade, sem reextrair ou repetir efeitos. Nova UI começa por Inspect;
  Resume reconcilia originais, não libera replay. Falha anterior fica preservada.
- Término completo fecha coordenador, escopo/stage e origem. **Perder o guardião**
  ou a capacidade original continua fail-closed: `RecoverPrepared` só recupera
  preparação nunca despachada. Não usar resultado/zero/PID/job-name para escapar.
  Não há retomada automática depois da perda de todos os detentores de prova.

ACK de encaminhamento/busy só confirma tratamento da invocação, não instalação
concluída. O aceite do produto continua vindo da verificação fresca conta/imagem/
DB/presença local-central, não do exit code do launcher ou do coordenador.

## Pipeline de candidato assinado, sem aquisição de certificado

`scripts/build_installer_journey_release.py` e `scripts/sign_installer_file.ps1`
implementam a ordem agente/updater → MSI files-only → host WPF → loader nativo.

- Pin vem exclusivamente do literal revisado `internal/setuppublisher/admit.go`.
  Pin vazio recusa **antes** de criar diretório/compilar/enumerar certificados ou
  acessar chave. Nenhum parâmetro/env/receipt escolhe editor/chave/senha.
- Seleção exige um certificado exato no `CurrentUser\\My` do operador com
  provedor privado já autorizado. PIN/autorização de hardware pertencem ao UI
  local Windows/CSP. Não gera/importa/exporta certificados nem altera confiança,
  acesso a chave ou credenciais SSH. Não há retry da assinatura falha.
- SHA256 na assinatura, cadeia NotRoot e timestamp obrigatório. Windows PowerShell
  5.1 exige `http://` em TimestampServer; somente digest/assinatura pública vai à
  TSA fixa, cujo countersigner deve verificar. Isso **não** muda HTTPS do central
  nem permite tráfego de dispositivo/credencial por HTTP.
- Depois de CADA assinatura, `cmd/setup-qualify` verifica o primary-provider
  WinTrust contra o MESMO pin fonte, independentemente do objeto retornado pelo
  cmdlet. Flags/receipts/subject/timestamp certificate não substituem essa prova.
- Recursos são embutidos somente após qualificação das assinaturas anteriores;
  o bundle é recalculado dos bytes reais assinados. Recibo intermediário não é
  editado para fingir aprovação; artefatos falhos são preservados, não sobrescritos.
- Somente consulta estática final é executada. Recibo de candidato qualificado
  mantém `operational_acceptance:false`; não instala ou roda o setup por conta própria.

Referências: [ShellExecuteExW](https://learn.microsoft.com/en-us/windows/win32/api/shellapi/nf-shellapi-shellexecuteexw),
[Set-AuthenticodeSignature5.1](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.security/set-authenticodesignature?view=powershell-5.1),
[Job Objects](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects).

## Qualificação e pendências reais

`.tools/installer-resume-v1/validated-04/receipt.json`:41 verificações exit0,
113 casos/subcasos de staging por arquitetura, sem skips; suites de custódia/
coordenador/entry/qualifier x64/x86,16 casos pacote WPF,14 bridge e4 controlador,
MSIs reais compilados/consultados read-only, quatro binários de produto e dois
hosts/loaders recompilados. Linux isolado não root/read-only/network-none/sem caps,
vet, sintaxe, contratos Python e recusa da assinatura antes de acesso a chave.

**Também houve UAC nativo real em x64 e x86**, separado da suite automática:
`uac-real-amd64-01/` e `uac-real-386-01/`. As fixtures executam o MESMO wrapper
ShellExecuteEx/COM/pipe/origem/grupo; o filho confirma seu token elevado. Resultados
confirmaram pares/arquivo original, saída do root+grupo e fechamento da custódia,
sem hold/kill. Go fixtures explícitas usam verifier de arquivo sintético **sem
alegar editor positivo**; não instalam produto, não escrevem no System32, não
executam WPF/MSI/SCM/banco/ERP/central nem acessam o arquivo aposentado.
As intenções one-shot, hashes e resultados são preservados; não replayar helpers.

O experimento `job-lifetime/` confirmou empiricamente que nome de job ausente não
prova término de processo associado. Não alterar esse limite para liberar crash.
UAC API comprovado nessas fixtures **não** é qualificação assinada do setup nem
aceite de custódia BA/SYSTEM/CLR/serviços. Pin continua vazio e nenhum provedor de
assinatura/chave foi acessado ou confiança modificada.

Faltam qualificação assinada real e execução do pacote operacional com UAC, conta/ACL/
banco/updater-agent/central reais, limpeza autorizada imediatamente antes do teste
quando pronto, e ensaios operacionais de interrupção/falha. Para esse próximo
passo é necessário um meio Authenticode aprovado e autorizado localmente; não é
possível produzir aceite operacional mantendo o pin vazio. Não exigir compra
para continuar fonte ou substituir por raiz LAB/unsigned/bypass. Nenhuma limpeza,
revogação, código, pairing, ERP ou arquivo aposentado é alterado por esses builders.
