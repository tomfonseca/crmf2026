# ADR 0029 — Primeiro administrador por admissão assistida

O piloto precisa de uma identidade de cliente separada do administrador QG e não
exige envio automático de e-mail. Os convites existentes continuam DEV-only.

O administrador de plataforma, com sessão criada após MFA há no máximo 15 minutos,
emite pelo QG uma prova aleatória/hash-only de 72 horas para uma identidade nova,
reservando quota e grant fixo network_admin sob a política atual. Tenant pronto,
assinatura/plano, ator e sessão são revalidados; cadastro, prova e auditoria são
atômicos. Tenant/plano precedem locks de identidade/sessão/prova. A transferência
é privada e assistida, sem alegar verificação de e-mail ou envio automático.

Um registro durável vincula a primeira admissão à rede e à identidade. Reemissão
explícita com revisão esperada só substitui prova ainda pendente para o mesmo
nome/e-mail; não adota conta existente nem repete bootstrap após aceite. O
consumidor específico ativa a identidade e define a senha escolhida pelo titular,
sem criar sessão, provar MFA, alterar grants ou consumir provas DEV/reset.
O login e o MFA aplicável continuam no fluxo normal. O edge do piloto serve o
shell real somente nos dois permalinks conhecidos, sem liberar fontes/DEV nem
retirar autenticação dos dados. O papel abrange lojas ativas
da rede, mas não cria vínculo de vendedor nem autoriza impersonação.
