# F5C — acabamento visual

Comparação: D1 01/08/12/19/20/21/24/29/30/32/33, sem alterar contratos, clientes HTTP ou regras de cadastro/cancelamento/troca.

- Cadastro: passos numerados no topo, concluídos com ✓; rede e combobox de loja dentro do primeiro card, opções ocupadas não selecionáveis; erro junto à filial; ações externas alinhadas à direita. Instalação separada do código.
- Lista: contadores com legenda/borda de alerta, filtros segmentados, um único «—» sem sincronização, chevron e vencimento real do código; cartões móveis compactos e filtros roláveis. Navegação móvel pelo nome da loja preservada.
- Detalhe: grade 4×2, sem selo duplicado; faixa de até 40 ciclos com alturas por resultado, legenda uniforme; ID curto com cópia no título e retorno pelo breadcrumb.
- Skip link fixo sobreposto; captura verifica posição da lateral antes/depois do foco.
- Verde: web lint/typecheck/build e 40 arquivos/258 testes. Build Dash mantém aviso conhecido de chunk >500 kB. Nenhum arquivo backend/API alterado nesta rodada.
- Central local real: busca, opção ocupada, cadastro/cancelamento, erro inline com metadados, avanço de etapa e capturas desktop/celular sem overflow nem erros JS.
- Capturas locais em `.tools/design/f5c/`: seis principais, cancelamento/conflito desktop e celular e busca desktop; códigos reais mascarados. `reference/` contém seis capturas adicionais exclusivamente com fixtures DEV, incluindo os 40 ciclos.

## Diferenças deliberadas dos PNGs

- Dados da central não são os do desenho: nomes, contagens, horários e inventário sintéticos próprios. O dispositivo real tem cinco ciclos e nenhum lote; não se completam os outros 35 ciclos nem se inventam lotes.
- Validade segue `pairing_expires_at` (72 h), não as 24 h do PNG 24. Lotes continuam sem resumo conforme decisão aprovada; sem link MSI fictício.
- Antes de selecionar a loja, nome/filial não são editáveis/exibidos: preservado o fluxo funcional aprovado. A rede usa o contexto em cache quando disponível.
- Inventário, histórico e avisos operacionais detalhados permanecem acessíveis, em vez de reduzir conteúdo ao exemplo dos PNGs 08/30. Datas continuam no formato já aprovado; o cabeçalho global mantém os componentes atuais do QG.
- A confirmação de cancelamento mantém a interação inline aprovada; não foi convertida em novo fluxo modal.
