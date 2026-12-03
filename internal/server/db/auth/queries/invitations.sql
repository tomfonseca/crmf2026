-- name: LockUserAdmission :one
SELECT core.lock_user_admission($1::uuid)::boolean;

-- name: CountNetworkUsers :one
SELECT count(DISTINCT user_id) FROM auth.user_grants WHERE tenant_id=$1;

-- name: InsertInvitedUser :exec
INSERT INTO auth.users(id,email,name,status) VALUES($1,$2::text::auth.citext,$3,'invited');

-- name: InsertInvitedGrant :exec
INSERT INTO auth.user_grants(id,user_id,role,tenant_id,store_id,seller_code)
VALUES($1,$2,$3,$4,$5,$6);

-- name: InvitationStoreAllowed :one
SELECT EXISTS(SELECT 1 FROM core.stores WHERE id=$1 AND tenant_id=$2 AND status='active');

-- name: InsertInviteToken :one
INSERT INTO auth.user_tokens(token_hash,user_id,kind,realm,created_at,expires_at)
VALUES($1,$2,'invite',$3,statement_timestamp(),statement_timestamp()+interval '72 hours')
RETURNING expires_at;

-- name: InsertInvitationDelivery :exec
INSERT INTO auth.invitation_deliveries(id,user_id,tenant_id,realm,custody_id,payload_enc)
VALUES($1,$2,$3,$4,$5,$6);

-- name: ExpireInvitationDeliveries :exec
UPDATE auth.invitation_deliveries SET state='finished',payload_enc=NULL,finished_at=clock_timestamp()
WHERE (state='pending' AND expires_at<=clock_timestamp())
 OR (state='claimed' AND claimed_at<clock_timestamp()-interval '2 minutes');

-- name: PruneInvitationDeliveries :exec
DELETE FROM auth.invitation_deliveries WHERE state='finished' AND finished_at<clock_timestamp()-interval '1 day';

-- name: AuditInvitation :exec
INSERT INTO core.audit_log(actor_user_id,tenant_id,action,target,detail)
VALUES($1,$2,'auth.invitation_created',$3,jsonb_build_object('realm',sqlc.arg(realm)::text));
