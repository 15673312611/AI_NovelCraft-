ALTER TABLE `credit_redeem_codes`
  ADD COLUMN IF NOT EXISTS `used_count` INT NOT NULL DEFAULT 0 COMMENT 'Global usage count' AFTER `used_at`,
  ADD COLUMN IF NOT EXISTS `max_total_uses` INT DEFAULT NULL COMMENT 'Global usage limit, NULL means unlimited' AFTER `used_count`,
  ADD COLUMN IF NOT EXISTS `max_uses_per_user` INT NOT NULL DEFAULT 1 COMMENT 'Per-user usage limit' AFTER `max_total_uses`;

CREATE TABLE IF NOT EXISTS `credit_redeem_code_usages` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `redeem_code_id` BIGINT NOT NULL COMMENT 'Redeem code id',
  `user_id` BIGINT NOT NULL COMMENT 'Redeem user id',
  `code` VARCHAR(64) NOT NULL COMMENT 'Redeem code snapshot',
  `credits` DECIMAL(12,4) NOT NULL DEFAULT 0 COMMENT 'Granted credits',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_credit_redeem_code_usages_code_id` (`redeem_code_id`),
  KEY `idx_credit_redeem_code_usages_user_id` (`user_id`),
  KEY `idx_credit_redeem_code_usages_code` (`code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='Redeem code usages';

UPDATE `credit_redeem_codes`
SET `used_count` = 1
WHERE `used_count` = 0 AND `used_by` IS NOT NULL;

UPDATE `credit_redeem_codes`
SET `max_total_uses` = 1
WHERE `max_total_uses` IS NULL AND `status` = 'USED';

UPDATE `credit_redeem_codes`
SET `max_uses_per_user` = 1
WHERE `max_uses_per_user` IS NULL OR `max_uses_per_user` <= 0;

INSERT INTO `credit_redeem_code_usages` (`redeem_code_id`, `user_id`, `code`, `credits`, `created_at`)
SELECT crc.`id`, crc.`used_by`, crc.`code`, crc.`credits`, COALESCE(crc.`used_at`, crc.`updated_at`, crc.`created_at`)
FROM `credit_redeem_codes` crc
WHERE crc.`used_by` IS NOT NULL
  AND NOT EXISTS (
    SELECT 1
    FROM `credit_redeem_code_usages` u
    WHERE u.`redeem_code_id` = crc.`id`
      AND u.`user_id` = crc.`used_by`
  );
