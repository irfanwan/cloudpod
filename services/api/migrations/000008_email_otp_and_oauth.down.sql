DROP TABLE IF EXISTS email_otp_codes;

ALTER TABLE users
    DROP COLUMN IF EXISTS google_id;
