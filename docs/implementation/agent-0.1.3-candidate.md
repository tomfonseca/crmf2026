# Candidato 0.1.3 e transição preservada da 0.1.0

> **Registro histórico, não usar como versão operacional.** Na publicação
> posterior foram identificadas ordem inválida de snippet Caddy e uso de ID do
> mapper com `/` como rótulo de protocolo. A [central corrigida é 0.1.4](agent-0.1.4-central.md),
> com novos pacotes Windows coerentes ainda não instalados. Os artefatos e o plano
> abaixo permanecem originais, não reescritos como se tivessem sido aceitos.

## Entrega de empacotamento

Gerados localmente, sem executar os binários produzidos:

- agente + updater Windows **amd64 e 386**, ambos compilados com versão 0.1.3;
- MSI da mesma versão para cada arquitetura, com serviço Manual/parado;
- bootstrap **WPF UI 4.3.0**, com os dois MSIs correspondentes embutidos;
- `server` e `crmfctl` Linux/amd64 e imagem candidata para API/devices;
- imagem edge candidata, herdando os assets QG/Dash da imagem publicada e
  substituindo apenas a configuração do gateway para os endpoints do primeiro ciclo.

Os builders estão em `scripts/build_first_cycle_candidate.py` e
`scripts/build_first_cycle_edge_candidate.py`. Exigem diretório novo, dependências
locais e base Docker local fixada. Não fazem pull/restore de pacotes, login remoto,
publicação, configuração, pareamento, coleta ou instalação.

**A pedido do usuário, testes ficaram adiados.** A geração WPF usa o novo modo
`--defer-runtime-checks`: não lança agentes, fixtures nem autotestes. Continua
fazendo leitura estática do banco MSI para obter metadados do pacote. O modo
normal do builder mantém suas verificações anteriores. Não se declara contrato
runtime aprovado: o botão de diagnóstico isolado permanece sem suporte confirmado
nos metadados deste candidato; o canal de segredos continua sem aceite operacional.

Os recibos marcam `self_test: deferred`, `signed: false`,
`production_approved: false`, `installed: false`. O bootstrap continua **bloqueado**
por confiança/assinatura; o pin do publisher não foi alterado. O MSI LAB não é
apresentado como distribuição de produção, nem como autoridade para trocar a
instalação existente. Não executar o EXE ou MSI candidato neste PC para tentar
contornar essa limitação.

Build concluído não significa que o E2E funcionou. Gateway não foi iniciado nem
validado por execução; imagem não foi publicada. Recurso de captura continua
limitado ao [primeiro ciclo autorizado](agent-first-cycle.md), não coleta contínua.

## Decisão de transição: substituição assistida, não adoção entre versões

A 0.1.0 instalada deve permanecer intocada até autorização específica. A definição
abaixo é **um plano não executável**. Não há comando, script de desinstalação ou
atalho de trust incluído nesta entrega.

Foram descartadas:

- copiar apenas o novo `agent.exe` sobre a versão antiga;
- deixar agent 0.1.3 com updater/MSI da 0.1.0 como instalação operacional;
- apontar o SCM para binário solto, deixando o produto MSI e o bootstrap divergentes;
- usar `ContinueExisting` de outra versão ou reescrever o journal 1619;
- remover o journal/estado para fazer o PC parecer limpo;
- iniciar outro serviço/dispositivo para contornar o original;
- presumir que o MSI atual implementa MajorUpgrade: ele **não implementa**.

### Fronteiras e sequência proposta

1. **Admissão sem efeitos:** consultar estado atual de serviço/produto/arquivos
   somente quando a transição for autorizada. Exigir o mesmo produto e hashes
   originais, serviço Manual/parado, mesma conta virtual, arquitetura e ausência
   real de estado protegido. A observação histórica não substitui essa admissão.
   Se existir identidade, segredo, spool ou configuração, parar: esta proposta
   cobre apenas a instalação original ainda não configurada.
2. **Preservação antes de qualquer substituição:** conservar cópia privada,
   independente e verificável dos binários originais, MSI original, registro do
   produto/SCM, ACLs e journal original inteiro. Registrar hashes e resultados de
   escrita de forma durável em namespace novo. O namespace de preservação não pode
   estar sob caminho removido pelo MSI. Não modificar os originais para produzir
   essa cópia. Falha ou incerteza impede avançar.
3. **Substituição completa do produto registrado:** remover o produto antigo e
   instalar o MSI 0.1.3 correspondente, em operações separadas, explicitamente
   autorizadas. **Este é um passo de lifecycle elevado/destrutivo**, não uma simples
   continuação de configuração. Precisa de tratamento/aceite específico de
   TD-WIN-002 para o alvo escolhido; o build atual não o autoriza nem o homologa.
   Sem esse aceite, a transição para neste ponto e a 0.1.0 permanece instalada.
4. **Parar em resultado incerto:** se a remoção/instalação não for confirmada,
   preservar tentativa, produto remanescente, arquivos e cópia. Não instalar por
   cima, excluir serviço à força, repetir MSI ou restaurar automaticamente.
5. **Confirmar somente o novo conjunto instalado:** produto, agente, updater,
   arquitetura e SCM devem corresponder ao mesmo recibo 0.1.3. Serviço ainda
   Manual/parado, sem estado de agente. Journal antigo continua histórico e
   preservado, não convertido em prova da nova instalação.
6. **Configuração posterior separada:** só então, com permissões próprias,
   configurar/parear a identidade esperada e executar o E2E com nova janela.
   O WPF candidato ainda exige assinatura/aceite e não adota silenciosamente os
   journals antigos. A continuação assistida e a distribuição confiável precisam
   ser resolvidas antes de oferecer esse fluxo como instalador operacional.

Não há rollback automático da instalação: isso poderia misturar versões ou
reativar um estado antigo. Recuperação deve consultar a tentativa original e,
se já houver estado protegido, preservar sua identidade/ciphertext/bytes exatos.

## O que continua pendente

- Autorização e implementação operacional da substituição assistida no alvo
  apropriado; não há atualizador automático 0.1.0 → 0.1.3 nesta entrega.
- Assinatura/distribuição confiável e aceite Windows continuam dívidas abertas,
  não foram removidos para empacotar o candidato.
- Publicação central aprovada com bruto em namespace novo, projeções restritas e
  janela explícita para o dispositivo realmente reservado/pareado.
- Endpoint ERP operacional e permissões para configurar, parear, ativar e capturar
  nova janela. Nenhuma dessas permissões foi presumida a partir do build.
- E2E e correções; não repetir testes de conexão já concluídos nem o lote anterior.

As localizações e hashes exatos deste build e os vínculos com a instalação antiga
ficam no checkpoint privado de empacotamento, fora de Git/CI. Os artefatos são
candidatos preservados; não constituem link público de download ou ordem de execução.
