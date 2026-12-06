ALTER TABLE user_two_factor
ADD COLUMN enrollment_attempts INT NOT NULL DEFAULT 0,
ADD CONSTRAINT chk_totp_enrollment_attempts
    CHECK (enrollment_attempts >= 0);