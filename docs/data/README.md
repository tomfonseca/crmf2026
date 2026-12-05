# Evidências ERP — somente no ambiente autorizado

Este repositório público contém código, contratos, fixtures sintéticas e
documentação de arquitetura. Os dumps, o schema extraído e os relatórios com
dados reais do ERP ficam fora do Git e não são entradas de CI nem de builds.

Para trabalhar nas telas do colaborador, regras de indicadores, CMV, metas,
acesso a lojas ou extração Linx Big, consulte primeiro os artefatos privados
no ambiente autorizado:

- `crmf-mapeamento-dados-telas.md`: hipóteses e perguntas de mapeamento.
- `crmf-mapeamento-validado.md`: evidências e limites da validação.
- `docs/data/mapeamento-telas.md`: índice local e relatórios de conferência.
- `schema_relacionamentos.txt`: metadata e relações inferidas, não FKs provadas.

Esses arquivos são intencionalmente ignorados. Em um clone novo, obtenha acesso
local autorizado antes de implementar regras dependentes dessas evidências;
não publique os arquivos para resolver referências ausentes. Nunca substitua
dados indisponíveis por números inventados.

A [fórmula de vendas e o roteiro de conferência do Dash](linxbig-vendas-dash.md)
documentam o read model atual de loja, sem expor evidências privadas.

O conector e o carregamento analítico automático de produção ainda não estão
completos. A prévia/demo do dashboard continua usando dados sintéticos. O
[protótipo assistido](../implementation/prototype-sales-ingestion.md) tem um
recorte real recebido/processado alimentando os indicadores existentes em
visão de loja, para o lote explicitamente autorizado. Não há homologação
financeira completa nem atribuição pessoal inventada. Evidências reais dessa execução continuam privadas.
