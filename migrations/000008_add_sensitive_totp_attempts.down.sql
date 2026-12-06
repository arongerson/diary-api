ALTER TABLE user_two_factor
    DROP CHECK chk_sensitive_totp_attempts,
    DROP COLUMN sensitive_failed_attempts,
    DROP COLUMN sensitive_window_started_at;