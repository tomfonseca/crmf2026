# Fixar a chave nativa também no banco

A projeção nativa isolada não prova que uma chave nova corresponde ao estado de autenticação restaurado; por isso a migração forward-only 00022 guarda somente versão/digest imutáveis, e o startup nativo exige sua correspondência. A inicialização é exclusiva do migrador e só aceita banco sem qualquer estado auth, sob locks até a publicação privada do arquivo; Vault/DEV não são adotados, e falhas de arquivo/commit exigem inspeção e recuperação, nunca reset ou geração substituta.
