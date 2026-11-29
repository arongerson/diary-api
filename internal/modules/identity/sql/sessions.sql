-- name: CreateSessionFamily :execlastid
INSERT INTO auth_session_families (
    user_id,
    expires_at
)
VALUES (?, ?);

-- name: CreateSession :execlastid
INSERT INTO auth_sessions (
    family_id,
    user_id,
    refresh_token_hash,
    user_agent,
    ip_address,
    expires_at
)
VALUES (?, ?, ?, ?, ?, ?);

-- name: GetSessionByID :one
SELECT *
FROM auth_sessions
WHERE id = ?
LIMIT 1;

-- name: GetSessionByTokenHash :one
SELECT *
FROM auth_sessions
WHERE refresh_token_hash = ?
LIMIT 1;

-- name: RevokeSession :exec
UPDATE auth_sessions
SET revoked_at = CURRENT_TIMESTAMP(6)
WHERE id = ?
AND revoked_at IS NULL;

-- name: RevokeAllUserSessions :exec
UPDATE auth_sessions
SET revoked_at = CURRENT_TIMESTAMP(6)
WHERE user_id = ?
AND revoked_at IS NULL;

-- name: IsSessionFamilyActive :one
SELECT COUNT(*)
FROM auth_session_families f
JOIN users u ON u.id = f.user_id
WHERE f.id = sqlc.arg(family_id)
  AND f.user_id = sqlc.arg(user_id)
  AND f.revoked_at IS NULL
  AND f.expires_at > CURRENT_TIMESTAMP(6)
  AND u.deleted_at IS NULL
  AND u.locked = FALSE
  AND (
      u.locked_until IS NULL
      OR u.locked_until <= CURRENT_TIMESTAMP(6)
  );

-- name: RevokeSessionFamily :execrows
UPDATE auth_session_families
SET revoked_at = CURRENT_TIMESTAMP(6)
WHERE id = sqlc.arg(family_id)
  AND user_id = sqlc.arg(user_id)
  AND revoked_at IS NULL;

-- name: RevokeAllSessionFamilies :execrows
UPDATE auth_session_families
SET revoked_at = CURRENT_TIMESTAMP(6)
WHERE user_id = ?
  AND revoked_at IS NULL;

-- name: ListActiveSessionFamilies :many
SELECT
    f.id,
    f.created_at,
    f.expires_at,
    s.user_agent,
    s.ip_address,
    s.created_at AS last_refreshed_at
FROM auth_session_families f
JOIN auth_sessions s
    ON s.family_id = f.id
    AND s.user_id = f.user_id
WHERE f.user_id = ?
  AND f.revoked_at IS NULL
  AND f.expires_at > CURRENT_TIMESTAMP(6)
  AND s.consumed_at IS NULL
  AND s.revoked_at IS NULL
  AND s.expires_at > CURRENT_TIMESTAMP(6)
ORDER BY f.created_at DESC, f.id DESC;