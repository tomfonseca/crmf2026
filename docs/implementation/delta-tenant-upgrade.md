# Delta: atualização das redes existentes para tenant 00004

Procedimento proposto, não executado. Ver [tenant-provisioning.md](tenant-provisioning.md)
para custódia, credenciais, privilégios e comando do operador.

1. Com autorização operacional e backup/recuperação disponíveis, usar a mesma
   versão do provisionador que incorpora `tenant/00004_source_sale_rows.sql`.
2. Repetir o provisionamento **idêntico** da rede existente: mesmo slug, razão
   social, CNPJ quando presente e plano. Usar os ambientes privados e credenciais
   do provisionador, nunca da API; não passar segredos na linha de comando/log.
3. A rodada idêntica aplica migrações pendentes no schema validado, mantém a
   credencial original e publica a versão real no controle. Conferir versão 4,
   readiness e probe restrito; não alterar tabelas/versões manualmente.
4. Só então autorizar o envio delta. Rede ainda na tenant 3 recebe HTTP 503
   `tenant_upgrade_required`; conservar o lote/chave e repetir após atualização.

Não recriar rede/schema, rotacionar segredo, adotar recurso parcial nem executar
bootstrap auth. Nenhuma atualização de rede, migração real ou ativação VPS faz
parte da E08. O Caddyfile alterado é apenas candidato.
