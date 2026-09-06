CREATE TABLE IF NOT EXISTS ai_model_call_logs (
  id BIGINT NOT NULL AUTO_INCREMENT,
  task_type VARCHAR(128) DEFAULT NULL,
  scene_key VARCHAR(128) DEFAULT NULL,
  scene_label VARCHAR(128) DEFAULT NULL,
  requested_model VARCHAR(255) NOT NULL,
  attempt_type VARCHAR(32) NOT NULL DEFAULT 'PRIMARY',
  success TINYINT(1) NOT NULL DEFAULT 0,
  error_type VARCHAR(128) DEFAULT NULL,
  error_message VARCHAR(500) DEFAULT NULL,
  duration_ms BIGINT DEFAULT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_ai_model_call_logs_model_time (requested_model, created_at),
  KEY idx_ai_model_call_logs_scene_time (scene_key, created_at),
  KEY idx_ai_model_call_logs_success_time (success, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
