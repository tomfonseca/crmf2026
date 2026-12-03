# Controle autenticado antes da projeção tenant

O cadastro público da primeira rede exige autenticação/MFA, mas `pilot-dash` exige uma projeção tenant real e não vazia. Adotamos o perfil explícito `pilot-control`, somente produção com chave nativa/pin e sem projeção Dash, Blob ou worker, para operar autenticação/catálogos antes do provisionamento, sem tenants fictícios, bypass de MFA ou enfraquecimento de foundation/pilot-dash. A promoção para pilot-dash é uma operação posterior explícita com projeção/mounts verificados, nunca fallback automático.
