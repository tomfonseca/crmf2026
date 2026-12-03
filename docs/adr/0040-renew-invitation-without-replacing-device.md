# Renovar o convite sem substituir o dispositivo

Perder o código não autoriza recriar uma reserva nem trocar a chave já instalada. A renovação administrativa autenticada troca somente o convite de uma reserva pendente: preserva o convite anterior imutável como evidência, revoga sua capacidade de uso e vincula um novo convite à mesma identidade, na mesma transação auditada.

Escolhemos comparar o convite observado e serializar com o pareamento existente, em vez de sobrescrever hash/validade, apagar a reserva ou repetir uma matrícula incerta. Dispositivo já pareado, prova consumida ou identidade ativa/terminal não admitem essa renovação; resposta perdida exige consulta explícita, não repetição automática. O código novo aparece apenas na resposta autorizada, nunca em consulta posterior. Isso não substitui a confirmação positiva da chave original do ADR0034.
