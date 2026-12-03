-- name: FirstAdminTenantReady :one
SELECT core.first_admin_tenant_ready($1::uuid)::boolean;

-- name: FirstAdminAdmission :one
SELECT a.*,u.email::text AS email,u.name,u.status FROM auth.first_network_admin_admissions a
JOIN auth.users u ON u.id=a.user_id WHERE a.tenant_id=$1;

-- name: LockFirstAdminAdmission :one
SELECT * FROM auth.first_network_admin_admissions WHERE tenant_id=$1 FOR UPDATE;

-- name: FirstAdminProofOwner :one
SELECT tenant_id,user_id FROM auth.first_network_admin_admissions WHERE proof_hash=$1;

-- name: InsertFirstAdminAdmission :exec
INSERT INTO auth.first_network_admin_admissions(tenant_id,user_id,proof_hash,issued_at,expires_at)
VALUES($1,$2,$3,statement_timestamp(),statement_timestamp()+interval '72 hours');

-- name: RenewFirstAdminAdmission :exec
UPDATE auth.first_network_admin_admissions SET proof_hash=$2,revision=revision+1,
 issued_at=statement_timestamp(),expires_at=statement_timestamp()+interval '72 hours'
WHERE tenant_id=$1 AND consumed_at IS NULL;

-- name: ConsumeFirstAdminAdmission :execrows
UPDATE auth.first_network_admin_admissions SET consumed_at=clock_timestamp()
WHERE tenant_id=$1 AND proof_hash=$2 AND consumed_at IS NULL AND expires_at>clock_timestamp();

-- name: FirstAdminGrantAllowed :one
SELECT (count(*)=1 AND count(*) FILTER(WHERE role='network_admin' AND tenant_id=$2 AND store_id IS NULL AND seller_code IS NULL)=1)::boolean
FROM auth.user_grants WHERE user_id=$1;

-- name: ActivateFirstAdmin :execrows
UPDATE auth.users SET status='active',password_hash=$2,password_changed_at=clock_timestamp(),updated_at=clock_timestamp()
WHERE id=$1 AND status='invited' AND password_hash IS NULL AND mfa_enabled_at IS NULL;

-- name: AuditFirstAdmin :exec
INSERT INTO core.audit_log(actor_user_id,tenant_id,action,target,detail)
VALUES($1,$2,$3,$4,'{"realm":"tenant","role":"network_admin","delivery":"assisted"}'::jsonb);
