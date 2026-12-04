# F5D — cancelar cadastro pendente e identificar conflito de filial

Base: `2193e83` (main com F5B); branch `sync/f5d-cancelar-conflito`.
Contrato: F5 §4. Sem migração: estados, revogação e registro permanente já existem.

## Comportamento

- `DELETE /v1/hq/stores/{id}/enrollments/{device_id}`: sessão de plataforma
  com papel administrador, proteções de origem/CSRF existentes, sem corpo/query.
- Uma transação trava rede → loja → código atual → matrícula, como Pair/Renew.
  Atualiza pending → cancelled, revoga o código atual e grava
  `hq.device_enrollment_cancelled` (ator, rede, matrícula, loja e pairing_id).
  Não apaga dispositivo, matrícula, código, histórico nem vínculo da filial.
- Retorna 204 também se já cancelled, sem duplicar auditoria ou alterar novo
  código de um cadastro posterior. Paired retorna 409, mesmo com dispositivo
  revogado. IDs inexistentes/de outra loja retornam 404. Permite limpeza em
  rede suspensa/loja inativa. Auditoria falhou → rollback integral.
- Após cancelar, a loja admite outra matrícula; a filial continua reservada
  para a mesma loja no registro permanente. Outra rede pode usar o mesmo número.
- O POST de matrícula identifica proprietário por tenant_id + source_store no
  registro permanente, nunca por dado livre recebido ou por mensagem SQL.
  Só esse conflito tem o complemento abaixo (application/problem+json):

```json
{
  "type": "device_enrollment_conflict",
  "title": "A filial já está vinculada a outra loja desta rede.",
  "status": 409,
  "conflict": {
    "reason": "source_store_taken",
    "store_id": "7d812f65-b2e2-4dcc-8051-073bf344ca65",
    "store_code": "LOJA01",
    "store_name": "Loja sintética"
  }
}
```

- Validação ocorre depois da autenticação/autorização de plataforma. O handler
  especializado também exige um principal de plataforma antes de serializar
  metadados. Os handlers genéricos não serializam esse complemento.
- Busy, versão divergente, limites, outras constraints e indisponibilidade não
  recebem conflict. O guard SQL permanece como defesa contra inserções diretas
  concorrentes: se ele detectar disputa, rollback ANTES de consultar o dono.
  Sem prova do vínculo, retorna indisponibilidade, não inventa dono/conflito.

## Validação

- `python scripts/tasks.py gen`: sqlc e clientes Go/TS gerados.
- `lint-backend`, `test-backend`, `build-backend`: verdes.
- `lint-web` (inclui typecheck), `test-web`: verdes (228 testes/37 arquivos).
- `bash tests/integration/sales-ingestion.sh`: verde em PostgreSQL 16.16 isolado,
  incluindo ingestão, recepção e administração. A execução em paralelo às outras
  suítes encontrou lock_timeout no teste preexistente
  TestApplyRowsBoundedBatchAndConcurrentOverlap; reexecução serial passou integralmente.
- Cobertura nova: autorização, CSRF/CORS, corpo/query/ID inválidos, cancelamento
  concorrente idempotente, rollback de auditoria, código inutilizável, preservação
  da filial/histórico, recadastro, retry após recadastro sem revogar código novo,
  409 de paired/revogado, disputa real Pair × DELETE com vencedor exclusivo,
  conflito tipado/demais erros sem metadados e isolamento entre redes.

## Leituras complementares

F5 §4 e regras comuns; app `device_enrollment.go`, `device_pairing_renewal.go`,
`device_enrollment{,_error}_test.go`, `plans.go`; httpapi `device_enrollment.go`,
`device_admin.go`, `stores.go`, `router.go`, `auth.go`, `plans.go`,
`auth_integration_test.go`, `plans_integration_test.go`,
`device_enrollment{,_integration}_test.go`, `device_replacement_integration_test.go`,
`catalog_guards_test.go`; deviceauth `service.go`; queries `pairing.sql`, gerados
sqlc/OpenAPI e trechos de migrações de sessões. Somente fixtures sintéticas;
nenhum acesso ao ERP, push, deploy ou alteração de banco persistente.
