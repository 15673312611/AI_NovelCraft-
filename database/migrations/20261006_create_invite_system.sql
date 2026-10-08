-- 邀请（返利）功能表结构
-- users 表新增邀请相关列
ALTER TABLE `users`
  ADD COLUMN `invite_code` VARCHAR(16) NULL AFTER `login_type`,
  ADD COLUMN `invited_by` BIGINT NULL AFTER `invite_code`,
  ADD COLUMN `invited_at` DATETIME NULL AFTER `invited_by`;
-- 注意：若列已存在该语句会报错；backend-go / admin-go 启动时会用 ensureColumn 方式幂等补列，
-- 此迁移文件供手工初始化全新数据库使用。

ALTER TABLE `users` ADD UNIQUE KEY `uk_users_invite_code` (`invite_code`);
ALTER TABLE `users` ADD KEY `idx_users_invited_by` (`invited_by`);

-- 邀请关系明细：注册时写入，无论是否发奖
CREATE TABLE IF NOT EXISTS `invite_relations` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `inviter_id` BIGINT NOT NULL COMMENT '邀请人用户ID',
  `invitee_id` BIGINT NOT NULL COMMENT '被邀请人用户ID',
  `invitee_email_hash` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '被邀请人邮箱SHA256，用于脱敏展示',
  `invitee_ip` VARCHAR(64) DEFAULT '' COMMENT '被邀请人注册IP快照',
  `invitee_browser_id` VARCHAR(128) DEFAULT '' COMMENT '被邀请人browser_id快照',
  `invitee_fingerprint` VARCHAR(128) DEFAULT '' COMMENT '被邀请人指纹快照',
  `register_reward_credits` DECIMAL(12,4) NOT NULL DEFAULT 0 COMMENT '注册阶段发放的奖励合计',
  `status` VARCHAR(20) NOT NULL DEFAULT 'ACTIVE' COMMENT 'ACTIVE/BLOCKED',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_invite_relations_invitee` (`invitee_id`),
  KEY `idx_invite_relations_inviter` (`inviter_id`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='邀请关系';

-- 邀请奖励发放流水：幂等依据
CREATE TABLE IF NOT EXISTS `invite_rewards` (
  `id` BIGINT NOT NULL AUTO_INCREMENT,
  `inviter_id` BIGINT NOT NULL COMMENT '邀请人用户ID',
  `invitee_id` BIGINT NOT NULL COMMENT '被邀请人用户ID',
  `reward_type` VARCHAR(20) NOT NULL COMMENT 'REGISTER/RECHARGE_REBATE',
  `credits` DECIMAL(12,4) NOT NULL DEFAULT 0 COMMENT '发给邀请人的字数',
  `invitee_bonus_credits` DECIMAL(12,4) NOT NULL DEFAULT 0 COMMENT '发给被邀请人的加成字数',
  `order_no` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '关联充值订单号（返利时）',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_invite_rewards_order` (`order_no`, `reward_type`, `inviter_id`),
  UNIQUE KEY `uk_invite_rewards_register` (`invitee_id`, `reward_type`),
  KEY `idx_invite_rewards_inviter` (`inviter_id`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='邀请奖励流水';
