
-- name: CreateUser :execlastid
INSERT INTO users (
    username,
    password_hash,
    email,
    phone_number
) VALUES (
    ?, ?, ?, ?
);


-- name: GetUserByID :one
SELECT *
FROM users
WHERE id = ?
  AND deleted_at IS NULL
LIMIT 1;


-- name: GetUserByUsername :one
SELECT *
FROM users
WHERE username = ?
  AND deleted_at IS NULL
LIMIT 1;


-- name: GetUserByEmail :one
SELECT *
FROM users
WHERE email = ?
  AND deleted_at IS NULL
LIMIT 1;


-- name: UpdateLastLogin :exec
UPDATE users
SET last_login_at = CURRENT_TIMESTAMP(6),
    failed_login_attempts = 0,
    locked_until = NULL
WHERE id = ?
  AND deleted_at IS NULL;


-- name: UpdateUserPassword :exec
UPDATE users
SET password_hash = ?
WHERE id = ?
  AND deleted_at IS NULL;


-- name: GetUserForLogin :one
SELECT *
FROM users
WHERE (
    username = sqlc.arg(identifier)
    OR email = sqlc.arg(identifier)
)
AND deleted_at IS NULL
LIMIT 1;

-- name: GetUserForUpdate :one
SELECT *
FROM users
WHERE id = ?
AND deleted_at IS NULL
FOR UPDATE;


-- name: UpdateFailedLoginState :exec
UPDATE users
SET failed_login_attempts = ?,
    locked_until = ?
WHERE id = ?
AND deleted_at IS NULL;


-- name: CompleteSuccessfulLogin :exec
UPDATE users
SET last_login_at = CURRENT_TIMESTAMP(6),
    failed_login_attempts = 0,
    locked_until = NULL
WHERE id = ?
AND deleted_at IS NULL
AND locked = FALSE;

-- name: UpdateUserEmail :exec
UPDATE users
SET email = ?,
    email_verified = FALSE,
    updated_at = CURRENT_TIMESTAMP(6)
WHERE id = ?
  AND deleted_at IS NULL;


-- name: UpdateUserPhoneNumber :exec
UPDATE users
SET phone_number = ?,
    phone_verified = FALSE,
    updated_at = CURRENT_TIMESTAMP(6)
WHERE id = ?
  AND deleted_at IS NULL;


-- name: SoftDeleteUser :execrows
UPDATE users
SET deleted_at = CURRENT_TIMESTAMP(6),
    updated_at = CURRENT_TIMESTAMP(6)
WHERE id = ?
  AND deleted_at IS NULL;