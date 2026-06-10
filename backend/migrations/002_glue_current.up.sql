ALTER TABLE xxl_job_info ADD COLUMN glue_source TEXT NOT NULL DEFAULT '';
ALTER TABLE xxl_job_info ADD COLUMN glue_remark VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE xxl_job_info ADD COLUMN glue_updatetime TIMESTAMP NULL;
