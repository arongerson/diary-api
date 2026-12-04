
-- Authorization-aware hybrid entry search
SELECT
    e.id,
    e.diary_id,
    d.name AS diary_name,
    e.owner_id,
    e.title,
    e.description,
    e.occurred_at,
    e.is_private,
    e.version,
    e.key_values,

    CAST(
        CASE
            WHEN d.owner_id = actor.user_id
                THEN 'OWNER'
            ELSE da.permission
        END
        AS CHAR(10)
    ) AS effective_permission,

   (
        CASE
            WHEN MATCH(e.title, e.description)
                AGAINST(? IN NATURAL LANGUAGE MODE) > 0
            THEN 100
            ELSE 0
        END

        +

        CASE
            WHEN MATCH(e.title, e.description)
                AGAINST(? IN BOOLEAN MODE) > 0
            THEN 40
            ELSE 0
        END

        +

        CASE
            WHEN e.title LIKE ? ESCAPE '!'
            THEN 20
            ELSE 0
        END

        +

        CASE
            WHEN e.description LIKE ? ESCAPE '!'
            THEN 10
            ELSE 0
        END

    ) AS relevance

FROM diary_entries e

INNER JOIN diaries d
    ON d.id = e.diary_id

CROSS JOIN (
    SELECT
        CAST(? AS SIGNED) AS user_id,
        CAST(? AS JSON) AS search_patterns
) AS actor

LEFT JOIN diary_access da
    ON da.diary_id = d.id
    AND da.user_id = actor.user_id

WHERE
    d.deleted_at IS NULL

    AND e.deleted_at IS NULL

    AND (
        d.owner_id = actor.user_id

        OR (
            d.is_private = FALSE

            AND da.permission IN (
                'READ',
                'READ_WRITE'
            )
        )
    )

    AND (
        e.is_private = FALSE
        OR e.owner_id = actor.user_id
    )

    AND JSON_LENGTH(actor.search_patterns) > 0

    AND NOT EXISTS (
        SELECT 1

        FROM JSON_TABLE(
            actor.search_patterns,
            '$[*]'
            COLUMNS (
                pattern VARCHAR(500)
                    CHARACTER SET utf8mb4
                    PATH '$'
            )
        ) AS st

        WHERE NOT (
            e.title LIKE
                CONVERT(st.pattern USING utf8mb4)
                COLLATE utf8mb4_0900_ai_ci
                ESCAPE '!'

            OR COALESCE(e.description, '') LIKE
                CONVERT(st.pattern USING utf8mb4)
                COLLATE utf8mb4_0900_ai_ci
                ESCAPE '!'
        )
    )

ORDER BY
    relevance DESC,
    e.occurred_at DESC,
    e.id DESC

LIMIT ? OFFSET ?;
