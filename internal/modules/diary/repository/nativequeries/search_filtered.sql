
-- Authorization-aware filtered hybrid entry search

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

    CASE
        WHEN JSON_LENGTH(actor.search_patterns) = 0
        THEN 0

        ELSE (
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
        )
    END AS relevance

FROM diary_entries e

INNER JOIN diaries d
    ON d.id = e.diary_id

CROSS JOIN (
    SELECT
        CAST(? AS SIGNED) AS user_id,
        CAST(? AS JSON) AS search_patterns,
        CAST(? AS SIGNED) AS diary_id,
        CAST(? AS DATETIME(6)) AS from_date,
        CAST(? AS DATETIME(6)) AS to_date,
        CAST(? AS CHAR(10)) AS sort_mode,
        CONVERT(? USING utf8mb4) AS metadata_key,
        CONVERT(? USING utf8mb4) AS metadata_value
) AS actor

LEFT JOIN diary_access da
    ON da.diary_id = d.id
    AND da.user_id = actor.user_id

WHERE
    d.deleted_at IS NULL

    AND e.deleted_at IS NULL

    -- Diary authorization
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

    -- Entry authorization
    AND (
        e.is_private = FALSE
        OR e.owner_id = actor.user_id
    )

    -- Search patterns must be a JSON array
    AND JSON_TYPE(actor.search_patterns) = 'ARRAY'

    -- Require at least one actual search criterion
    AND (
        JSON_LENGTH(actor.search_patterns) > 0
        OR actor.diary_id IS NOT NULL
        OR actor.from_date IS NOT NULL
        OR actor.to_date IS NOT NULL
        OR actor.metadata_key IS NOT NULL
    )

    -- Optional diary filter
    AND (
        actor.diary_id IS NULL
        OR e.diary_id = actor.diary_id
    )

    -- Optional inclusive lower date boundary
    AND (
        actor.from_date IS NULL
        OR e.occurred_at >= actor.from_date
    )

    -- Optional exclusive upper date boundary
    AND (
        actor.to_date IS NULL
        OR e.occurred_at < actor.to_date
    )

    AND (
        actor.metadata_value IS NULL
        OR actor.metadata_key IS NOT NULL
    )

    AND (
        actor.metadata_key IS NULL

        OR (
            actor.metadata_value IS NULL
            AND JSON_CONTAINS_PATH(
                e.key_values,
                'one',
                CONCAT(
                    '$.',
                    JSON_QUOTE(actor.metadata_key)
                )
            ) = 1
        )

        OR (
            actor.metadata_value IS NOT NULL
            AND JSON_CONTAINS(
                e.key_values,
                JSON_OBJECT(
                    COALESCE(actor.metadata_key, ''),
                    actor.metadata_value
                )
            ) = 1
        )
    )

    -- Validate supported sorting modes
    AND actor.sort_mode IN (
        'relevance',
        'newest',
        'oldest'
    )

    -- Relevance sorting requires text
    AND (
        actor.sort_mode <> 'relevance'
        OR JSON_LENGTH(actor.search_patterns) > 0
    )

    -- Every supplied search term must match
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
    CASE
        WHEN actor.sort_mode = 'relevance'
        THEN relevance
    END DESC,

    CASE
        WHEN actor.sort_mode IN ('relevance', 'newest')
        THEN e.occurred_at
    END DESC,

    CASE
        WHEN actor.sort_mode = 'oldest'
        THEN e.occurred_at
    END ASC,

    CASE
        WHEN actor.sort_mode IN ('relevance', 'newest')
        THEN e.id
    END DESC,

    CASE
        WHEN actor.sort_mode = 'oldest'
        THEN e.id
    END ASC

LIMIT ? OFFSET ?;
