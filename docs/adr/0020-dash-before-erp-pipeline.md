# Construir o Dash e seu contrato antes da coleta ERP

O usuário definiu duas fases: primeiro estudar protótipos, definir/aplicar o schema PostgreSQL, implementar a API, conectar o Dash e publicar na VPS; depois concluir mapeamento MariaDB, extração, recepção/tratamento e validação dos dados na tela. Essa ordem substitui a sequência P1–P6 do ADR0019, sem retirar suas restrições de segurança, isolamento, piloto gratuito, custódia e dados desconhecidos. A primeira fase pode publicar interfaces realmente conectadas com estados vazios/indisponíveis, mas não simular integração, semear analytics real manualmente, declarar validação ERP ou concluir o piloto antes da segunda fase.

## Primeiro incremento

O modelo v1 usa os dois HTMLs disponíveis (Meu desempenho/Minhas metas) e prepara
cadastros, fato, cobertura, agregados e ciclos explícitos de metas, sem importar
regras não homologadas. A chave de item é opaca e estável por loja, independente
da data comercial; não particionar obrigatoriamente no piloto permite corrigir
a data sem duplicar o item. Valores decimais são finitos, custo desconhecido é
NULL e metas ERP começam não validadas. O catálogo restante continua dependente
dos respectivos layouts e de migrações futuras; não foi reduzido ou entregue
implicitamente. A nova migração não altera a baseline aplicada nem semeia dados.
