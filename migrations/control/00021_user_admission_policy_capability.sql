-- +goose Up
-- 00020 is already applied: restore the original table-level isolation with
-- a forward-only migration, not by rewriting history or weakening role tests.
REVOKE SELECT (tenant_id,status,plan_id,overrides) ON core.subscriptions FROM crmf_auth;
REVOKE SELECT (id,sync_interval_seconds,max_stores,max_users,history_months,modules) ON core.plans FROM crmf_auth;

-- Only the effective-policy projection is exposed, never billing references,
-- prices, raw table access or any metadata mutation capability.
-- +goose StatementBegin
CREATE FUNCTION core.user_admission_policy(network uuid)
RETURNS jsonb
LANGUAGE sql SECURITY DEFINER STABLE SET search_path=pg_catalog AS $$
 SELECT jsonb_build_object('tenant_status',t.status,'subscription_status',s.status,
 'sync_interval_seconds',p.sync_interval_seconds,'max_stores',p.max_stores,
 'max_users',p.max_users,'history_months',p.history_months,'modules',p.modules,'overrides',s.overrides)
 FROM core.tenants t JOIN core.subscriptions s ON s.tenant_id=t.id
 JOIN core.plans p ON p.id=s.plan_id WHERE t.id=network;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION core.user_admission_policy(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION core.user_admission_policy(uuid) TO crmf_auth;

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 RAISE EXCEPTION 'user_admission_policy_capability is irreversible; deploy a forward migration';
END $$;
-- +goose StatementEnd
