ALTER TABLE xxl_job_user ADD COLUMN token VARCHAR(100) NOT NULL DEFAULT '';

CREATE VIEW IF NOT EXISTS xxl_job_logglue AS
SELECT id, job_id, glue_type, glue_source, glue_remark, add_time, update_time
FROM xxl_job_log_glue;

CREATE INDEX IF NOT EXISTS I_trigger_time ON xxl_job_log(trigger_time);
CREATE INDEX IF NOT EXISTS I_handle_code ON xxl_job_log(handle_code);
CREATE INDEX IF NOT EXISTS I_jobgroup ON xxl_job_log(job_group);
CREATE INDEX IF NOT EXISTS I_jobid ON xxl_job_log(job_id);
