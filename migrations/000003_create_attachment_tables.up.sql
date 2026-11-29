
CREATE TABLE entry_attachments (
    id BIGINT NOT NULL AUTO_INCREMENT,
    entry_id BIGINT NOT NULL,

    media_type ENUM('PHOTO', 'VIDEO') NOT NULL,

    storage_key VARCHAR(512) NOT NULL,
    original_filename VARCHAR(255) NOT NULL,
    content_type VARCHAR(100) NOT NULL,

    size_bytes BIGINT NOT NULL,
    sort_order INT NOT NULL DEFAULT 0,

    uploaded_by BIGINT NOT NULL,

    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    deleted_at DATETIME(6) NULL,

    PRIMARY KEY (id),
    UNIQUE KEY uk_attachments_storage_key (storage_key),

    INDEX idx_attachments_entry (
        entry_id, deleted_at, sort_order
    ),

    CONSTRAINT fk_attachments_entry
        FOREIGN KEY (entry_id) REFERENCES diary_entries(id),

    CONSTRAINT fk_attachments_uploaded_by
        FOREIGN KEY (uploaded_by) REFERENCES users(id),

    CONSTRAINT chk_attachment_size
        CHECK (size_bytes > 0),

    CONSTRAINT chk_attachment_sort_order
        CHECK (sort_order >= 0)
) ENGINE=InnoDB
  DEFAULT CHARSET=utf8mb4
  COLLATE=utf8mb4_0900_ai_ci;
