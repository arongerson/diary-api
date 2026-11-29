
CREATE TABLE diaries (
    id BIGINT NOT NULL AUTO_INCREMENT,
    name VARCHAR(100) NOT NULL,
    description VARCHAR(1000) NULL,
    owner_id BIGINT NOT NULL,

    is_private BOOLEAN NOT NULL DEFAULT TRUE,

    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
        ON UPDATE CURRENT_TIMESTAMP(6),
    deleted_at DATETIME(6) NULL,

    PRIMARY KEY (id),
    INDEX idx_diaries_owner (owner_id, deleted_at),

    CONSTRAINT fk_diaries_owner
        FOREIGN KEY (owner_id) REFERENCES users(id),

    CONSTRAINT chk_diary_name
        CHECK (CHAR_LENGTH(TRIM(name)) > 0)
) ENGINE=InnoDB
  DEFAULT CHARSET=utf8mb4
  COLLATE=utf8mb4_0900_ai_ci;


CREATE TABLE diary_entries (
    id BIGINT NOT NULL AUTO_INCREMENT,
    diary_id BIGINT NOT NULL,
    owner_id BIGINT NOT NULL,

    title VARCHAR(100) NOT NULL,
    description TEXT NOT NULL,

    occurred_at DATETIME(6) NOT NULL,

    latitude DECIMAL(9,6) NULL,
    longitude DECIMAL(9,6) NULL,

    key_values JSON NOT NULL DEFAULT (JSON_OBJECT()),

    is_private BOOLEAN NOT NULL DEFAULT TRUE,
    version BIGINT NOT NULL DEFAULT 1,

    updated_by BIGINT NOT NULL,

    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
        ON UPDATE CURRENT_TIMESTAMP(6),
    deleted_at DATETIME(6) NULL,

    PRIMARY KEY (id),

    INDEX idx_entries_diary_date (
        diary_id, deleted_at, occurred_at, id
    ),

    INDEX idx_entries_owner (
        owner_id, deleted_at
    ),

    FULLTEXT KEY idx_entries_search (
        title, description
    ),

    CONSTRAINT fk_entries_diary
        FOREIGN KEY (diary_id) REFERENCES diaries(id),

    CONSTRAINT fk_entries_owner
        FOREIGN KEY (owner_id) REFERENCES users(id),

    CONSTRAINT fk_entries_updated_by
        FOREIGN KEY (updated_by) REFERENCES users(id),

    CONSTRAINT chk_entry_title
        CHECK (CHAR_LENGTH(TRIM(title)) > 0),

    CONSTRAINT chk_entry_description
        CHECK (CHAR_LENGTH(description) <= 10000),

    CONSTRAINT chk_entry_latitude
        CHECK (latitude BETWEEN -90 AND 90),

    CONSTRAINT chk_entry_longitude
        CHECK (longitude BETWEEN -180 AND 180),

    CONSTRAINT chk_entry_location
        CHECK (
            (latitude IS NULL AND longitude IS NULL)
            OR
            (latitude IS NOT NULL AND longitude IS NOT NULL)
        ),

    CONSTRAINT chk_entry_metadata
        CHECK (JSON_TYPE(key_values) = 'OBJECT'),

    CONSTRAINT chk_entry_version
        CHECK (version > 0)
) ENGINE=InnoDB
  DEFAULT CHARSET=utf8mb4
  COLLATE=utf8mb4_0900_ai_ci;


CREATE TABLE diary_access (
    diary_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,

    permission ENUM('READ', 'READ_WRITE') NOT NULL,

    granted_by BIGINT NOT NULL,

    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
        ON UPDATE CURRENT_TIMESTAMP(6),

    PRIMARY KEY (diary_id, user_id),
    INDEX idx_diary_access_user (user_id, diary_id),

    CONSTRAINT fk_access_diary
        FOREIGN KEY (diary_id) REFERENCES diaries(id)
        ON DELETE CASCADE,

    CONSTRAINT fk_access_user
        FOREIGN KEY (user_id) REFERENCES users(id)
        ON DELETE CASCADE,

    CONSTRAINT fk_access_granted_by
        FOREIGN KEY (granted_by) REFERENCES users(id)
) ENGINE=InnoDB
  DEFAULT CHARSET=utf8mb4;
