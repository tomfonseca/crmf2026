-- +goose Up
CREATE INDEX device_challenges_expired_idx ON core.device_challenges(expires_at,id);
CREATE INDEX device_sessions_expired_idx ON core.device_sessions(expires_at,id);
CREATE INDEX device_attempts_expired_idx ON core.device_attempts(window_start,purpose,kind,slot);
-- No general DELETE on throttles: only this bounded expired-state capability.
-- +goose StatementBegin
CREATE FUNCTION core.prune_device_state(p_limit integer)
RETURNS TABLE(challenges bigint,sessions bigint,attempts bigint)
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF p_limit IS NULL OR p_limit<1 OR p_limit>200 THEN
  RAISE EXCEPTION 'invalid device maintenance bound' USING ERRCODE='22023';
 END IF;
 WITH victims AS MATERIALIZED(
  SELECT id FROM core.device_challenges WHERE expires_at<=statement_timestamp()
  ORDER BY expires_at,id LIMIT p_limit FOR UPDATE SKIP LOCKED
 ),removed AS(
  DELETE FROM core.device_challenges d USING victims v
  WHERE d.id=v.id AND d.expires_at<=statement_timestamp() RETURNING d.id
 ) SELECT count(*) INTO challenges FROM removed;
 WITH victims AS MATERIALIZED(
  SELECT id FROM core.device_sessions WHERE expires_at<=statement_timestamp()
  ORDER BY expires_at,id LIMIT p_limit FOR UPDATE SKIP LOCKED
 ),removed AS(
  DELETE FROM core.device_sessions d USING victims v
  WHERE d.id=v.id AND d.expires_at<=statement_timestamp() RETURNING d.id
 ) SELECT count(*) INTO sessions FROM removed;
 WITH victims AS MATERIALIZED(
  SELECT purpose,kind,slot FROM core.device_attempts
  WHERE window_start<=statement_timestamp()-interval '1 minute'
  ORDER BY window_start,purpose,kind,slot LIMIT p_limit FOR UPDATE SKIP LOCKED
 ),removed AS(
  DELETE FROM core.device_attempts d USING victims v
  WHERE(d.purpose,d.kind,d.slot)=(v.purpose,v.kind,v.slot)
  AND d.window_start<=statement_timestamp()-interval '1 minute' RETURNING d.slot
 ) SELECT count(*) INTO attempts FROM removed;
 IF challenges+sessions+attempts>0 THEN
  INSERT INTO core.audit_log(action,detail)VALUES('device.maintenance_pruned',
   jsonb_build_object('expired_challenges',challenges,'expired_sessions',sessions,'expired_attempts',attempts));
 END IF;
 RETURN NEXT;
END $$;
-- +goose StatementEnd
ALTER FUNCTION core.prune_device_state(integer) OWNER TO crmf_migrator;
REVOKE ALL ON FUNCTION core.prune_device_state(integer) FROM PUBLIC,crmf_auth;
GRANT EXECUTE ON FUNCTION core.prune_device_state(integer) TO crmf_core;
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'device state maintenance is irreversible; deploy a forward migration'; END $$;
-- +goose StatementEnd
