# M1 — Lista de execução do marco completo

> Prioridade atual: [piloto em duas fases](pilot-two-phases.md). Não concluir M1 inteiro
> antes de implementar o pipeline; somente autenticação/autorização necessárias
> ao piloto são gates. Convite/recuperação assistidos não exigem e-mail automático.

`[x]` implementado/validado localmente; não equivale a merge, deploy ou aceite público.
Planejamento vigente: [VPS primeiro](vps-first-plan.md), sem obrigatoriedade de Azure.
Os itens 52–54 continuam locais; 55–63 podem avançar com Mailpit descartável,
mas envio real exige provedor/domínio/custódia e aceite próprios.

## Autenticação e conta

14. [x] Separar identidade e controle por schemas e permissões.
15. [x] Criar administrador inicial por comando protegido.
16. [x] Implementar senha Argon2id e bloqueio de senhas comuns.
17. [x] Implementar bloqueio progressivo e limite por IP.
18. [x] Implementar sessões opacas e cookies seguros.
19. [x] Separar sessões QG e cliente.
20. [x] Implementar login com senha.
21. [x] Implementar cadastro inicial de passkey.
22. [x] Implementar verificação de passkey.
23. [x] Exigir MFA para usuários internos.
24. [x] Implementar códigos de recuperação de uso único.
25. [x] Implementar logout.
26. [x] Implementar troca da própria senha.
27. [x] Implementar listagem das próprias sessões.
28. [x] Implementar encerramento das próprias sessões.
29. [x] Implementar consumo de link de redefinição.
30. [x] Implementar formulário de nova senha.
31. [x] Implementar pedido de recuperação sem consulta síncrona à conta.
32. [x] Implementar fila protegida e limites de recuperação.
33. [x] Implementar entrega local separada pelo Mailpit.
34. [x] Testar recuperação HTTP preservando a mesma passkey.
35. [ ] Listar passkeys cadastradas na conta.
36. [ ] Cadastrar passkey adicional com prova atual.
37. [ ] Remover passkey com prova atual.
38. [ ] Impedir remoção do último fator obrigatório.
39. [ ] Regenerar códigos de recuperação com prova atual.
40. [ ] Invalidar códigos anteriores após regeneração.
41. [ ] Implementar configuração de MFA obrigatório por rede.
42. [ ] Aplicar mudança de política MFA às sessões existentes.
43. [ ] Implementar envio de recuperação pelo provedor transacional escolhido.
44. [ ] Testar recuperação no navegador sem interceptar a API.
45. [ ] Validar passkey com autenticador físico.
46. [ ] Validar autenticação pública com custódia aprovada.
47. [ ] Encerrar dependência operacional do Keycloak legado.

## Usuários, convites e autorização

48. [x] Resolver usuário, papéis e lojas pela sessão.
49. [x] Separar autorização QG e cliente.
50. [x] Revalidar grants e estados durante o acesso.
51. [x] Revogar sessões após mudanças sensíveis.
52. [x] Implementar listagem autorizada de usuários da rede.
53. [x] Implementar criação de convite.
54. [x] Reservar quota de usuário atomicamente.
55. [ ] Implementar entrega do convite; validar localmente e depois com provedor real aprovado.
56. [ ] Implementar aceite de convite de uso único, válido por 72 horas.
57. [ ] Implementar formulário de aceite sem sessão automática.
58. [ ] Implementar alteração de papel.
59. [ ] Implementar alteração das lojas permitidas.
60. [ ] Implementar desativação de usuário.
61. [ ] Impedir concessão de permissões superiores às do operador.
62. [ ] Implementar cadastro autorizado de usuários internos.
63. [ ] Implementar convite do primeiro administrador de cada rede.
64. [ ] Testar cada operação pelos cinco papéis.
65. [ ] Testar usuário tentando acessar outra rede.
66. [ ] Testar funcionário tentando acessar outro vendedor.

## Planos, redes e lojas

67. [x] Implementar cadastro e edição de planos.
68. [x] Impedir exclusão de plano em uso.
69. [x] Resolver limites e módulos efetivos.
70. [x] Implementar cadastro e edição comercial de redes.
71. [x] Provisionar schema e role isolados por rede.
72. [x] Implementar provisionamento retomável em processo separado.
73. [x] Validar isolamento por conexão real de tenant.
74. [x] Implementar cadastro e edição de lojas.
75. [x] Aplicar quota transacional de lojas.
76. [x] Implementar emissão e revogação de código de pareamento.
77. [ ] Implementar troca de plano da assinatura.
78. [ ] Implementar edição validada dos overrides.
79. [ ] Implementar suspensão de rede.
80. [ ] Implementar reativação de rede.
81. [ ] Implementar cancelamento de rede.
82. [ ] Bloquear login de assinatura suspensa.
83. [ ] Bloquear API de cliente de assinatura suspensa.
84. [ ] Incluir módulos e limites autorizados em `/me`.
85. [ ] Aplicar bloqueio de módulos em cada rota correspondente.
86. [ ] Aplicar corte de histórico e informá-lo na resposta.
87. [ ] Aplicar permissões de plano nos menus.
88. [ ] Demonstrar criação completa de rede pelo QG.
89. [ ] Registrar aceite formal do M1.
