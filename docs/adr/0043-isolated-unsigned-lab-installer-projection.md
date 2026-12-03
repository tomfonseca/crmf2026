# Edição LAB unsigned sem alterar a admissão de produção

Com Authenticode adiado por custo, o operador autorizou definir a edição LAB e
montar seu pacote, não executar uma instalação. Escolhemos uma projeção privada,
auditável e separada do fonte, com namespaces/SID/UpgradeCode próprios e vínculo
compilado ao PC do build; rejeitamos um switch runtime de bypass ou instalar
uma raiz de confiança substituta. O módulo/assinador de produção permanece
inalterado e bloqueado sem editor aprovado.

LAB retém arquivos e verifica bytes/árvore/pares originais, **não autentica
editor**. O pacote nomeia essa limitação, pede confirmação LAB e mantém UAC,
ACL/DPAPI, canal protegido e fences contra replay. Custos: projeção precisa de
contratos/testes de deriva; certificado/aceite de produção e teste operacional
LAB são marcos separados. Hash de MachineGuid reduz execução acidental fora do
PC, não constitui prova de editor ou defesa contra administrador hostil.
