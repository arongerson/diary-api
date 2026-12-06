-- name: CreateRecoveryCode :exec
INSERT INTO recovery_codes (
    user_id,
    code_hash
) VALUES (?, ?);

-- name: GetRecoveryCodeForUpdate :one
SELECT *
FROM recovery_codes
WHERE user_id = ?
  AND code_hash = ?
  AND consumed_at IS NULL
FOR UPDATE;

-- name: ConsumeRecoveryCode :execrows
UPDATE recovery_codes
SET consumed_at = CURRENT_TIMESTAMP(6)
WHERE id = ?
  AND consumed_at IS NULL;

-- name: CountRemainingRecoveryCodes :one
SELECT COUNT(*)
FROM recovery_codes
WHERE user_id = ?
  AND consumed_at IS NULL;

-- name: DeleteUserRecoveryCodes :exec
DELETE FROM recovery_codes
WHERE user_id = ?;