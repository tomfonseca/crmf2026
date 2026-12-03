# Admissão do editor Windows — fonte bloqueado sem editor autorizado

## Estado

`internal/setuppublisher` verifica identidade do editor por certificado, além da
integridade do bundle. O pin público **continua vazio**, como constante de fonte.
Nenhum certificado de produção foi fornecido/configurado, chave gerada, raiz
importada ou autoridade LAB substituta criada. Não há novo comando operacional.

A entrada pública de `setupstage.Prepare` agora exige `AdmitSelf` **antes** de
conferir/copiar o bundle ou criar qualquer coisa em ProgramData. O guard da
admissão é conservado até a saída conhecida do filho. O handoff nativo exige
`AdmitWorker` do **mesmo editor** antes de CreateProcess; os read guards do staging
continuam protegendo o worker após o check de assinatura.

Com o pin ausente, as duas APIs recusam **antes de abrir arquivos**. O inspector
`cmd/setup-loader` continua separado: não importa o stager nem eleva/executa worker.
Essa integração de gates em fonte não torna o inspector um instalador funcional.

## Identidade e vínculo da verificação

- Pin: 64 caracteres hexadecimais minúsculos não zerados, SHA-256 do DER do leaf.
  Não é CN/subject, issuer textual, impressão SHA-1 ou chave de pareamento.
- Só fonte/release revisado pode defini-lo. Não existe seleção em argv, ambiente,
  perfil, recibo, arquivo adjacente, CLI LAB ou `ldflags -X` sobre a constante.
- `AdmitSelf` resolve o caminho do próprio processo pelo OS. `AdmitWorker` aceita
  apenas o caminho que o adapter já selou; não expõe seletor no CLI.
- O candidato fica aberto somente para leitura sem share-write/share-delete;
  são recusados reparse no arquivo final, hardlinks, diretório, arquivo vazio,
  não-disco, tamanho acima de 192 MiB e sintaxe remota/relativa/ambígua. Requer
  drive fixo e Windows 10+. Isso **não é admissão da ACL dos ancestrais**.
- `WINTRUST_FILE_INFO` recebe o mesmo handle conservado, além do caminho.
  `WINTRUST_ACTION_GENERIC_VERIFY_V2`, `WTD_UI_NONE` e HWND sem UI; não há shell.
- `WINTRUST_SIGNATURE_SETTINGS` seleciona explicitamente assinatura primária 0.
  Sucesso exige WinVerifyTrust zero, state não nulo e índice verificado zero.
- Só então `WTHelperProvDataFromStateData` e `WTHelperGetProvSignerFromChain`
  fornecem o assinante primário 0, **não countersigner/timestamp**. O leaf vem
  dessa cadeia verificada; não há `CryptQueryObject`, subject ou catálogo fallback.
- Layouts conhecidos de `wintrust.h`, contagem/tamanho/ponteiros e erros do
  signer/leaf são conferidos. Alteração de ABI/provedor ou export ausente recusa.
  Só o primeiro leaf é lido; DER limitado a 64 KiB é consumido antes de fechar state.
- `WTD_STATEACTION_CLOSE` ocorre em todo VERIFY, inclusive falhas. Falha de close
  ou cancelamento invalida o resultado inteiro. Comparação do digest é constante.
- O guard retornado mantém o arquivo aberto. Cópias compartilham estado; close
  é único/idempotente e uma falha de close permanece erro, não vira sucesso.

A verificação pede revogação de cadeia (excluindo root por flag), cache local e
rejeição MD2/MD4 (`0x3080`). **Não** usa hash-only, no-policy-usage ou revocation-none;
cache indisponível não gera fallback para aceitar, buscar automaticamente outro
editor ou relaxar revogação. SDKs nativos podem exceder deadline do contexto;
cancelamento é rechecado após a chamada e o fechamento, não prova interrupção.

## O que isso não prova

Assinatura + leaf pin são um gate, não autorização de instalação/ERP. Permanecem:

1. Definir editor/certificado autorizado e admitir a política de revogação/distribuição.
2. Custódia de ancestrais da entrada **antes da elevação**, vínculo do caminho da
   imagem carregada ao handoff/UAC e revalidação posterior. O guard do publisher
   protege o arquivo final, não confere owners/DACLs de todos os pais nem resolve
   corrida de reparse em ancestrais mutáveis. O staging tem seus próprios pinners.
3. Integração da elevação e entrada operacional. O fonte não deve transformar um
   certificado/recibo fornecido pelo operador em root de confiança.
4. Prova real com binários assinados, revogação/cache, timestamp, múltiplas
   assinaturas, WDAC/AppLocker/MOTW/SmartScreen e ataques em Windows descartável.
5. Antirrollback/rotação de certificado, versão de produto e transição explícita
   do original unsigned LAB 0.1.0. Um leaf correto não resolve esses problemas.
6. Conta virtual/DPAPI/canal de segredos e primeiro ciclo operacional separado.

Não há alegação de imunidade a administrador hostil, máquina comprometida,
interferência SxS pré-entrada ou de ausência universal de I/O nativo de rede.
Não se alteram políticas, ACLs existentes, confiança do Windows ou Mark of the Web.
`setup_secret_channel_approved`, segurança e liberação operacional seguem falsas.

## Testes e evidência

- Contrato puro: pin vazio/zerado/case/hex/limites, recusa antes de abrir,
  falhas de provider/candidato, editor diferente, cancelamento, guard copiado e
  fechamento concorrente/erro persistente.
- API Windows **simulada em memória**: layouts x86/x64, parâmetros/handle/índice,
  recusa de state/signer/certificado errado, countersigner e erros; CLOSE em todo
  VERIFY, nenhum digest parcial após falha tardia. Não valida criptografia real.
- Primitiva real de arquivo **temporário sintético**, sem WinTrust: read guard
  recusa write/delete e hardlink. Nenhum arquivo assinado do sistema é consultado.
- Stager: recusa pública sem pin antes do FS e lifetime da admissão até a saída;
  erro no fechamento não é sucesso.

As suítes recusam token elevado. O runner aplica `asInvoker`, verifica PE nativo
e executa fixtures em amd64/386; **não chama o WinVerifyTrust real**, não cria
staging privilegiado, não inicia WPF, agente, MSI, SCM, ERP ou central.

```text
python scripts/test_setup_stage_windows.py --package setuppublisher --output-directory <novo-diretorio>
python scripts/test_setup_stage_windows.py --output-directory <outro-novo-diretorio>
```

O runner passou a aceitar somente esses dois pacotes enumerados. Não é runner de
comandos/paths arbitrários. `Prepare` público é chamado apenas no controle negativo
com pin vazio; as demais projeções de staging usam adapter em memória.
A prévia aprovada, worker bloqueado e instalação original permanecem separados.

Ver [ADR0039](../adr/0039-source-pinned-windows-setup-publisher.md),
[staging/handoff](windows-protected-staging.md) e [base nativa](windows-native-loader.md).

### Fontes primárias

- [WINTRUST_DATA e flags](https://learn.microsoft.com/en-us/windows/win32/api/wintrust/ns-wintrust-wintrust_data)
- [Provider do state verificado](https://learn.microsoft.com/en-us/windows/win32/api/wintrust/nf-wintrust-wthelperprovdatafromstatedata)
- [Assinante da cadeia verificada](https://learn.microsoft.com/en-us/windows/win32/api/wintrust/nf-wintrust-wthelpergetprovsignerfromchain)
- [CRYPT_PROVIDER_SGNR](https://learn.microsoft.com/en-us/windows/win32/api/wintrust/ns-wintrust-crypt_provider_sgnr)
- [CRYPT_PROVIDER_CERT](https://learn.microsoft.com/en-us/windows/win32/api/wintrust/ns-wintrust-crypt_provider_cert)
