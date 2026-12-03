# ADR0021 — Leitura pessoal do Dash e projeção restrita de credenciais

O recorte inicial usa `GET /v1/dash/report`: sessão viva resolve rede, lojas e vínculo de vendedor; o manager existente escolhe o pool, e SQLC lê agregados em transação somente leitura. A API deriva indicadores, série mensal e linhas de metas com decimais exatos em strings; ausência/cobertura parcial não vira zero, metas exigem ciclo exato e validação sem sobreposição, e calendário/população não homologados continuam indisponíveis.

A API pode receber uma projeção explícita, privada, versionada e montada somente leitura das credenciais restritas dos tenants autorizados (`DASH_CREDENTIALS_FILE`), sem diretório global de custódia nem operação de criação/rotação. Esse leitor não substitui os guards Azure da autenticação/provisionamento, não prepara a projeção automaticamente, não migra tenants persistentes e não autoriza cópia de segredos locais para a VPS.

Contexto e limites: [contrato de implementação](../implementation/dash-read-api.md), [modelo de dados](../design/dash-data-model.md), [plano vigente](../implementation/pilot-two-phases.md).
