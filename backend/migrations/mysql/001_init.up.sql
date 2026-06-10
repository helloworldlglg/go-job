CREATE TABLE IF NOT EXISTS xxl_job_user (
  id BIGINT NOT NULL AUTO_INCREMENT,
  username VARCHAR(64) NOT NULL,
  password VARCHAR(255) NOT NULL,
  token VARCHAR(100) NOT NULL DEFAULT '',
  role INT NOT NULL DEFAULT 0,
  permission TEXT NOT NULL,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY i_username (username)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS xxl_job_group (
  id BIGINT NOT NULL AUTO_INCREMENT,
  app_name VARCHAR(64) NOT NULL,
  title VARCHAR(128) NOT NULL,
  address_type INT NOT NULL DEFAULT 0,
  address_list TEXT NOT NULL,
  registry_list TEXT NOT NULL,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS xxl_job_info (
  id BIGINT NOT NULL AUTO_INCREMENT,
  job_group BIGINT NOT NULL,
  job_desc VARCHAR(255) NOT NULL,
  author VARCHAR(64) NOT NULL DEFAULT '',
  alarm_email VARCHAR(255) NOT NULL DEFAULT '',
  schedule_type VARCHAR(50) NOT NULL DEFAULT 'CRON',
  schedule_conf VARCHAR(128) NOT NULL DEFAULT '',
  misfire_strategy VARCHAR(50) NOT NULL DEFAULT 'DO_NOTHING',
  executor_route_strategy VARCHAR(50) NOT NULL DEFAULT 'FIRST',
  executor_handler VARCHAR(255) NOT NULL DEFAULT '',
  executor_param TEXT NOT NULL,
  executor_block_strategy VARCHAR(50) NOT NULL DEFAULT 'SERIAL_EXECUTION',
  executor_timeout INT NOT NULL DEFAULT 0,
  executor_fail_retry_count INT NOT NULL DEFAULT 0,
  glue_type VARCHAR(50) NOT NULL DEFAULT 'BEAN',
  glue_source MEDIUMTEXT NOT NULL,
  glue_remark VARCHAR(128) NOT NULL DEFAULT '',
  glue_updatetime TIMESTAMP NULL,
  child_jobid VARCHAR(255) NOT NULL DEFAULT '',
  trigger_status INT NOT NULL DEFAULT 0,
  trigger_last_time BIGINT NOT NULL DEFAULT 0,
  trigger_next_time BIGINT NOT NULL DEFAULT 0,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_xxl_job_info_group (job_group)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS xxl_job_log (
  id BIGINT NOT NULL AUTO_INCREMENT,
  job_group BIGINT NOT NULL,
  job_id BIGINT NOT NULL,
  executor_address VARCHAR(255) NOT NULL DEFAULT '',
  executor_handler VARCHAR(255) NOT NULL DEFAULT '',
  executor_param TEXT NOT NULL,
  executor_sharding_param VARCHAR(20) NOT NULL DEFAULT '',
  executor_fail_retry_count INT NOT NULL DEFAULT 0,
  trigger_time TIMESTAMP NULL,
  trigger_code INT NOT NULL DEFAULT 0,
  trigger_msg TEXT,
  handle_time TIMESTAMP NULL,
  handle_code INT NOT NULL DEFAULT 0,
  handle_msg TEXT,
  alarm_status INT NOT NULL DEFAULT 0,
  PRIMARY KEY (id),
  KEY I_trigger_time (trigger_time),
  KEY I_handle_code (handle_code),
  KEY I_jobgroup (job_group),
  KEY I_jobid (job_id),
  KEY idx_xxl_job_log_job (job_id, trigger_time),
  KEY idx_xxl_job_log_alarm (alarm_status, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS xxl_job_log_report (
  id BIGINT NOT NULL AUTO_INCREMENT,
  trigger_day TIMESTAMP NOT NULL,
  running_count INT NOT NULL DEFAULT 0,
  suc_count INT NOT NULL DEFAULT 0,
  fail_count INT NOT NULL DEFAULT 0,
  update_time TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY idx_xxl_job_log_report_day_unique (trigger_day)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS xxl_job_registry (
  id BIGINT NOT NULL AUTO_INCREMENT,
  registry_group VARCHAR(50) NOT NULL,
  registry_key VARCHAR(255) NOT NULL,
  registry_value VARCHAR(255) NOT NULL,
  update_time TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY i_g_k_v (registry_group, registry_key, registry_value),
  KEY idx_xxl_job_registry_key (registry_key, update_time)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS xxl_job_lock (
  lock_name VARCHAR(50) NOT NULL,
  PRIMARY KEY (lock_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT IGNORE INTO xxl_job_lock(lock_name) VALUES ('schedule_lock');

CREATE TABLE IF NOT EXISTS xxl_job_log_glue (
  id BIGINT NOT NULL AUTO_INCREMENT,
  job_id BIGINT NOT NULL,
  glue_type VARCHAR(50) NOT NULL,
  glue_source MEDIUMTEXT,
  glue_remark VARCHAR(128) NOT NULL,
  add_time TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  update_time TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_xxl_job_log_glue_job (job_id, update_time)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE OR REPLACE VIEW xxl_job_logglue AS
SELECT id, job_id, glue_type, glue_source, glue_remark, add_time, update_time
FROM xxl_job_log_glue;

CREATE TABLE IF NOT EXISTS job_system_config (
  config_key VARCHAR(128) NOT NULL,
  config_value TEXT NOT NULL,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (config_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS audit_log (
  id BIGINT NOT NULL AUTO_INCREMENT,
  actor VARCHAR(64) NOT NULL,
  action VARCHAR(128) NOT NULL,
  target VARCHAR(128) NOT NULL,
  detail TEXT,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_audit_log_actor_time (actor, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS alert_history (
  id BIGINT NOT NULL AUTO_INCREMENT,
  channel VARCHAR(32) NOT NULL,
  target VARCHAR(255) NOT NULL DEFAULT '',
  job_id BIGINT NOT NULL,
  job_desc VARCHAR(255) NOT NULL DEFAULT '',
  log_id BIGINT NOT NULL DEFAULT 0,
  executor_address VARCHAR(255) NOT NULL DEFAULT '',
  handle_code INT NOT NULL DEFAULT 0,
  handle_msg TEXT NOT NULL,
  status VARCHAR(32) NOT NULL DEFAULT 'sent',
  response_body TEXT NOT NULL,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_alert_history_job_time (job_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
