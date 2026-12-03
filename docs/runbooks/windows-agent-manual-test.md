# Agente Windows — teste manual assistido no PC do operador

## Escopo autorizado

O operador adiou assinatura de distribuição e Windows descartável para
[débitos técnicos abertos](../implementation/windows-agent-technical-debt.md) e
pediu avançar instalação/teste do agente, dando manualmente as permissões necessárias.

Isso permite organizar/entregar ações LAB específicas para execução manual.
Não é aceite de segurança/produção ou autorização genérica para trocar o agente,
apagar identidade/journal, configurar ERP, parear, coletar, reiniciar ou elevar o
agente de desenvolvimento. Não altera gates do bootstrap operacional/updater.
Se Windows bloquear um executável, preservar a mensagem e parar, sem contornar.

## 1. Identificar o que já está instalado — somente leitura

Antes de orientar instalação:
- Conferir pelo SCM status, início, conta e ImagePath do serviço exato.
- Conferir hashes dos dois binários da versão original esperada.
- Distinguir ausência confirmada de estado, presença e acesso não confirmado.
  Não abrir configuração/segredos/spool para essa checagem.
- Preservar evidência privada com horário; o estado observado não é permanente.

Serviço/binários preexistentes significam **não usar o teste de host limpo**.
Não aplicar o primeiro instalador, a retomada 1619, MSI avulso, repair ou uninstall
sobre a instalação existente. Não misturar MSI/agente/updater de versões diferentes.

## 2. Conferir journal e elegibilidade — elevação manual somente para diagnóstico

A ferramenta já entregue **CRMF-Verificar-Continuacao.exe** é exclusivamente de
leitura. Sua pasta e SHA-256 são informados no acompanhamento privado da entrega.
Não confundir com EXE de instalação/retomada ou com o worker WPF operacional.

1. Conferir a origem e o SHA-256 do EXE informado.
2. Abrir o diagnóstico e autorizar a solicitação UAC, se nome/origem/hash conferirem.
   Nenhuma permissão do journal será modificada para permitir a leitura.
3. Aguardar a mensagem e a criação de um **novo** `continuacao-diagnostico-*.json`
   junto ao EXE. Relatórios anteriores são preservados.
4. Informar **“diagnóstico de continuação concluído”** ou a mensagem exata de falha.

O diagnóstico lê metadados/journal original, MSI/product state, hashes e configuração
SCM. Não executa agente/MSI, altera serviço/ACL, lê segredos/estado gerenciado,
contata ERP/central ou cria identidade. Escreve somente o relatório novo.
Um resultado compatível é **compatibilidade de arquivos/serviço**, não aprovação
de assinatura, DPAPI, captura ou autorização automática para iniciar o serviço.

A ferramenta vinculada à versão 0.1.0 não admite uma atualização para 0.1.2.
Esse salto exige uma transição separada, explícita e preservadora; não executar
outro pacote simplesmente porque o diagnóstico antigo devolveu compatível.

## 3. Escolher a operação após o retorno

- **Ausência confirmada e host limpo:** preparar pacote instalação-only exato,
  com serviço Manual/Parado, confirmação explícita e journal CreateNew.
- **Instalação íntegra da mesma versão e sem estado:** preparar o próximo teste
  compatível sem reinstalar; configuração e ativação permanecem ações distintas.
- **Versão diferente:** preparar e revisar transição preservadora própria, sem
  sobrescrever silenciosamente o original/updater ou adotar outro dispositivo.
- **Estado já existente, divergência ou resultado incerto:** consultar o original;
  não limpar nem repetir operação para obter estado aparentemente limpo.

A ação elevada seguinte só é entregue depois dessa classificação. O operador
executa manualmente a ação exata; elevação administrativa não substitui as condições.

## 3.1. Compatibilidade observada da versão original 0.1.0

No snapshot de 2026-11-30, uma cópia congelada **byte-idêntica** ao agente
instalado foi submetida, sem elevação, a `managed-profile-check` e probes de
capacidades. Os UUIDs e a conta eram sintéticos; nenhum caminho de estado,
senha ou código foi fornecido. Não houve conexão ao ERP/central nem execução
operacional do agente instalado por esses probes.

- Aceitou o perfil gerenciado básico com dispositivo/rede/loja esperados e
  a sintaxe da origem HTTPS real. Isso não autentica destino nem reserva real.
- Recusou dispositivo esperado ausente/nulo, filial zero e campo desconhecido.
- Não anunciou `setup-diagnose/v1` nem `pipe-v1`. Não usar esses comandos como
  operação/fallback ou presumir suporte pela versão do instalador.
- O diagnóstico RO independente já feito não habilita o botão de diagnóstico
  integrado de um assistente mais novo. WPF 0.1.2 admite somente a mesma versão
  instalada e seus pacotes LAB permanecem bloqueados, com origem sintética.
- O JSON do QG não é diretamente o perfil gerenciado: eventual adaptação manual
  deve validar explicitamente origem, UUIDs, schema e igualdade da filial
  reservada com a configuração local. Não inventar URL de download, descartar
  vínculo para caber no legado ou inferir filial pelo código comercial.

Essa prova é limitada ao parser/capacidades, não ao pareamento, ACL efetiva,
DPAPI, conta virtual ou lifecycle. Leitura posterior confirmou binários
originais, serviço Manual/Parado e diretório de estado ausente naquele momento.
Evidências privadas: `.tools/agent-compatibility-v1/`.

Antes de criar uma reserva/código ou estado protegido:
1. Confirmar com o operador a loja e a filial ERP pretendidas.
2. Obter autorização específica para o novo acesso RO e, separadamente, para
   configuração/identidade, pareamento e ativação, sem ampliar a confirmação da tela.
3. Preparar um endpoint e uma credencial que possam ser preservados pelo perfil
   imutável. A conta temporária bloqueada e o relay encerrado do diagnóstico
   anterior não são um acesso operacional nem autorização para reabri-los.
4. Não salvar um endpoint efêmero como se pudesse ser alterado livremente depois.
   Não emitir antecipadamente código de reserva enquanto os pré-requisitos não
   estiverem prontos; renovação preservadora ainda precisa ser concluída.

Não atualizar agente/updater/MSI silenciosamente; não autorizar bootstrap LAB,
remoção de MOTW, importação de raiz ou alteração de proteções Windows.

## 3.2. Novo leitor RO — provisionar bloqueado, sem ativar acesso

Quando o operador autorizar **um novo leitor** na cópia restaurada, preparar uma
execução manual própria, sem reaproveitar a intenção/conta do diagnóstico anterior.
O helper deve recusar elevação Windows e executar somente DDL de criação/grant
na fonte exata já iniciada; nunca iniciar/reiniciar a cópia como pré-requisito.

- Nome novo exclusivo, `localhost`, `ACCOUNT LOCK` desde a criação, limite de
  conexões e somente `SELECT` na tabela explicitamente autorizada. Grant por
  tabela **não** impõe filtro de filial. Não ler linhas comerciais neste passo.
- Senha nova escolhida/confirmada pelo operador no terminal nativo sem eco, sem
  fallback. Conservar sob custódia do operador para a configuração futura, não
  em arquivo/argv/ambiente/log ou no chat. O servidor conserva seu verificador;
  limpeza de memória continua sendo apenas melhor esforço.
- Exigir confirmação do escopo e avisar que DDL grava metadata na cópia. Avisos
  de armazenamento não significam reparo autorizado nem aceite geral do disco.
- Intenção exclusiva durável antes de DDL, sem `IF NOT EXISTS`, readoção, reset,
  repetição ou compensação automática. Criação/grant não são uma transação
  atômica: falha pode deixar conta parcialmente provisionada; consultar o original.
- Conferir somente metadata de bloqueio, plugin, limites e direitos, recusando
  grants globais, de schema/coluna, roles, proxy ou rotinas inesperadas. Não
  recuperar senha/verificador para provar privilégio.
- Nenhum desbloqueio, relay/porta, execução do agente, estado protegido,
  identidade, reserva central, pareamento ou ativação faz parte dessa ação.

Resultado positivo significa **leitor criado e bloqueado**, não conexão
operacional nem instalação/configuração concluída. O próximo endpoint precisa
ser preservável; não salvar em perfil imutável um relay efêmero de diagnóstico.
A entrega LAB verifica bytes, mas não substitui assinatura de distribuição ou
os gates do bootstrap/updater. Se houver bloqueio Windows/política, parar.

O lançador também precisa de regressão própria: executar o `.cmd` equivalente
com **fixture sintética sem efeitos**, verificando argumentos, caminhos com
espaços, hash divergente e preservação/exibição do exit code. Testar `main()`
diretamente não cobre a invocação via `python -c`: o caminho do script usado
como transporte não pode chegar como argumento operacional ao helper.
A mensagem final de `pause`/preservação nunca é comprovante de sucesso.

Se ocorrer encerramento silencioso, primeiro consultar artefatos originais e
metadata administrativa da conta, sem repetir a operação. Havendo intenção,
conta ou resultado incerto, conservar e consultar, sem reset/nova tentativa.
Uma correção que parou comprovadamente **antes** de senha/intenção/DDL deve ser
registrada e entregue separadamente, preservando a pasta anterior. Não executar
a operação corrigida automaticamente nem ampliar a autorização original.

## 3.3. Testar conexão com o leitor original recém-criado

Com autorização **separada** para desbloqueio temporário e ponte local, o teste
seguinte usa exatamente a conta da intenção de criação anterior. Isso não é
permissão para reutilizar a conta temporária aposentada do primeiro diagnóstico.
Não criar outra conta nem redefinir a senha para passar no teste.

- Conferir a intenção/resultado originais, fonte/execução, grants, bloqueio e
  ausência de sessões, assim como o hash do agente original e ausência de estado.
- Exigir terminal nativo e confirmação do operador antes de qualquer desbloqueio.
  A senha já escolhida é digitada **somente no agente**, sem eco; o helper não
  a recebe nem a encaminha por pipe, argv, ambiente ou arquivo.
- Registrar intenção CreateNew antes do unlock. Abrir ponte efêmera exclusiva em
  `127.0.0.1` somente após unlock confirmado, peer Unix sem root, sem publicar
  porta Docker ou iniciar/reiniciar a cópia.
- Executar apenas `diagnose` do agente original: conexão/estrutura/permissões,
  sessão RO/RR, zero linhas comerciais; nenhum comando gerenciado de setup.
- Ao terminar, fechar a ponte e bloquear a **mesma conta** cujo unlock foi
  confirmado. Conferir grants/bloqueio e ausência de sessões remanescentes.
  Unlock incerto não dispara compensação/retry de SQL; consultar a tentativa
  original. Fechamento/bloqueio incertos nunca equivalem a teste concluído.

Esse teste não salva configuração, cria chave/estado, reserva dispositivo, pareia
ou ativa serviço. A porta efêmera é apenas diagnóstico e **não** um endpoint a
persistir no perfil imutável. A abertura do acesso funcional preservável e os
gates de configuração/DPAPI/ACL/conta virtual continuam separados.

## 4. Smoke tests do binário instalado — sem ERP/estado

Depois da integridade confirmada, executar somente `agent.exe version` e um
`diagnose --config` apontando para arquivo novo comprovadamente inexistente.
Esperar versão exata/exit 0 e recusa de configuração/exit 2 antes de pedir senha
ou acessar o banco. Capturar os resultados sem executar comandos de inicialização,
pareamento, fila ou serviço. Conferir novamente que o serviço permanece parado.
Esses testes provam carregamento/CLI/recusa antecipada, não conexão real ou conta
virtual. Não criar perfil fictício de produção para passar a validação.

## 5. Teste de conexão e demais testes funcionais

O operador deve confirmar **qual fonte está autorizada** para o diagnóstico RO.
Se a cópia restaurada estiver parada/socket-only, isso é um pré-requisito pendente,
não autorização para iniciar container, abrir porta, reutilizar usuário aposentado
ou criar conta. Preparar escopo próprio e permissões explícitas para esse acesso;
não alterar Docker/WSL/armazenamento como atalho. Não solicitar senha no chat.

O teste manual de conexão pode provisionar **uma conta MariaDB nova e temporária**,
com nome exclusivo, senha escolhida localmente sem eco e somente `SELECT` na tabela
admitida. Isso é provisionamento da cópia autorizada, separado do comando
`agent diagnose`; não é identidade de dispositivo nem configuração do agente.
Não redefinir/adotar usuários antigos. Usar intenção CreateNew antes de DDL, sem
`IF NOT EXISTS`, sem repetição automática e sem senha em argv/ambiente/arquivo/log.
Se houver relay local, mantê-lo temporário em `127.0.0.1`, com peer Unix sem root e
sem publicar porta Docker. Fechá-lo ao terminar e confirmar bloqueio da conta nova;
incerteza conserva journal/conta para consulta, sem apagar/recomeçar. Não alterar
`read_only` global para fazer o diagnóstico passar: o teste exige a sessão RO/RR.
Senha em memória tem limpeza de melhor esforço, não apagamento universal garantido.
O servidor conserva seu verificador de autenticação; a senha em claro não deve ser
persistida. Teste positivo é limitado à conexão/metadata e zero linhas comerciais.

- Validar conta virtual, configuração protegida/DPAPI e permissões efetivas.
- Validar suporte do agente ao diagnóstico separado antes de pedir senha ERP.
- Quando houver destino/capacidades e escopo autorizados, testar conexão RO com
  segredo local sem eco; não pedir senha/código no chat, argv, ambiente ou arquivo.
- Salvar configuração/identidade apenas com destino/reserva central conferidos.
- Parear usando a identidade original esperada; em incerteza, consultar sem rematrícula.
- Ativar o serviço como ação explícita e medir contato/captura/envio/processamento
  separadamente, conforme capacidades realmente integradas.
- Coletar somente nova janela pequena explicitamente autorizada, nunca reutilizar
  o lote original já processado ou fazer reextração para provar automação.

Esses passos ainda dependem de central, vínculo autenticado de filial e integrações
pendentes. O teste manual não os torna implementados nem dispensa autorização.
Crash destrutivo, reboot, atualização/desinstalação e segurança completa continuam
na homologação descartável pendente; este PC não se tornou descartável.
