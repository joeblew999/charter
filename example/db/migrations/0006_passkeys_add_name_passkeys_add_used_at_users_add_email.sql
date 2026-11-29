-- Written by charter check --fix from db/schema.sql: don't edit. Change the schema, then charter check --fix.

ALTER TABLE passkeys ADD COLUMN name TEXT NOT NULL DEFAULT '';
ALTER TABLE passkeys ADD COLUMN used_at TEXT;
ALTER TABLE users ADD COLUMN email TEXT;
