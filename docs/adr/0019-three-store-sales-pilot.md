# Priorizar o piloto gratuito de vendas em três lojas

O usuário precisa de agentes instaláveis, recepção, tratamento, PostgreSQL e Dash reais para três lojas parceiras sem cobrança, não da conclusão de toda a plataforma comercial. O caminho crítico passa a ser [P1–P6](../implementation/pilot-three-stores.md), reutilizando o que existe e adiando QG completo, cobrança, automações comerciais, gestão avançada de conta, MSI e OTA sem declarar M1–M8 concluídos. O perfil do piloto preserva autenticação, MFA vigente, isolamento entre parceiros, ERP somente leitura, ingestão idempotente, bruto recuperável e backups, mas substitui os requisitos de infraestrutura/fluxo abaixo somente para esse recorte.

## Desvios deliberados do plano completo

- Parquet enviado diretamente por HTTPS à API e conservado em volume privado
  imutável pela aplicação, com checksum e backup externo criptografado; não
  exigir serviço S3/Blob, URLs assinadas ou novos fornecedores no caminho inicial.
- Custódia explícita de piloto na VPS: segredos exclusivos desse ambiente,
  identificados por versão, protegidos por permissões e montados somente onde
  necessários. Um adapter de produção deverá ser implementado/testado; não
  habilitar `DevelopmentFiles`, copiar chaves locais ou remover guards. Escrita
  de custódia/DDL permanece separada dos leitores de execução, sem montagem da
  custódia geral ou credenciais do migrador na API/worker.
- Provisionamento das poucas redes/lojas e acesso inicial assistidos por operador
  autorizado; plano interno gratuito sem gateway, fatura ou expiração acidental.
  Convite/recuperação por link de uso único entregue em canal privado, sem exigir
  provedor de e-mail e sem auto-login, senha compartilhada ou bootstrap público.
- Agente Windows como serviço com pacote de instalação assistida e atualização
  manual versionada. Não desabilitar proteções Windows; MSI, OTA, updater e
  distribuição em ondas ficam no backlog.
- Dash inicial de vendas por período/loja; métricas sem validação, como CMV,
  lucro, metas e fidelidade, ficam indisponíveis. Custo desconhecido admite NULL
  no modelo do piloto, nunca zero fictício ou soma parcial apresentada como CMV.
- Custódia/armazenamento gerenciados, escala de centenas de dispositivos e todas
  as telas/papéis do produto completo não condicionam o aceite deste piloto.

Decisão documental: nenhum adapter, instalador, coleta em campo, alteração de
banco ou deploy é implementado/aprovado tecnicamente por este registro. Abertura
pública exige testes do recorte, recuperação comprovada e procedimento autorizado
de acesso de produção, preservando o administrador/passkey local existente.
