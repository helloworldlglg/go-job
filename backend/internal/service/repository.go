package service

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/mattn/go-sqlite3"
	"golang.org/x/crypto/bcrypt"

	"github.com/qingfang/go-job/backend/internal/model"
)

type Repository struct {
	db          *sqlx.DB
	registryTTL time.Duration
}

var ErrDeleteCurrentUser = errors.New("cannot delete current user")
var ErrDeleteGroupWithJobs = errors.New("cannot delete group with jobs")
var ErrDeleteJobReferencedByChild = errors.New("cannot delete job referenced by child relation")
var ErrSchedulerLockBusy = errors.New("scheduler lock busy")

func NewRepository(db *sqlx.DB) *Repository {
	return &Repository{db: db, registryTTL: 90 * time.Second}
}

func (r *Repository) SetRegistryTTL(ttl time.Duration) {
	if ttl <= 0 {
		ttl = 90 * time.Second
	}
	r.registryTTL = ttl
}

func (r *Repository) SeedAdmin(username, password string) error {
	var count int
	if err := r.db.Get(&count, `SELECT COUNT(*) FROM xxl_job_user WHERE username = ?`, username); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(`INSERT INTO xxl_job_user(username, password, role, permission) VALUES (?, ?, ?, ?)`, username, string(hash), 1, "")
	return err
}

func (r *Repository) FindUser(username string) (*model.User, error) {
	var user model.User
	if err := r.db.Get(&user, `SELECT * FROM xxl_job_user WHERE username = ?`, username); err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *Repository) GetUser(id int64) (*model.User, error) {
	var user model.User
	if err := r.db.Get(&user, `SELECT * FROM xxl_job_user WHERE id = ?`, id); err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *Repository) ListUsers() ([]model.User, error) {
	rows := make([]model.User, 0)
	err := r.db.Select(&rows, `SELECT * FROM xxl_job_user ORDER BY id DESC`)
	return rows, err
}

func (r *Repository) SaveUser(user *model.User, password string) error {
	if user.ID == 0 {
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		result, err := r.db.Exec(`INSERT INTO xxl_job_user(username, password, role, permission) VALUES (?, ?, ?, ?)`, user.Username, string(hash), user.Role, user.Permission)
		if err != nil {
			return err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		user.ID = id
		return nil
	}
	result, err := r.db.Exec(`UPDATE xxl_job_user SET role=?, permission=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, user.Role, user.Permission, user.ID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteUser(id int64, currentUsername string) error {
	var username string
	if err := r.db.Get(&username, `SELECT username FROM xxl_job_user WHERE id = ?`, id); err != nil {
		return err
	}
	if username == currentUsername {
		return ErrDeleteCurrentUser
	}
	_, err := r.db.Exec(`DELETE FROM xxl_job_user WHERE id = ?`, id)
	return err
}

func (r *Repository) ChangePassword(username, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(`UPDATE xxl_job_user SET password=?, updated_at=CURRENT_TIMESTAMP WHERE username=?`, string(hash), username)
	return err
}

func (r *Repository) ListSystemConfigs() ([]model.SystemConfig, error) {
	rows := make([]model.SystemConfig, 0)
	err := r.db.Select(&rows, `SELECT config_key, config_value, created_at, updated_at FROM job_system_config ORDER BY config_key ASC`)
	return rows, err
}

func (r *Repository) UpsertSystemConfig(key, value string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}
	_, err := r.db.Exec(`INSERT INTO job_system_config(config_key, config_value) VALUES (?, ?)
		ON CONFLICT(config_key) DO UPDATE SET config_value=excluded.config_value, updated_at=CURRENT_TIMESTAMP`, key, value)
	return err
}

func (r *Repository) ListGroups() ([]model.JobGroup, error) {
	rows := make([]model.JobGroup, 0)
	if err := r.db.Select(&rows, `SELECT * FROM xxl_job_group ORDER BY id DESC`); err != nil {
		return nil, err
	}
	registryByApp, err := r.activeRegistryByApp(time.Now().Add(-r.registryTTL))
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if registryList := registryByApp[rows[i].AppName]; registryList != "" {
			rows[i].RegistryList = registryList
		}
	}
	return rows, nil
}

func (r *Repository) UpsertGroup(group *model.JobGroup) error {
	if group.ID == 0 {
		result, err := r.db.Exec(`INSERT INTO xxl_job_group(app_name, title, address_type, address_list, registry_list) VALUES (?, ?, ?, ?, ?)`, group.AppName, group.Title, group.AddressType, group.AddressList, group.RegistryList)
		if err != nil {
			return err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		group.ID = id
		return err
	}
	result, err := r.db.Exec(`UPDATE xxl_job_group SET app_name=?, title=?, address_type=?, address_list=?, registry_list=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, group.AppName, group.Title, group.AddressType, group.AddressList, group.RegistryList, group.ID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) DeleteGroup(id int64) error {
	var count int
	if err := r.db.Get(&count, `SELECT COUNT(*) FROM xxl_job_info WHERE job_group = ?`, id); err != nil {
		return err
	}
	if count > 0 {
		return ErrDeleteGroupWithJobs
	}
	result, err := r.db.Exec(`DELETE FROM xxl_job_group WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) RegisterExecutor(appName, address string) error {
	appName = strings.TrimSpace(appName)
	address = strings.TrimSpace(address)
	if appName == "" || address == "" {
		return nil
	}
	_, err := r.db.Exec(`INSERT INTO xxl_job_registry(registry_group, registry_key, registry_value, update_time) VALUES ('EXECUTOR', ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(registry_group, registry_key, registry_value) DO UPDATE SET update_time=CURRENT_TIMESTAMP`, appName, address)
	if isSQLiteBusy(err) {
		return nil
	}
	return err
}

func (r *Repository) PruneExpiredRegistries(cutoff time.Time) error {
	_, err := r.db.Exec(`DELETE FROM xxl_job_registry WHERE update_time < ?`, cutoff.Format("2006-01-02 15:04:05"))
	if isSQLiteBusy(err) {
		return nil
	}
	return err
}

func (r *Repository) activeRegistryByApp(cutoff time.Time) (map[string]string, error) {
	var rows []model.RegistryEntry
	if err := r.db.Select(&rows, `SELECT * FROM xxl_job_registry WHERE registry_group='EXECUTOR' ORDER BY registry_key, registry_value`); err != nil {
		return nil, err
	}
	grouped := map[string][]string{}
	for _, row := range rows {
		if row.UpdateTime.Before(cutoff) {
			continue
		}
		grouped[row.RegistryKey] = append(grouped[row.RegistryKey], row.RegistryValue)
	}
	result := map[string]string{}
	for appName, addresses := range grouped {
		result[appName] = strings.Join(addresses, ",")
	}
	return result, nil
}

func (r *Repository) ListJobs() ([]model.JobInfo, error) {
	rows := make([]model.JobInfo, 0)
	err := r.db.Select(&rows, `SELECT * FROM xxl_job_info ORDER BY id DESC`)
	return rows, err
}

func (r *Repository) ListDueJobs(nowMillis int64, limit int) ([]model.JobInfo, error) {
	var rows []model.JobInfo
	err := r.db.Select(&rows, `SELECT * FROM xxl_job_info WHERE trigger_status=1 AND (trigger_next_time=0 OR trigger_next_time<=?) ORDER BY id ASC LIMIT ?`, nowMillis, limit)
	return rows, err
}

func (r *Repository) AcquireSchedulerLock(name string) (func() error, error) {
	tx, err := r.db.Beginx()
	if err != nil {
		return nil, err
	}
	result, err := tx.Exec(`INSERT INTO xxl_job_lock(lock_name) VALUES (?) ON CONFLICT(lock_name) DO NOTHING`, name)
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	if affected == 0 {
		_ = tx.Rollback()
		return nil, ErrSchedulerLockBusy
	}
	return func() error {
		if _, err := tx.Exec(`DELETE FROM xxl_job_lock WHERE lock_name = ?`, name); err != nil {
			_ = tx.Rollback()
			return err
		}
		return tx.Commit()
	}, nil
}

func (r *Repository) GetJob(id int64) (*model.JobInfo, error) {
	var row model.JobInfo
	if err := r.db.Get(&row, `SELECT * FROM xxl_job_info WHERE id = ?`, id); err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *Repository) GetGroup(id int64) (*model.JobGroup, error) {
	var row model.JobGroup
	if err := r.db.Get(&row, `SELECT * FROM xxl_job_group WHERE id = ?`, id); err != nil {
		return nil, err
	}
	registryByApp, err := r.activeRegistryByApp(time.Now().Add(-r.registryTTL))
	if err != nil {
		return nil, err
	}
	if registryList := registryByApp[row.AppName]; registryList != "" {
		row.RegistryList = registryList
	}
	return &row, nil
}

func (r *Repository) SaveJob(job *model.JobInfo) error {
	if job.ID == 0 {
		result, err := r.db.Exec(`INSERT INTO xxl_job_info(job_group, job_desc, author, alarm_email, schedule_type, schedule_conf, misfire_strategy, executor_route_strategy, executor_handler, executor_param, executor_block_strategy, executor_timeout, executor_fail_retry_count, glue_type, child_jobid)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			job.JobGroup, job.JobDesc, job.Author, job.AlarmEmail, job.ScheduleType, job.ScheduleConf, job.MisfireStrategy, job.ExecutorRouteStrategy, job.ExecutorHandler, job.ExecutorParam, job.ExecutorBlockStrategy, job.ExecutorTimeout, job.ExecutorFailRetryCount, job.GlueType, job.ChildJobID)
		if err != nil {
			return err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		job.ID = id
		return nil
	}
	result, err := r.db.Exec(`UPDATE xxl_job_info SET job_group=?, job_desc=?, author=?, alarm_email=?, schedule_type=?, schedule_conf=?, misfire_strategy=?, executor_route_strategy=?, executor_handler=?, executor_param=?, executor_block_strategy=?, executor_timeout=?, executor_fail_retry_count=?, glue_type=?, child_jobid=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`,
		job.JobGroup, job.JobDesc, job.Author, job.AlarmEmail, job.ScheduleType, job.ScheduleConf, job.MisfireStrategy, job.ExecutorRouteStrategy, job.ExecutorHandler, job.ExecutorParam, job.ExecutorBlockStrategy, job.ExecutorTimeout, job.ExecutorFailRetryCount, job.GlueType, job.ChildJobID, job.ID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) SaveGlue(glue model.JobGlue) error {
	_, err := r.db.Exec(`INSERT INTO xxl_job_log_glue(job_id, glue_type, glue_source, glue_remark)
		VALUES (?, ?, ?, ?)`, glue.JobID, glue.GlueType, glue.GlueSource, glue.GlueRemark)
	return err
}

func (r *Repository) LatestGlue(jobID int64) (*model.JobGlue, error) {
	var row model.JobGlue
	err := r.db.Get(&row, `SELECT id, job_id, glue_type, COALESCE(glue_source, '') AS glue_source, glue_remark, add_time, update_time
		FROM xxl_job_log_glue WHERE job_id = ? ORDER BY update_time DESC, id DESC LIMIT 1`, jobID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *Repository) ListGlue(jobID int64) ([]model.JobGlue, error) {
	rows := make([]model.JobGlue, 0)
	err := r.db.Select(&rows, `SELECT id, job_id, glue_type, COALESCE(glue_source, '') AS glue_source, glue_remark, add_time, update_time
		FROM xxl_job_log_glue WHERE job_id = ? ORDER BY update_time DESC, id DESC LIMIT 20`, jobID)
	return rows, err
}

func (r *Repository) DeleteJob(id int64) error {
	var rows []string
	if err := r.db.Select(&rows, `SELECT child_jobid FROM xxl_job_info WHERE child_jobid IS NOT NULL AND TRIM(child_jobid) <> ''`); err != nil {
		return err
	}
	for _, row := range rows {
		for _, childID := range strings.Split(row, ",") {
			if parsed, err := strconv.ParseInt(strings.TrimSpace(childID), 10, 64); err == nil && parsed == id {
				return ErrDeleteJobReferencedByChild
			}
		}
	}
	result, err := r.db.Exec(`DELETE FROM xxl_job_info WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) SetJobTriggerStatus(id int64, status int) error {
	_, err := r.db.Exec(`UPDATE xxl_job_info SET trigger_status=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, status, id)
	return err
}

func (r *Repository) UpdateJobTriggerTime(id int64, lastTime int64, nextTime int64) error {
	_, err := r.db.Exec(`UPDATE xxl_job_info SET trigger_last_time=?, trigger_next_time=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, lastTime, nextTime, id)
	return err
}

func (r *Repository) CreateTriggerLog(id int64) (*model.JobInfo, *model.JobLog, error) {
	var job model.JobInfo
	if err := r.db.Get(&job, `SELECT * FROM xxl_job_info WHERE id = ?`, id); err != nil {
		return nil, nil, err
	}
	addresses, err := r.ExecutorAddresses(job.JobGroup)
	if err != nil {
		return nil, nil, err
	}
	address := ""
	if len(addresses) > 0 {
		address = addresses[0]
	}
	logRow, err := r.CreateTriggerLogWithAddress(job, address, "手动触发已创建")
	if err != nil {
		return nil, nil, err
	}
	return &job, logRow, nil
}

func (r *Repository) CreateTriggerLogWithAddress(job model.JobInfo, address string, triggerMsg string) (*model.JobLog, error) {
	result, err := r.db.Exec(`INSERT INTO xxl_job_log(job_group, job_id, executor_address, executor_handler, executor_param, trigger_time, trigger_code, trigger_msg)
		VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP, 200, ?)`, job.JobGroup, job.ID, address, job.ExecutorHandler, job.ExecutorParam, triggerMsg)
	if err != nil {
		return nil, err
	}
	logID, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}
	logRow, err := r.GetLog(logID)
	if err != nil {
		return nil, err
	}
	if logRow.TriggerTime != nil {
		if err := r.adjustReportCounts(*logRow.TriggerTime, 1, 0, 0); err != nil {
			return nil, err
		}
	}
	return logRow, nil
}

func (r *Repository) UpdateLogHandle(logID int64, code int, msg string) error {
	before, err := r.GetLog(logID)
	if err != nil {
		return err
	}
	if _, err := r.db.Exec(`UPDATE xxl_job_log SET handle_time=CURRENT_TIMESTAMP, handle_code=?, handle_msg=? WHERE id=?`, code, msg, logID); err != nil {
		return err
	}
	if before.TriggerTime == nil {
		return nil
	}
	runningDelta, successDelta, failDelta := reportDeltas(before.HandleCode, code)
	if runningDelta == 0 && successDelta == 0 && failDelta == 0 {
		return nil
	}
	return r.adjustReportCounts(*before.TriggerTime, runningDelta, successDelta, failDelta)
}

func reportDeltas(previousCode int, nextCode int) (int, int, int) {
	previousBucket := reportBucket(previousCode)
	nextBucket := reportBucket(nextCode)
	if previousBucket == nextBucket {
		return 0, 0, 0
	}
	runningDelta, successDelta, failDelta := 0, 0, 0
	switch previousBucket {
	case "running":
		runningDelta--
	case "success":
		successDelta--
	case "fail":
		failDelta--
	}
	switch nextBucket {
	case "running":
		runningDelta++
	case "success":
		successDelta++
	case "fail":
		failDelta++
	}
	return runningDelta, successDelta, failDelta
}

func reportBucket(code int) string {
	if code == 0 {
		return "running"
	}
	if code == 200 {
		return "success"
	}
	return "fail"
}

func (r *Repository) adjustReportCounts(triggerTime time.Time, runningDelta int, successDelta int, failDelta int) error {
	day := time.Date(triggerTime.Year(), triggerTime.Month(), triggerTime.Day(), 0, 0, 0, 0, triggerTime.Location())
	result, err := r.db.Exec(`UPDATE xxl_job_log_report
		SET running_count=running_count+?, suc_count=suc_count+?, fail_count=fail_count+?, update_time=CURRENT_TIMESTAMP
		WHERE trigger_day=?`, runningDelta, successDelta, failDelta, day)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}
	_, err = r.db.Exec(`INSERT INTO xxl_job_log_report(trigger_day, running_count, suc_count, fail_count)
		VALUES (?, ?, ?, ?)`, day, runningDelta, successDelta, failDelta)
	return err
}

func (r *Repository) ExecutorAddresses(groupID int64) ([]string, error) {
	group, err := r.GetGroup(groupID)
	if err != nil {
		return nil, err
	}
	if group.AddressType == 1 {
		if addresses := splitAddressesKeepDuplicates(group.AddressList); len(addresses) > 0 {
			return addresses, nil
		}
	}
	if addresses := splitAddresses(group.AddressList); len(addresses) > 0 && strings.TrimSpace(group.RegistryList) == "" {
		return addresses, nil
	}
	if addresses := splitAddresses(group.RegistryList); len(addresses) > 0 {
		return addresses, nil
	}
	var rows []string
	err = r.db.Select(&rows, `SELECT registry_value FROM xxl_job_registry WHERE registry_group='EXECUTOR' AND registry_key=? AND update_time>=? ORDER BY update_time DESC`, group.AppName, time.Now().Add(-r.registryTTL).Format("2006-01-02 15:04:05"))
	if err != nil {
		return nil, err
	}
	return uniqueAddresses(rows), nil
}

func (r *Repository) AddressUsageStats(groupID, jobID int64, addresses []string) (map[string]int64, map[string]time.Time, error) {
	counts := make(map[string]int64, len(addresses))
	lastUsed := make(map[string]time.Time, len(addresses))
	if len(addresses) == 0 {
		return counts, lastUsed, nil
	}
	query, args, err := sqlx.In(`SELECT executor_address, COUNT(*) AS used_count, MAX(trigger_time) AS last_trigger_time
		FROM xxl_job_log
		WHERE job_group = ? AND job_id = ? AND executor_address IN (?)
		GROUP BY executor_address`, groupID, jobID, addresses)
	if err != nil {
		return nil, nil, err
	}
	query = r.db.Rebind(query)
	var rows []struct {
		ExecutorAddress string       `db:"executor_address"`
		UsedCount       int64        `db:"used_count"`
		LastTriggerTime sql.NullTime `db:"last_trigger_time"`
	}
	if err := r.db.Select(&rows, query, args...); err != nil {
		return nil, nil, err
	}
	for _, address := range addresses {
		counts[address] = 0
	}
	for _, row := range rows {
		counts[row.ExecutorAddress] = row.UsedCount
		if row.LastTriggerTime.Valid {
			lastUsed[row.ExecutorAddress] = row.LastTriggerTime.Time
		}
	}
	return counts, lastUsed, nil
}

func splitAddresses(addresses string) []string {
	return uniqueAddresses(splitAddressesKeepDuplicates(addresses))
}

func splitAddressesKeepDuplicates(addresses string) []string {
	parts := strings.FieldsFunc(addresses, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == ';'
	})
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if address := strings.TrimSpace(part); address != "" {
			result = append(result, address)
		}
	}
	return result
}

func uniqueAddresses(parts []string) []string {
	result := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, part := range parts {
		if address := strings.TrimSpace(part); address != "" {
			if seen[address] {
				continue
			}
			seen[address] = true
			result = append(result, address)
		}
	}
	return result
}

func (r *Repository) ListLogs() ([]model.JobLog, error) {
	rows := make([]model.JobLog, 0)
	err := r.db.Select(&rows, `SELECT id, job_group, job_id, executor_address, executor_handler, executor_param, trigger_time, trigger_code, COALESCE(trigger_msg, '') AS trigger_msg, handle_time, handle_code, COALESCE(handle_msg, '') AS handle_msg FROM xxl_job_log ORDER BY id DESC LIMIT 200`)
	return rows, err
}

func (r *Repository) GetLog(id int64) (*model.JobLog, error) {
	var row model.JobLog
	if err := r.db.Get(&row, `SELECT id, job_group, job_id, executor_address, executor_handler, executor_param, trigger_time, trigger_code, COALESCE(trigger_msg, '') AS trigger_msg, handle_time, handle_code, COALESCE(handle_msg, '') AS handle_msg FROM xxl_job_log WHERE id = ?`, id); err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *Repository) ClearLogs(jobGroup int64, jobID int64, clearType int) (int64, error) {
	query := `SELECT id, job_group, job_id, executor_address, executor_handler, executor_param, trigger_time, trigger_code, COALESCE(trigger_msg, '') AS trigger_msg, handle_time, handle_code, COALESCE(handle_msg, '') AS handle_msg FROM xxl_job_log`
	conditions, args := logFilterConditions(jobGroup, jobID)
	switch clearType {
	case 1, 2, 3, 4:
		cutoff := time.Now()
		switch clearType {
		case 1:
			cutoff = cutoff.AddDate(0, -1, 0)
		case 2:
			cutoff = cutoff.AddDate(0, -3, 0)
		case 3:
			cutoff = cutoff.AddDate(0, -6, 0)
		case 4:
			cutoff = cutoff.AddDate(-1, 0, 0)
		}
		conditions = append(conditions, "trigger_time < ?")
		args = append(args, cutoff.Format("2006-01-02 15:04:05"))
	case 5, 6, 7, 8:
		keep := map[int]int{5: 1000, 6: 10000, 7: 30000, 8: 100000}[clearType]
		subConditions, subArgs := logFilterConditions(jobGroup, jobID)
		subQuery := `SELECT id FROM xxl_job_log`
		if len(subConditions) > 0 {
			subQuery += " WHERE " + strings.Join(subConditions, " AND ")
		}
		subQuery += ` ORDER BY id DESC LIMIT ?`
		conditions = append(conditions, "id NOT IN ("+subQuery+")")
		args = append(args, subArgs...)
		args = append(args, keep)
	case 9:
	default:
		return 0, sql.ErrNoRows
	}
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	var logs []model.JobLog
	if err := r.db.Select(&logs, query, args...); err != nil {
		return 0, err
	}
	if len(logs) == 0 {
		return 0, nil
	}
	ids := make([]int64, 0, len(logs))
	for _, logRow := range logs {
		ids = append(ids, logRow.ID)
		if logRow.TriggerTime == nil {
			continue
		}
		runningDelta, successDelta, failDelta := reportRemovalDeltas(logRow.HandleCode)
		if err := r.adjustReportCounts(*logRow.TriggerTime, runningDelta, successDelta, failDelta); err != nil {
			return 0, err
		}
	}
	deleteQuery, deleteArgs, err := sqlx.In(`DELETE FROM xxl_job_log WHERE id IN (?)`, ids)
	if err != nil {
		return 0, err
	}
	result, err := r.db.Exec(r.db.Rebind(deleteQuery), deleteArgs...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func reportRemovalDeltas(code int) (int, int, int) {
	switch reportBucket(code) {
	case "running":
		return -1, 0, 0
	case "success":
		return 0, -1, 0
	case "fail":
		return 0, 0, -1
	default:
		return 0, 0, 0
	}
}

func logFilterConditions(jobGroup int64, jobID int64) ([]string, []interface{}) {
	conditions := []string{}
	args := []interface{}{}
	if jobGroup > 0 {
		conditions = append(conditions, "job_group = ?")
		args = append(args, jobGroup)
	}
	if jobID > 0 {
		conditions = append(conditions, "job_id = ?")
		args = append(args, jobID)
	}
	return conditions, args
}

func (r *Repository) ListReports() ([]model.LogReport, error) {
	rows := make([]model.LogReport, 0)
	err := r.db.Select(&rows, `SELECT * FROM xxl_job_log_report ORDER BY trigger_day DESC LIMIT 30`)
	return rows, err
}

func (r *Repository) ReportOverview() (*model.LogReportOverview, error) {
	rows, err := r.ListReports()
	if err != nil {
		return nil, err
	}
	overview := &model.LogReportOverview{
		Items: rows,
		Summary: model.LogReportSummary{
			ReportDayCount: len(rows),
		},
	}
	for _, row := range rows {
		overview.Summary.RunningCount += row.RunningCount
		overview.Summary.SucCount += row.SucCount
		overview.Summary.FailCount += row.FailCount
	}
	overview.Summary.TotalCount = overview.Summary.RunningCount + overview.Summary.SucCount + overview.Summary.FailCount
	if len(rows) > 0 {
		latest := rows[0]
		earliest := rows[len(rows)-1]
		overview.Latest = &latest
		overview.Range.LatestTriggerDay = &latest.TriggerDay
		overview.Range.EarliestTriggerDay = &earliest.TriggerDay
	}
	return overview, nil
}

func (r *Repository) CreateAlertHistory(row model.AlertHistory) error {
	_, err := r.db.Exec(`INSERT INTO alert_history(channel, target, job_id, job_desc, log_id, executor_address, handle_code, handle_msg, status, response_body)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		row.Channel, row.Target, row.JobID, row.JobDesc, row.LogID, row.ExecutorAddress, row.HandleCode, row.HandleMsg, row.Status, row.ResponseBody)
	return err
}

func (r *Repository) ListAlertHistory() ([]model.AlertHistory, error) {
	rows := make([]model.AlertHistory, 0)
	err := r.db.Select(&rows, `SELECT id, channel, target, job_id, job_desc, log_id, executor_address, handle_code, handle_msg, status, response_body, created_at
		FROM alert_history ORDER BY id DESC LIMIT 200`)
	return rows, err
}

func isSQLiteBusy(err error) bool {
	if err == nil {
		return false
	}
	var sqliteErr sqlite3.Error
	return errors.As(err, &sqliteErr) && (sqliteErr.Code == sqlite3.ErrBusy || sqliteErr.Code == sqlite3.ErrLocked)
}
