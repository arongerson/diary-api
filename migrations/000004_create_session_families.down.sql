ALTER TABLE auth_sessions
    DROP FOREIGN KEY fk_sessions_family,
    DROP INDEX idx_sessions_family,
    DROP COLUMN family_id,
    DROP COLUMN consumed_at;

DROP TABLE auth_session_families;