ALTER TABLE xxl_job_log ADD COLUMN executor_sharding_param VARCHAR(20) NOT NULL DEFAULT '';
ALTER TABLE xxl_job_log ADD COLUMN executor_fail_retry_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE xxl_job_log ADD COLUMN alarm_status INTEGER NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS idx_xxl_job_log_alarm ON xxl_job_log(alarm_status, id);
