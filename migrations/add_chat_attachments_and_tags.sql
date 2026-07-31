-- Migration: add attachment + booking-tag snapshot columns to chat_messages
-- Run this manually or via your migration tool if you are not using GORM AutoMigrate.

ALTER TABLE chat_messages
    MODIFY COLUMN content TEXT NULL,
    ADD COLUMN file_url VARCHAR(1000) NULL,
    ADD COLUMN file_name VARCHAR(255) NULL,
    ADD COLUMN file_size BIGINT NULL,
    ADD COLUMN file_mime_type VARCHAR(120) NULL,
    ADD COLUMN file_public_id VARCHAR(255) NULL,
    ADD COLUMN has_booking_tag BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN tag_service_name VARCHAR(255) NULL,
    ADD COLUMN tag_scheduled_date VARCHAR(20) NULL,
    ADD COLUMN tag_scheduled_time VARCHAR(20) NULL,
    ADD COLUMN tag_status VARCHAR(50) NULL;

-- message_type now also supports 'file' in addition to 'text' and 'image'.
-- If message_type was previously an ENUM in your schema, alter it; if it's VARCHAR
-- (as in the current model), no further change is needed.
