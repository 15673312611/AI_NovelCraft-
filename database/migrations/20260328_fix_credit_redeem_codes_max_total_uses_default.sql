ALTER TABLE `credit_redeem_codes`
  MODIFY COLUMN `max_total_uses` INT DEFAULT NULL COMMENT 'Global usage limit, NULL means unlimited' AFTER `used_count`;
