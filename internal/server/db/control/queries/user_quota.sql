-- name: UserAdmissionPolicy :one
SELECT core.user_admission_policy($1::uuid)::jsonb;
