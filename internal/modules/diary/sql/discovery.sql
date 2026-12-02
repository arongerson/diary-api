
-- name: ListAccessibleDiariesFiltered :many
SELECT
    d.*,
    CAST(
        CASE
            WHEN d.owner_id = da_user.user_id
                THEN 'OWNER'
            ELSE da.permission
        END AS CHAR(10)
    ) AS effective_permission
FROM diaries d
CROSS JOIN (
    SELECT
        CAST(? AS SIGNED) AS user_id,
        CAST(? AS CHAR(10)) AS diary_scope,
        CAST(? AS CHAR(10)) AS permission_filter
) AS da_user
LEFT JOIN diary_access da
    ON da.diary_id = d.id
    AND da.user_id = da_user.user_id
WHERE d.deleted_at IS NULL

  AND (
      d.owner_id = da_user.user_id
      OR (
          d.is_private = FALSE
          AND da.permission IN (
              'READ',
              'READ_WRITE'
          )
      )
  )

  AND (
      da_user.diary_scope = 'all'
      OR (
          da_user.diary_scope = 'owned'
          AND d.owner_id = da_user.user_id
      )
      OR (
          da_user.diary_scope = 'shared'
          AND d.owner_id <> da_user.user_id
      )
  )

  AND (
      da_user.permission_filter = ''
      OR (
          da_user.permission_filter = 'OWNER'
          AND d.owner_id = da_user.user_id
      )
      OR (
          da_user.permission_filter IN (
              'READ',
              'READ_WRITE'
          )
          AND d.owner_id <> da_user.user_id
          AND da.permission COLLATE utf8mb4_0900_ai_ci =
              da_user.permission_filter
      )
  )

ORDER BY d.created_at DESC, d.id DESC
LIMIT ? OFFSET ?;
