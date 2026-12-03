# Instalador simples: MSI padrão + `agent setup`

Substitui os ADRs 0039–0043 (publisher fixado, renovação pela jornada, custódia
da árvore nativa, UAC/retomada por guardião e edição LAB unsigned).

A jornada de 40 telas, o worker nativo, o bootstrap do updater e a edição LAB
não chegaram a uma instalação aceita depois de várias tentativas reais. Por
decisão do operador em 02/12/2026, o piloto usa um MSI WiX padrão com uma tela
"Conectar à loja" (código de pareamento + senha do ERP) e um único comando
`agent setup`, que reutiliza a prevalidação da central, `source.Diagnose`,
`managed.Create`/`Pair`/`RecoverPair` e o serviço `CRMFAgent`.

Aceitos no piloto: MSI sem assinatura (TD-WIN-001 continua aberto), senha do ERP
passada ao `agent setup` pela linha de comando de um processo SYSTEM com
propriedades ocultas nos logs, e atualização manual rodando o MSI novo.

O código anterior foi removido do `main` e preservado na branch
`archive/installer-v1`. Detalhes: `docs/implementation/simple-installer.md`.
