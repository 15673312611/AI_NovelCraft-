-- Keep volume ownership metadata, but store the active profile contract as name,
-- summary and description. Legacy detail columns remain for old records.
ALTER TABLE volume_character_profiles
  ADD COLUMN IF NOT EXISTS name VARCHAR(255) NULL AFTER character_name,
  ADD COLUMN IF NOT EXISTS summary TEXT NULL AFTER name,
  ADD COLUMN IF NOT EXISTS description LONGTEXT NULL AFTER summary;

UPDATE volume_character_profiles
SET name = COALESCE(NULLIF(name, ''), character_name),
    description = COALESCE(NULLIF(description, ''), raw_profile)
WHERE name IS NULL OR name = '' OR description IS NULL OR description = '';
