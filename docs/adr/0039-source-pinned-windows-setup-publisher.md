# Editor do setup pinado em fonte, sem autoridade LAB substituta

Para a distribuição Windows, a cadeia Authenticode sozinha não identifica o editor
CRMF autorizado. Vinculamos a entrada nativa e o worker ao SHA-256 do certificado
leaf DER do **assinante primário efetivamente verificado** pelo WinTrust, com pin
constante em fonte; não ao subject/CN, recibo, perfil, variável ou certificado
extraído de PKCS#7 sem vínculo à verificação. O pin continua vazio e recusa tudo
até existir identificação pública autorizada e mudança revisada de release.

Preferimos o certificado exato ao nome textual ou SPKI para reduzir ambiguidade e
não autorizar silenciosamente certificados futuros com a mesma chave. Renovação,
rotação e rollback exigirão política/revisão explícita; nenhuma chave/certificado
foi criada/importada e nenhuma custódia Ed25519, SSH ou de backup foi reutilizada.
A verificação pede revogação com cache local e sem fallback online/sem revogação;
aceite operacional da política, editor real e Windows descartável seguem pendentes.
Isso não autoriza elevação/operação, não aprova SmartScreen/WDAC e não resolve
custódia de ancestrais pré-UAC ou a transição do LAB 0.1.0 sem assinatura.
