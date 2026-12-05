ALTER TABLE entry_attachments
    MODIFY COLUMN media_type
        ENUM('PHOTO', 'VIDEO', 'DOCUMENT') NOT NULL;