CREATE TABLE auth_session_families (
    id BIGINT NOT NULL AUTO_INCREMENT,
    user_id BIGINT NOT NULL,
    expires_at DATETIME(6) NOT NULL,
    revoked_at DATETIME(6) NULL,
    created_at DATETIME(6) NOT NULL
        DEFAULT CURRENT_TIMESTAMP(6),

    PRIMARY KEY (id),

    INDEX idx_session_families_user (user_id),

    CONSTRAINT fk_session_families_user
        FOREIGN KEY (user_id)
        REFERENCES users(id)
        ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

ALTER TABLE auth_sessions
    ADD COLUMN family_id BIGINT NULL,
    ADD COLUMN consumed_at DATETIME(6) NULL;

-- Preserve sessions created before this migration.
INSERT INTO auth_session_families (
    id,
    user_id,
    expires_at,
    revoked_at,
    created_at
)
SELECT
    id,
    user_id,
    expires_at,
    revoked_at,
    created_at
FROM auth_sessions;

UPDATE auth_sessions
SET family_id = id;

ALTER TABLE auth_sessions
    MODIFY COLUMN family_id BIGINT NOT NULL,
    ADD INDEX idx_sessions_family (family_id),
    ADD CONSTRAINT fk_sessions_family
        FOREIGN KEY (family_id)
        REFERENCES auth_session_families(id)
        ON DELETE CASCADE;