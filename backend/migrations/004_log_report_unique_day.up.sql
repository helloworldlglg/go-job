DELETE FROM xxl_job_log_report
WHERE id NOT IN (
  SELECT id FROM (
    SELECT MIN(id) AS id
    FROM xxl_job_log_report
    GROUP BY trigger_day
  ) keep_rows
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_xxl_job_log_report_day_unique ON xxl_job_log_report(trigger_day);
