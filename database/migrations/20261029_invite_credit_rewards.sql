-- Existing installations: back up first and run while application writes are stopped.
-- Application startup performs the same schema changes idempotently.
ALTER TABLE invite_rewards
  ADD UNIQUE KEY uk_invite_rewards_event (invitee_id, reward_type, order_no),
  DROP INDEX uk_invite_rewards_order,
  DROP INDEX uk_invite_rewards_register,
  ADD COLUMN reward_asset VARCHAR(16) NOT NULL DEFAULT 'CREDITS',
  ADD COLUMN cash_amount DECIMAL(14,2) NOT NULL DEFAULT 0,
  ADD COLUMN basis_credits DECIMAL(12,4) NOT NULL DEFAULT 0,
  ADD COLUMN reward_percent DECIMAL(7,4) NOT NULL DEFAULT 0;

-- Preserve explicitly configured values (including false and 0).
INSERT IGNORE INTO system_ai_config (config_key, config_value) VALUES
  ('invite_enabled', 'true'),
  ('invite_reward_mode', 'BOTH'),
  ('invite_register_inviter_credits', '100000'),
  ('invite_register_invitee_credits', '0'),
  ('invite_recharge_rebate_percent', '10'),
  ('invite_recharge_invitee_bonus_percent', '0'),
  ('invite_block_same_ip', 'true'),
  ('invite_block_same_device', 'true'),
  ('invite_require_invitee_verified', 'true'),
  ('invite_max_bind_per_ip_per_day', '2');
