# Central do primeiro ciclo — publicação 0.1.4

## Atualização local posterior — instalação limpa LAB

Em 2026-11-30, por solicitação explícita do operador, a instalação 0.1.0 foi
removida pelo Windows Installer e a **0.1.4 amd64 instalada limpa**, sem backup da
antiga. Binários antigos e journal `CRMF-InstallTest` removidos; configuração,
identidade e spool não existiam e não foram criados. Retornos MSI 0 e leitura
independente confirmaram produto antigo ausente, hashes 0.1.4 corretos e serviço
**Manual/Parado**, sem executar o agente, parear ou coletar. Não houve reboot.

Assinatura/distribuição confiável continuam como **TD-WIN-001**, explicitamente
adiado para esse laboratório. Nenhum gate WPF/publisher foi removido; a instalação
foi uma operação administrativa MSI LAB autorizada, não aceite do bootstrap ou
do E2E. Os registros abaixo descrevem os snapshots anteriores a essa troca;
o plano histórico de substituição não é mais uma pendência para esta instalação.
Ver [débitos técnicos e decisão do operador](windows-agent-technical-debt.md).

## Snapshot confirmado de 2026-11-30

Após **“execute”**, foi publicada somente a parte central: recepção autenticada,
processamento explícito, consulta de processamento, autorização de captura com
janela obrigatória e leitura do último lote processado nas telas existentes.
A autorização de captura permanece **desabilitada**: não existe janela nem
identidade real criada para esse ciclo.

A verificação independente confirmou:

- API, devices, gateway e PostgreSQL saudáveis, sem reinícios automáticos;
- API e devices na mesma imagem corrigida 0.1.4;
- gateway corrigido com assets QG/Dash herdados; manifesto estático Dash idêntico;
- mesmo processo PostgreSQL, schemas control 33/tenant 3, sem migrations;
- custódias e montagens preservadas, mesmos endereços privados explicitamente
  fixados e ausência de porta publicada pelo processo de dispositivos;
- devices não root, rootfs somente leitura, capabilities removidas, projeções
  originais somente leitura e raiz raw nova, privada e vazia;
- zero dispositivos, reservas, sessões de máquina e recepções raw;
- nenhum acesso ERP, desbloqueio do leitor ou mudança da instalação Windows.

Suítes de testes permaneceram adiadas a pedido do usuário. Admissão de configuração
e prontidão de serviços **não são aceite funcional, de segurança ou E2E**. Nenhum
login/MFA foi contornado e nenhum lote original foi reutilizado.

## Falhas encontradas e preservadas

1. **Gateway candidato:** Caddy resolve o snippet na ordem da declaração. A imagem
   inicial importava antes de declarar e falhou na admissão, sem substituir serviços.
   Uma nova imagem declara o snippet após as opções globais e antes da importação;
   passou na admissão isolada, sem rede. A imagem anterior não foi sobrescrita.
2. **Comparação Compose:** a versão instalada emite memória como texto. O primeiro
   comparador esperava inteiro e parou antes de criar raw ou trocar serviços.
   A continuação admitiu somente representações exatas dos 256 MiB autorizados,
   mantendo a comparação integral de todos os outros campos. Não repetiu cargas
   de imagem nem preparações já confirmadas.
3. **Startup devices 0.1.3:** o rótulo de conector usava o ID lógico do mapper,
   com `/`, proibido no contrato de `connector_version`. O processo encerrou;
   API, edge e PostgreSQL permaneceram saudáveis nas versões anteriores. A imagem
   defeituosa não foi reiniciada. Uma nova release coerente **0.1.4** usa
   `linxbig-sold-map-v1`; o mapper continua `linxbig-sold-map/v1`. Não se ampliou
   a gramática do protocolo nem se reescreveram lotes/journals antigos.
4. **Guarda posterior à ativação:** após os três starts confirmados, a comparação
   de rede encontrou vazio no IP vivo do devices anterior já encerrado. Docker
   limpa esse campo, mas preserva o pedido IPAM. Uma consulta independente confirmou
   os mesmos IPs explicitamente fixados e os serviços saudáveis. Nenhum start foi
   repetido para resolver essa falha do comparador.

Cada tentativa, intenção, resultado, imagem e log original foi preservado.
Ausência da confirmação global do helper não foi tomada como autorização para
repetir efeitos; a conclusão vem da verificação independente do estado original.

## Snapshot Windows anterior à troca local — compilado, não instalado

Foram gerados agente/updater amd64 e 386, MSIs correspondentes e WPF UI 4.3.0
coerentes em **0.1.4**, sem executar esses binários, instalar ou substituir a
0.1.0. Também foram compilados server/crmfctl Linux. Os recibos de build são
snapshots anteriores à publicação central; não foram adulterados para declarar
que o builder executou o deploy.

Os candidatos Windows continuam **sem assinatura e bloqueados**. O pin do publisher
não foi alterado; não há bypass de confiança, MajorUpgrade ou continuação WPF
entre versões. O plano histórico 0.1.0 → 0.1.3 não autoriza instalar 0.1.4: precisa
vincular recibos/MSIs da versão alvo e resolver execução preservadora, distribuição
confiável e autoridade de lifecycle antes de qualquer substituição.

## Próxima fronteira

Resolver a distribuição/continuação confiável e a transição preservada da 0.1.0.
Separadamente, obter autoridade para endpoint ERP operacional, configuração protegida,
reserva/pareamento, ativação e **um novo dia civil**. Só então executar o primeiro
ciclo real e comprovar captura, transferência, recibo raw, processamento e telas.

O limite permanece um dia/1000 linhas/4 MiB; não há coleta contínua/intradiária nem
autorização de exclusão do spool. DPAPI/ACL/conta virtual e demais
[débitos Windows](windows-agent-technical-debt.md) continuam sem aceite operacional.

Evidências privadas: `.tools/first-cycle-central-v{1,2,3}/`, em especial
`first-cycle-central-v3/independent-confirmed.json`, e
`.tools/first-cycle-release-0.1.4-attempt1/`. Não publicar essas evidências,
credenciais, snapshots de custódia ou hashes financeiros em Git/CI. Este documento
registra a publicação observada, não garante estado permanente dos serviços.
