# Custódia de assinatura de dispositivos independente e pinada

O emissor de sessões de máquina não pode reutilizar a chave MFA, de release ou do
agente, nem inicializar material diante de estado de matrícula existente. Adotamos
original nativo gerado exclusivamente pelo operador isolado, cópia cifrada antes
do commit, pin público imutável no plano core e projeção individual privada;
recuperação/rekey exigem tratamento explícito, não geração substituta ou adoção.
Os perfis existentes recusam configuração desse propósito: implementar custódia
não autoriza expor endpoints antes dos limites de ingresso e demais pré-condições.
