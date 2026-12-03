# Teste local do EXE de instalação — somente laboratório

Este roteiro é para **CRMF-Teste-Instalacao.exe**, não para o bootstrap completo
`CRMF-Setup-lab.exe`. O operador decidiu testar neste PC. O agente de desenvolvimento
apenas compila/verifica/entrega o pacote; **não o instala nem eleva neste host**.

**Para continuar os testes agora:** usar o [roteiro manual do agente](windows-agent-manual-test.md)
e conferir o estado atual antes de qualquer instalação. A existência de instalação
prévia bloqueia os passos de instalação/desinstalação abaixo sem ação separada
específica; estes passos não são instrução para reinstalar a máquina de trabalho.
Assinatura e Windows descartável estão [adiados como débitos técnicos](../implementation/windows-agent-technical-debt.md),
não aceitos ou removidos como gates de produção.

## Limites explícitos

- Pacote **sem assinatura digital**, identificado como laboratório. Não é release
  de produção nem homologação do fluxo completo. Não altera a exigência de
  assinatura do bootstrap completo ou do updater.
- Testa cópia dos binários, registro de **CRMFAgent**, conta virtual e início
  **Manual**, com serviço **Parado**. Confere hashes dos arquivos instalados e
  registro/estado do serviço; salva o SDDL do agente para análise de permissões.
- Não pede senha, perfil ou código; não configura o ERP, não pareia, não cria
  identidade/DPAPI/spool e não inicia agente/updater. Não comprova ACL efetiva
  sob a conta virtual, coleta, transmissão, startup offline ou DPAPI.
- Não há downloader nem cliente de rede no assistente. Os dois MSIs são embutidos,
  escolhidos pela arquitetura do Windows e verificados por SHA-256. Integridade
  não substitui assinatura/autenticidade do publicador.
- Não reinicia Windows, ERP, Docker ou WSL; não inicia o serviço. Não desligar
  antivírus, SmartScreen, políticas ou validações de assinatura; não importar
  certificados. Se o Windows bloquear, **pare e informe a mensagem**.
- Recusa serviço, pastas de dados/binários ou tentativa anterior. Não faz repair,
  upgrade, adoção, limpeza de identidade nem retry de escrita incerta.

## 1. Antes de abrir

1. Use a pasta de entrega informada pelo desenvolvedor, com EXE, recibo e este
   roteiro. Não use o EXE antigo com `Setup-lab` no nome.
2. Confira o SHA-256 informado separadamente. No PowerShell, dentro da pasta:

   ```powershell
   Get-FileHash .\CRMF-Teste-Instalacao.exe -Algorithm SHA256
   ```

3. Feche outros instaladores. Não pare ERP, banco, Docker ou WSL para este teste.
   Não faça limpeza de pastas existentes para tentar satisfazer o preflight.

## 2. Abrir e instalar — ação do operador

1. Dê dois cliques em **CRMF-Teste-Instalacao.exe**. Ele solicita elevação UAC.
   O publicador não é verificado, pois este pacote de laboratório não é assinado.
   Só autorize se nome, origem local e hash corresponderem à entrega esperada.
   Se houver bloqueio de segurança, pare; não o contorne.
2. Confira o título **TESTE LOCAL DE INSTALAÇÃO — NÃO É PRODUÇÃO**.
3. Leia os limites. Digite **INSTALAR TESTE LOCAL** no campo de confirmação.
4. Clique em **Instalar teste local (serviço permanecerá parado)** uma única vez.
5. Aguarde o MSI e a mensagem do assistente. Não feche durante a operação, não
   repita cliques e não reinicie o computador.

A instalação escreve binários em `Program Files\CRMF`, registra o serviço e
conserva um journal privado em `%ProgramData%\CRMF-InstallTest`. Não deve criar
`%ProgramData%\CRMF`. O journal bloqueia nova tentativa, inclusive após um crash
ou uma desinstalação; não o apague para tentar novamente.

## 3. Resultado e conferência

Resultado esperado na janela: **CONFIRMADO**, binários íntegros, **CRMFAgent
Parado**, início **Manual**, conta `NT SERVICE\CRMFAgent`.

- O botão **Conferir instalação desta execução** só relê hashes/registro/estado.
- Não clique em **Iniciar** no gerenciador de serviços; este pacote não configura
  identidade/ERP e não foi preparado para operação contínua.
- Copie o texto da janela ou envie uma captura. O texto não contém senha nem
  código. O relatório privado indicado guarda resultado MSI, hashes conferidos e
  SDDL; não precisa enviar pastas de dados do CRMF ou arquivos do ERP.
- Em **NÃO CONFIRMADO**, erro ou instalação anterior detectada: preserve tudo,
  não reinstale/limpe/repare e informe a mensagem exata. Código MSI 3010 também
  exige inspeção; não é autorização para reiniciar este host.

## Falha 1619 — preservar a tentativa; não reinstalar

A primeira versão do assistente mantinha o MSI extraído aberto para escrita
quando chamava o Windows Installer. A API nativa `MsiVerifyPackageW` reproduziu
**1619** com esse handle, e **0** após fechá-lo. Os dois assistentes agora usam
`MsiPayload.ExtractVerified`: fecha a escrita e conserva somente um handle de
leitura, com hash conferido e bloqueio de alteração/exclusão. A regressão nativa
passa com o handle de leitura ativo, nas duas arquiteturas, sem instalar.
Isso corrige a causa reproduzida; não comprova ainda uma instalação completa.

O journal da tentativa falha continua válido e bloqueia repetição. Não apagar
`CRMF-InstallTest`, mudar permissões, executar o MSI avulso ou reaplicar o EXE.
A versão corrigida não autoriza por si só uma nova tentativa no host.

Quando fornecido, **CRMF-Diagnostico-Instalacao.exe** é uma ferramenta separada:
solicita elevação ao operador para **ler** o journal privado, confere o MSI por
hash e APIs nativas somente leitura, consulta o registro do produto e verifica
a presença de serviço/dados/binários. Não instala, repara, limpa, altera ACL ou
inicia serviço. Grava somente um novo `diagnostico-*.json` junto ao próprio EXE.
Não lê credenciais, dados ERP ou lotes. Se houver bloqueio Windows, pare e informe.
Após executá-lo, informe **diagnóstico concluído**; o desenvolvedor confere o
relatório antes de orientar qualquer retomada explícita.

### Retomada assistida, somente após diagnóstico conferido

Um EXE separado **CRMF-Retomar-Teste-1619.exe** pode ser construído com
`--resume-1619-diagnostic <relatorio-local>`. O builder vincula o pacote ao ID,
arquitetura, versão, data da tentativa e ProductCode do MSI congelado. Não aceita
relatório com erro, outro resultado MSI, produto instalado/ausente conhecido,
arquivos extras, hash divergente ou início de serviço permitido.

O relatório não autoriza sozinho a operação: o EXE elevado relê o journal privado
e verifica novamente os vínculos, ACL/proprietário, nomes dos arquivos, ausência
de serviço/dados/binários, hash e validade nativa do MSI e produto não registrado
(`MsiQueryProductState == -1`). Reutiliza o MSI original com handle somente leitura;
não extrai outro, não limpa nem sobrescreve os registros anteriores.

O operador deve digitar **RETOMAR TESTE 1619** e clicar no botão de retomada uma
única vez. Antes da chamada, o EXE cria `resume-1619.lock` e
`resume-1619-attempt.json` em modo CreateNew; conserva `attempt.lock` original e
salva o novo resultado separadamente em `resume-1619-result.json`. Concorrência,
resultado incerto ou nova execução ficam bloqueados, sem retry automático. Se o
estado divergir, para sem instalar. O serviço continua Manual/Parado.

A condição de elegibilidade é exercitada em 864 combinações puras; a leitura do
MSI tem regressão nativa nas duas arquiteturas, sem instalar. Isso não substitui
a confirmação da instalação pelo operador. Não executar essa retomada em outra
máquina, sobre uma instalação existente ou para contornar qualquer outro erro.

## 4. Desinstalação — depois da conferência assistida

Abra **Configurações → Aplicativos → Aplicativos instalados** (em algumas versões,
**Aplicativos e recursos**). Localize **CRMF Agent LABORATORIO-NAO-ASSINADO**,
confira que é o pacote instalado neste teste e use **Desinstalar** uma única vez.
Se o nome não corresponder ou aparecer necessidade de reboot, pare e informe.
Não remova outra instalação CRMF. O MSI preserva ProgramData e o journal do teste.

## Build e evidência do desenvolvedor

```powershell
python scripts/build_agent_install_test.py --package-directory <pacote-lab-congelado> --output <nova-pasta>\CRMF-Teste-Instalacao.exe --acknowledge-local-install-test
```

O builder exige recibo de laboratório, confere hashes dos MSIs/agentes congelados,
inspeciona os MSIs via API Windows **somente leitura** (serviço demand-start,
sem custom actions/credenciais/limpeza de dados), testa hashes dos dois recursos,
32 combinações de recusa de instalação preexistente e rejeição de hash incorreto.
**Esses testes não instalam nem abrem o assistente elevado.** Aceite instalado é
registrado separadamente após o retorno do operador.
