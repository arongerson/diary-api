
-- name: CreateDiary :execlastid
INSERT INTO diaries (
    name,
    description,
    owner_id,
    is_private
) VALUES (
    ?, ?, ?, ?
);


-- name: GetOwnedDiaryByID :one
SELECT *
FROM diaries
WHERE id = ?
  AND owner_id = ?
  AND deleted_at IS NULL
LIMIT 1;


-- name: ListAccessibleDiaries :many
SELECT d.*
FROM diaries d
WHERE d.deleted_at IS NULL
  AND (
      d.owner_id = sqlc.arg(user_id)
      OR (
          d.is_private = FALSE
          AND EXISTS (
              SELECT 1
              FROM diary_access da
              WHERE da.diary_id = d.id
                AND da.user_id = sqlc.arg(user_id)
          )
      )
  )
ORDER BY d.created_at DESC, d.id DESC
LIMIT ? OFFSET ?;
