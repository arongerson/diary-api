ALTER TABLE entry_attachments
    MODIFY COLUMN media_type
        ENUM('PHOTO', 'VIDEO') NOT NULL;