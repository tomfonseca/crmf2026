SELECT filial_id, movment_id, numlanc, data_hora, quanti_uni, preco_cad, valor_tot, oper, E_S, apagado, cancelado, produto_id
FROM gerente.movment FORCE INDEX (filial_id)
WHERE filial_id = ? AND data_hora >= ? AND data_hora < ?
  AND (data_hora > ? OR (data_hora = ? AND movment_id > ?))
ORDER BY data_hora, movment_id
LIMIT 200;
