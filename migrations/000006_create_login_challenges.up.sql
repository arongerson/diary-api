CREATE TABLE login_challenges (
    id BIGINT NOT NULL AUTO_INCREMENT,
    user_id BIGINT NOT NULL,

    token_hash BINARY(32) NOT NULL,
    account_state_hash BINARY(32) NOT NULL,

    attempts INT NOT NULL DEFAULT 0,

    expires_at DATETIME(6) NOT NULL,
    consumed_at DATETIME(6) NULL,

    created_at DATETIME(6) NOT NULL
        DEFAULT CURRENT_TIMESTAMP(6),

    PRIMARY KEY (id),

    UNIQUE KEY uk_login_challenge_token (
        token_hash
    ),

    INDEX idx_login_challenge_user (
        user_id
    ),

    INDEX idx_login_challenge_expiry (
        expires_at
    ),

    CONSTRAINT fk_login_challenge_user
        FOREIGN KEY (user_id)
        REFERENCES users(id)
        ON DELETE CASCADE,

    CONSTRAINT chk_login_challenge_attempts
        CHECK (attempts >= 0)

) ENGINE=InnoDB
  DEFAULT CHARSET=utf8mb4;