CREATE TABLE IF NOT EXISTS xxl_job_user (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  username VARCHAR(64) NOT NULL UNIQUE,
  password VARCHAR(255) NOT NULL,
  role INTEGER NOT NULL DEFAULT 0,
  permission TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS xxl_job_group (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  app_name VARCHAR(64) NOT NULL,
  title VARCHAR(128) NOT NULL,
  address_type INTEGER NOT NULL DEFAULT 0,
  address_list TEXT NOT NULL DEFAULT '',
  registry_list TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS xxl_job_info (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  job_group INTEGER NOT NULL,
  job_desc VARCHAR(255) NOT NULL,
  author VARCHAR(64) NOT NULL DEFAULT '',
  alarm_email VARCHAR(255) NOT NULL DEFAULT '',
  schedule_type VARCHAR(50) NOT NULL DEFAULT 'CRON',
  schedule_conf VARCHAR(128) NOT NULL DEFAULT '',
  misfire_strategy VARCHAR(50) NOT NULL DEFAULT 'DO_NOTHING',
  executor_route_strategy VARCHAR(50) NOT NULL DEFAULT 'FIRST',
  executor_handler VARCHAR(255) NOT NULL DEFAULT '',
  executor_param VARCHAR(2048) NOT NULL DEFAULT '',
  executor_block_strategy VARCHAR(50) NOT NULL DEFAULT 'SERIAL_EXECUTION',
  executor_timeout INTEGER NOT NULL DEFAULT 0,
  executor_fail_retry_count INTEGER NOT NULL DEFAULT 0,
  glue_type VARCHAR(50) NOT NULL DEFAULT 'BEAN',
  child_jobid VARCHAR(255) NOT NULL DEFAULT '',
  trigger_status INTEGER NOT NULL DEFAULT 0,
  trigger_last_time INTEGER NOT NULL DEFAULT 0,
  trigger_next_time INTEGER NOT NULL DEFAULT 0,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS xxl_job_log (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  job_group INTEGER NOT NULL,
  job_id INTEGER NOT NULL,
  executor_address VARCHAR(255) NOT NULL DEFAULT '',
  executor_handler VARCHAR(255) NOT NULL DEFAULT '',
  executor_param VARCHAR(2048) NOT NULL DEFAULT '',
  trigger_time TIMESTAMP NULL,
  trigger_code INTEGER NOT NULL DEFAULT 0,
  trigger_msg TEXT,
  handle_time TIMESTAMP NULL,
  handle_code INTEGER NOT NULL DEFAULT 0,
  handle_msg TEXT
);
CREATE TABLE IF NOT EXISTS xxl_job_log_report (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  trigger_day TIMESTAMP NOT NULL,
  running_count INTEGER NOT NULL DEFAULT 0,
  suc_count INTEGER NOT NULL DEFAULT 0,
  fail_count INTEGER NOT NULL DEFAULT 0,
  update_time TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS xxl_job_registry (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  registry_group VARCHAR(50) NOT NULL,
  registry_key VARCHAR(255) NOT NULL,
  registry_value VARCHAR(255) NOT NULL,
  update_time TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  UNIQUE(registry_group, registry_key, registry_value)
);
CREATE TABLE IF NOT EXISTS xxl_job_lock (
  lock_name VARCHAR(50) PRIMARY KEY
);
INSERT INTO xxl_job_lock(lock_name) VALUES ('schedule_lock') ON CONFLICT(lock_name) DO NOTHING;
CREATE TABLE IF NOT EXISTS xxl_job_log_glue (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  job_id INTEGER NOT NULL,
  glue_type VARCHAR(50) NOT NULL,
  glue_source TEXT,
  glue_remark VARCHAR(128) NOT NULL,
  add_time TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  update_time TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS job_system_config (
  config_key VARCHAR(128) PRIMARY KEY,
  config_value TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS audit_log (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  actor VARCHAR(64) NOT NULL,
  action VARCHAR(128) NOT NULL,
  target VARCHAR(128) NOT NULL,
  detail TEXT,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS alert_history (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  channel VARCHAR(32) NOT NULL,
  target VARCHAR(255) NOT NULL DEFAULT '',
  job_id INTEGER NOT NULL,
  job_desc VARCHAR(255) NOT NULL DEFAULT '',
  log_id INTEGER NOT NULL DEFAULT 0,
  executor_address VARCHAR(255) NOT NULL DEFAULT '',
  handle_code INTEGER NOT NULL DEFAULT 0,
  handle_msg TEXT NOT NULL DEFAULT '',
  status VARCHAR(32) NOT NULL DEFAULT 'sent',
  response_body TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_xxl_job_info_group ON xxl_job_info(job_group);
CREATE INDEX IF NOT EXISTS idx_xxl_job_log_job ON xxl_job_log(job_id, trigger_time);
CREATE INDEX IF NOT EXISTS idx_xxl_job_log_report_day ON xxl_job_log_report(trigger_day);
CREATE UNIQUE INDEX IF NOT EXISTS idx_xxl_job_log_report_day_unique ON xxl_job_log_report(trigger_day);
CREATE INDEX IF NOT EXISTS idx_xxl_job_registry_key ON xxl_job_registry(registry_key, update_time);
CREATE INDEX IF NOT EXISTS idx_xxl_job_log_glue_job ON xxl_job_log_glue(job_id, update_time);
CREATE INDEX IF NOT EXISTS idx_audit_log_actor_time ON audit_log(actor, created_at);
CREATE INDEX IF NOT EXISTS idx_alert_history_job_time ON alert_history(job_id, created_at);
