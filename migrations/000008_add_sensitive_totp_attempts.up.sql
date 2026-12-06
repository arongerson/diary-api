ALTER TABLE user_two_factor
    ADD COLUMN sensitive_failed_attempts INT NOT NULL DEFAULT 0,
    ADD COLUMN sensitive_window_started_at DATETIME(6) NULL,
    ADD CONSTRAINT chk_sensitive_totp_attempts
        CHECK (sensitive_failed_attempts >= 0);