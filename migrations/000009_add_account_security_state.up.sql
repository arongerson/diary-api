ALTER TABLE users ADD COLUMN second_factor_failures INT NOT NULL DEFAULT 0, ADD COLUMN second_factor_window DATETIME(6) NULL;
DELETE FROM recovery_codes;
