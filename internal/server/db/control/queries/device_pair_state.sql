-- name: PairStateDevice :one
-- Refuse ambiguous historical keys instead of selecting/adopting a binding.
WITH candidates AS MATERIALIZED(SELECT id FROM core.devices WHERE public_key=$1 LIMIT 2)
SELECT id FROM candidates WHERE(SELECT count(*) FROM candidates)=1;
-- name: InsertPairStateChallenge :one
INSERT INTO core.device_challenges(id,device_id,nonce_hash,issued_at,expires_at,purpose)
VALUES($1,$2,$3,statement_timestamp(),statement_timestamp()+interval '60 seconds','pair_state') RETURNING expires_at;
