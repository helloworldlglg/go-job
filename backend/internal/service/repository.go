package service

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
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

type LogListFilter struct {
	AllowedJobGroups []int64
	JobGroup         int64
	JobID            int64
	LogStatus        *int
	TriggerCode      *int
	HandleCode       *int
	HandlerSearch    string
	TriggerStart     *time.Time
	TriggerEnd       *time.Time
}

type LogListPage struct {
	Rows  []model.JobLog
	Total int
}

type DashboardCounts struct {
	JobInfoCount       int
	JobLogCount        int
	JobLogSuccessCount int
	ExecutorCount      int
}

const jobLogSelectColumns = `id, job_group, job_id, executor_address, executor_handler, executor_param, COALESCE(executor_sharding_param, '') AS executor_sharding_param, executor_fail_retry_count, trigger_time, trigger_code, COALESCE(trigger_msg, '') AS trigger_msg, handle_time, handle_code, COALESCE(handle_msg, '') AS handle_msg, alarm_status`

const logClearBatchSize = 1000
const maxJobLogHandleMsgRunes = 15000

var ErrDeleteCurrentUser = errors.New("cannot delete current user")
var ErrUpdateCurrentUser = errors.New("cannot update current user")
var ErrUserNameExists = errors.New("username already exists")
var ErrDeleteGroupWithJobs = errors.New("cannot delete group with jobs")
var ErrDeleteLastGroup = errors.New("cannot delete last group")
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

func (r *Repository) UpdateUserToken(id int64, token string) error {
	result, err := r.db.Exec(`UPDATE xxl_job_user SET token = ? WHERE id = ?`, token, id)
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

func (r *Repository) ListUsers() ([]model.User, error) {
	rows := make([]model.User, 0)
	err := r.db.Select(&rows, `SELECT * FROM xxl_job_user ORDER BY id DESC`)
	return rows, err
}

func (r *Repository) ValidateUserNameAvailable(id int64, username string) error {
	var existingID int64
	err := r.db.Get(&existingID, `SELECT id FROM xxl_job_user WHERE username = ?`, username)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if existingID != id {
		return ErrUserNameExists
	}
	return nil
}

func (r *Repository) SaveUser(user *model.User, password string) error {
	if err := r.ValidateUserNameAvailable(user.ID, user.Username); err != nil {
		return err
	}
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
	query := `UPDATE xxl_job_user SET username=?, role=?, permission=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`
	args := []interface{}{user.Username, user.Role, user.Permission, user.ID}
	if password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		query = `UPDATE xxl_job_user SET username=?, password=?, role=?, permission=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`
		args = []interface{}{user.Username, string(hash), user.Role, user.Permission, user.ID}
	}
	result, err := r.db.Exec(query, args...)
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

func (r *Repository) SaveUserLegacy(user *model.User, password string) error {
	if err := r.ValidateUserNameAvailable(user.ID, user.Username); err != nil {
		return err
	}
	if user.ID != 0 {
		return r.UpdateUserLegacy(user, password)
	}
	hash := legacyPasswordHash(password)
	result, err := r.db.Exec(`INSERT INTO xxl_job_user(username, password, role, permission) VALUES (?, ?, ?, ?)`, user.Username, hash, user.Role, user.Permission)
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

func (r *Repository) UpdateUserLegacy(user *model.User, password string) error {
	query := `UPDATE xxl_job_user SET role=?, permission=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`
	args := []interface{}{user.Role, user.Permission, user.ID}
	if password != "" {
		hash := legacyPasswordHash(password)
		query = `UPDATE xxl_job_user SET password=?, role=?, permission=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`
		args = []interface{}{hash, user.Role, user.Permission, user.ID}
	}
	result, err := r.db.Exec(query, args...)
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
	result, err := r.db.Exec(`DELETE FROM xxl_job_user WHERE id = ?`, id)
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

func (r *Repository) ChangePassword(username, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	result, err := r.db.Exec(`UPDATE xxl_job_user SET password=?, updated_at=CURRENT_TIMESTAMP WHERE username=?`, string(hash), username)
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

func (r *Repository) ChangePasswordLegacy(username, password string) error {
	result, err := r.db.Exec(`UPDATE xxl_job_user SET password=?, updated_at=CURRENT_TIMESTAMP WHERE username=?`, legacyPasswordHash(password), username)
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

func legacyPasswordHash(password string) string {
	sum := sha256.Sum256([]byte(password))
	return hex.EncodeToString(sum[:])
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
	if r.db.DriverName() == "mysql" {
		_, err := r.db.Exec(`INSERT INTO job_system_config(config_key, config_value) VALUES (?, ?)
			ON DUPLICATE KEY UPDATE config_value=VALUES(config_value), updated_at=CURRENT_TIMESTAMP`, key, value)
		return err
	}
	_, err := r.db.Exec(`INSERT INTO job_system_config(config_key, config_value) VALUES (?, ?)
		ON CONFLICT(config_key) DO UPDATE SET config_value=excluded.config_value, updated_at=CURRENT_TIMESTAMP`, key, value)
	return err
}

func (r *Repository) ListGroups() ([]model.JobGroup, error) {
	rows := make([]model.JobGroup, 0)
	if err := r.db.Select(&rows, `SELECT * FROM xxl_job_group ORDER BY app_name, title, id ASC`); err != nil {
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

func (r *Repository) ListGroupsStored() ([]model.JobGroup, error) {
	rows := make([]model.JobGroup, 0)
	err := r.db.Select(&rows, `SELECT * FROM xxl_job_group ORDER BY app_name, title, id ASC`)
	return rows, err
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
	group, err := r.GetGroup(id)
	if err != nil {
		return err
	}
	var count int
	if err := r.db.Get(&count, `SELECT COUNT(*) FROM xxl_job_info WHERE job_group = ?`, id); err != nil {
		return err
	}
	if count > 0 {
		return ErrDeleteGroupWithJobs
	}
	if err := r.db.Get(&count, `SELECT COUNT(*) FROM xxl_job_group`); err != nil {
		return err
	}
	if count <= 1 {
		return ErrDeleteLastGroup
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
	if _, err := r.RemoveExecutorRegistriesByAppName(group.AppName); err != nil {
		return err
	}
	return nil
}

func (r *Repository) RegisterExecutor(appName, address string) error {
	return r.RegisterExecutorGroup("EXECUTOR", appName, address)
}

func (r *Repository) RegisterExecutorGroup(registryGroup, appName, address string) error {
	registryGroup = strings.TrimSpace(registryGroup)
	appName = strings.TrimSpace(appName)
	address = strings.TrimSpace(address)
	if registryGroup == "" || appName == "" || address == "" {
		return nil
	}
	if r.db.DriverName() == "mysql" {
		_, err := r.db.Exec(`INSERT INTO xxl_job_registry(registry_group, registry_key, registry_value, update_time) VALUES (?, ?, ?, CURRENT_TIMESTAMP)
			ON DUPLICATE KEY UPDATE update_time=CURRENT_TIMESTAMP`, registryGroup, appName, address)
		return err
	}
	_, err := r.db.Exec(`INSERT INTO xxl_job_registry(registry_group, registry_key, registry_value, update_time) VALUES (?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(registry_group, registry_key, registry_value) DO UPDATE SET update_time=CURRENT_TIMESTAMP`, registryGroup, appName, address)
	if isSQLiteBusy(err) {
		return nil
	}
	return err
}

func (r *Repository) RemoveExecutorRegistry(appName, address string) (int64, error) {
	return r.RemoveExecutorRegistryGroup("EXECUTOR", appName, address)
}

func (r *Repository) RemoveExecutorRegistriesByAppName(appName string) (int64, error) {
	return r.RemoveExecutorRegistriesByGroupAndKey("EXECUTOR", appName)
}

func (r *Repository) RemoveExecutorRegistriesByGroupAndKey(registryGroup, appName string) (int64, error) {
	registryGroup = strings.TrimSpace(registryGroup)
	appName = strings.TrimSpace(appName)
	if registryGroup == "" || appName == "" {
		return 0, nil
	}
	result, err := r.db.Exec(`DELETE FROM xxl_job_registry WHERE registry_group=? AND registry_key=?`, registryGroup, appName)
	if isSQLiteBusy(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return affected, nil
}

func (r *Repository) RemoveExecutorRegistryGroup(registryGroup, appName, address string) (int64, error) {
	registryGroup = strings.TrimSpace(registryGroup)
	appName = strings.TrimSpace(appName)
	address = strings.TrimSpace(address)
	if registryGroup == "" || appName == "" || address == "" {
		return 0, nil
	}
	result, err := r.db.Exec(`DELETE FROM xxl_job_registry WHERE registry_group=? AND registry_key=? AND registry_value=?`, registryGroup, appName, address)
	if isSQLiteBusy(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return affected, nil
}

func (r *Repository) PruneExpiredRegistries(cutoff time.Time) error {
	_, err := r.db.Exec(`DELETE FROM xxl_job_registry WHERE update_time < ?`, cutoff.Format("2006-01-02 15:04:05"))
	if isSQLiteBusy(err) {
		return nil
	}
	return err
}

func (r *Repository) RefreshAutoRegistryAddressLists(cutoff time.Time) (int64, error) {
	if cutoff.IsZero() {
		cutoff = time.Now().Add(-r.registryTTL)
	}
	registryByApp, err := r.activeRegistryByApp(cutoff)
	if err != nil {
		return 0, err
	}
	rows := make([]model.JobGroup, 0)
	if err := r.db.Select(&rows, `SELECT * FROM xxl_job_group WHERE address_type=0 ORDER BY app_name, title, id ASC`); err != nil {
		return 0, err
	}
	var affected int64
	for _, group := range rows {
		addressList := registryByApp[group.AppName]
		result, err := r.db.Exec(`UPDATE xxl_job_group SET address_list=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, addressList, group.ID)
		if isSQLiteBusy(err) {
			return affected, nil
		}
		if err != nil {
			return affected, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return affected, err
		}
		affected += count
	}
	return affected, nil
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

func (r *Repository) ActiveRegistryAddressList(appName string) (string, error) {
	registryByApp, err := r.activeRegistryByApp(time.Now().Add(-r.registryTTL))
	if err != nil {
		return "", err
	}
	return registryByApp[strings.TrimSpace(appName)], nil
}

func (r *Repository) ListJobs() ([]model.JobInfo, error) {
	rows := make([]model.JobInfo, 0)
	err := r.db.Select(&rows, `SELECT * FROM xxl_job_info ORDER BY id DESC`)
	return rows, err
}

func (r *Repository) ListDueJobs(nowMillis int64, limit int) ([]model.JobInfo, error) {
	var rows []model.JobInfo
	err := r.db.Select(&rows, `SELECT * FROM xxl_job_info WHERE trigger_status=1 AND trigger_next_time<=? ORDER BY id ASC LIMIT ?`, nowMillis, limit)
	return rows, err
}

func (r *Repository) AcquireSchedulerLock(name string) (func() error, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "schedule_lock"
	}
	if err := r.ensureSchedulerLockRow(name); err != nil {
		if isSQLiteBusy(err) {
			return nil, ErrSchedulerLockBusy
		}
		return nil, err
	}
	tx, err := r.db.Beginx()
	if err != nil {
		return nil, err
	}
	if r.db.DriverName() == "mysql" {
		var lockedName string
		if err := tx.Get(&lockedName, `SELECT lock_name FROM xxl_job_lock WHERE lock_name = ? FOR UPDATE`, name); err != nil {
			_ = tx.Rollback()
			return err
		}
	} else if _, err := tx.Exec(`UPDATE xxl_job_lock SET lock_name = lock_name WHERE lock_name = ?`, name); err != nil {
		_ = tx.Rollback()
		if isSQLiteBusy(err) {
			return nil, ErrSchedulerLockBusy
		}
		return nil, err
	}
	return func() error {
		return tx.Commit()
	}, nil
}

func (r *Repository) ensureSchedulerLockRow(name string) error {
	query := `INSERT INTO xxl_job_lock(lock_name) VALUES (?) ON CONFLICT(lock_name) DO NOTHING`
	if r.db.DriverName() == "mysql" {
		query = `INSERT IGNORE INTO xxl_job_lock(lock_name) VALUES (?)`
	}
	_, err := r.db.Exec(query, name)
	return err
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

func (r *Repository) GetGroupStored(id int64) (*model.JobGroup, error) {
	var row model.JobGroup
	if err := r.db.Get(&row, `SELECT * FROM xxl_job_group WHERE id = ?`, id); err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *Repository) SaveJob(job *model.JobInfo) error {
	if job.ID == 0 {
		if job.GlueUpdatetime == nil {
			now := time.Now()
			job.GlueUpdatetime = &now
		}
		result, err := r.db.Exec(`INSERT INTO xxl_job_info(job_group, job_desc, author, alarm_email, schedule_type, schedule_conf, misfire_strategy, executor_route_strategy, executor_handler, executor_param, executor_block_strategy, executor_timeout, executor_fail_retry_count, glue_type, glue_source, glue_remark, glue_updatetime, child_jobid)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			job.JobGroup, job.JobDesc, job.Author, job.AlarmEmail, job.ScheduleType, job.ScheduleConf, job.MisfireStrategy, job.ExecutorRouteStrategy, job.ExecutorHandler, job.ExecutorParam, job.ExecutorBlockStrategy, job.ExecutorTimeout, job.ExecutorFailRetryCount, job.GlueType, job.GlueSource, job.GlueRemark, job.GlueUpdatetime, job.ChildJobID)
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
	result, err := r.db.Exec(`UPDATE xxl_job_info SET job_group=?, job_desc=?, author=?, alarm_email=?, schedule_type=?, schedule_conf=?, misfire_strategy=?, executor_route_strategy=?, executor_handler=?, executor_param=?, executor_block_strategy=?, executor_timeout=?, executor_fail_retry_count=?, glue_type=?, child_jobid=?, trigger_next_time=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`,
		job.JobGroup, job.JobDesc, job.Author, job.AlarmEmail, job.ScheduleType, job.ScheduleConf, job.MisfireStrategy, job.ExecutorRouteStrategy, job.ExecutorHandler, job.ExecutorParam, job.ExecutorBlockStrategy, job.ExecutorTimeout, job.ExecutorFailRetryCount, job.GlueType, job.ChildJobID, job.TriggerNextTime, job.ID)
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
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	var job model.JobInfo
	if err = tx.Get(&job, `SELECT * FROM xxl_job_info WHERE id = ?`, glue.JobID); err != nil {
		return err
	}
	glue.GlueType = job.GlueType
	now := time.Now()
	if _, err = tx.Exec(`UPDATE xxl_job_info SET glue_source=?, glue_remark=?, glue_updatetime=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, glue.GlueSource, glue.GlueRemark, now, glue.JobID); err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO xxl_job_log_glue(job_id, glue_type, glue_source, glue_remark)
		VALUES (?, ?, ?, ?)`, glue.JobID, glue.GlueType, glue.GlueSource, glue.GlueRemark); err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM xxl_job_log_glue WHERE job_id = ? AND id NOT IN (
		SELECT id FROM (
			SELECT id FROM xxl_job_log_glue WHERE job_id = ? ORDER BY update_time DESC, id DESC LIMIT 30
		) AS keep_glue
	)`, glue.JobID, glue.JobID); err != nil {
		return err
	}
	err = tx.Commit()
	return err
}

func (r *Repository) CurrentGlue(job model.JobInfo) (*model.JobGlue, error) {
	if strings.EqualFold(strings.TrimSpace(job.GlueType), "BEAN") {
		return nil, nil
	}
	if strings.TrimSpace(job.GlueSource) != "" || strings.TrimSpace(job.GlueRemark) != "" || job.GlueUpdatetime != nil {
		updateTime := job.UpdatedAt
		if job.GlueUpdatetime != nil {
			updateTime = *job.GlueUpdatetime
		}
		return &model.JobGlue{
			JobID:      job.ID,
			GlueType:   job.GlueType,
			GlueSource: job.GlueSource,
			GlueRemark: job.GlueRemark,
			AddTime:    updateTime,
			UpdateTime: updateTime,
		}, nil
	}
	return r.LatestGlue(job.ID)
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
		FROM xxl_job_log_glue WHERE job_id = ? ORDER BY id DESC LIMIT 30`, jobID)
	return rows, err
}

func (r *Repository) DeleteJob(id int64) error {
	if err := r.validateJobNotReferencedByChild(id); err != nil {
		return err
	}
	return r.deleteJob(id)
}

func (r *Repository) DeleteJobLegacy(id int64) error {
	return r.deleteJob(id)
}

func (r *Repository) validateJobNotReferencedByChild(id int64) error {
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
	return nil
}

func (r *Repository) deleteJob(id int64) error {
	tx, err := r.db.Beginx()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM xxl_job_log WHERE job_id = ?`, id); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.Exec(`DELETE FROM xxl_job_log_glue WHERE job_id = ?`, id); err != nil {
		_ = tx.Rollback()
		return err
	}
	result, err := tx.Exec(`DELETE FROM xxl_job_info WHERE id = ?`, id)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if affected == 0 {
		_ = tx.Rollback()
		return sql.ErrNoRows
	}
	return tx.Commit()
}

func (r *Repository) SetJobTriggerStatus(id int64, status int) error {
	result, err := r.db.Exec(`UPDATE xxl_job_info SET trigger_status=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, status, id)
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

func (r *Repository) SetJobScheduleState(id int64, status int, lastTime int64, nextTime int64) error {
	result, err := r.db.Exec(`UPDATE xxl_job_info SET trigger_status=?, trigger_last_time=?, trigger_next_time=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, status, lastTime, nextTime, id)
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

func (r *Repository) UpdateJobTriggerTime(id int64, lastTime int64, nextTime int64) error {
	result, err := r.db.Exec(`UPDATE xxl_job_info SET trigger_last_time=?, trigger_next_time=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, lastTime, nextTime, id)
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

func (r *Repository) UpdateScheduledJob(id int64, triggerStatus int, lastTime int64, nextTime int64) (bool, error) {
	var (
		result sql.Result
		err    error
	)
	if triggerStatus >= 0 {
		result, err = r.db.Exec(`UPDATE xxl_job_info SET trigger_last_time=?, trigger_next_time=?, trigger_status=? WHERE id=? AND trigger_status=1`, lastTime, nextTime, triggerStatus, id)
	} else {
		result, err = r.db.Exec(`UPDATE xxl_job_info SET trigger_last_time=?, trigger_next_time=? WHERE id=? AND trigger_status=1`, lastTime, nextTime, id)
	}
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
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
	return r.CreateTriggerLogWithAddressAndShard(job, address, triggerMsg, "", job.ExecutorFailRetryCount)
}

func (r *Repository) CreateTriggerLogWithAddressAndShard(job model.JobInfo, address string, triggerMsg string, shardingParam string, failRetryCount int) (*model.JobLog, error) {
	if failRetryCount < 0 {
		failRetryCount = 0
	}
	result, err := r.db.Exec(`INSERT INTO xxl_job_log(job_group, job_id, executor_address, executor_handler, executor_param, executor_sharding_param, executor_fail_retry_count, trigger_time, trigger_code, trigger_msg, alarm_status)
		VALUES (?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, 0, ?, 0)`, job.JobGroup, job.ID, address, job.ExecutorHandler, job.ExecutorParam, strings.TrimSpace(shardingParam), failRetryCount, triggerMsg)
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
	return logRow, nil
}

func (r *Repository) UpdateLogTrigger(logID int64, code int, msg string) error {
	_, err := r.db.Exec(`UPDATE xxl_job_log SET trigger_code=?, trigger_msg=? WHERE id=?`, code, msg, logID)
	return err
}

func (r *Repository) UpdateLogHandle(logID int64, code int, msg string) error {
	msg = truncateJobLogHandleMsg(msg)
	_, err := r.db.Exec(`UPDATE xxl_job_log SET handle_time=CURRENT_TIMESTAMP, handle_code=?, handle_msg=? WHERE id=?`, code, msg, logID)
	return err
}

func truncateJobLogHandleMsg(msg string) string {
	runes := []rune(msg)
	if len(runes) <= maxJobLogHandleMsgRunes {
		return msg
	}
	return string(runes[:maxJobLogHandleMsgRunes])
}

func (r *Repository) FindFailLogIDs(limit int) ([]int64, error) {
	if limit <= 0 {
		limit = 1000
	}
	rows := make([]int64, 0)
	err := r.db.Select(&rows, `SELECT id FROM xxl_job_log
		WHERE NOT ((trigger_code IN (0, 200) AND handle_code = 0) OR handle_code = 200)
		  AND alarm_status = 0
		ORDER BY id ASC
		LIMIT ?`, limit)
	return rows, err
}

func (r *Repository) UpdateLogAlarmStatus(logID int64, oldStatus int, newStatus int) (bool, error) {
	result, err := r.db.Exec(`UPDATE xxl_job_log SET alarm_status=? WHERE id=? AND alarm_status=?`, newStatus, logID, oldStatus)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *Repository) FindLostJobLogIDs(cutoff time.Time, limit int) ([]int64, error) {
	if limit <= 0 {
		limit = 1000
	}
	rows := make([]int64, 0)
	err := r.db.Select(&rows, `SELECT t.id
		FROM xxl_job_log t
		LEFT JOIN xxl_job_registry t2 ON t.executor_address = t2.registry_value
		WHERE t.trigger_code = 200
		  AND t.handle_code = 0
		  AND t.trigger_time <= ?
		  AND t2.id IS NULL
		ORDER BY t.id ASC
		LIMIT ?`, cutoff.Format("2006-01-02 15:04:05"), limit)
	return rows, err
}

func (r *Repository) ExecutorAddresses(groupID int64) ([]string, error) {
	group, err := r.GetGroupStored(groupID)
	if err != nil {
		return nil, err
	}
	return splitAddressesKeepDuplicates(group.AddressList), nil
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
	page, err := r.ListLogsPage(LogListFilter{}, 0, -1)
	if err != nil {
		return nil, err
	}
	return page.Rows, nil
}

func (r *Repository) ListLogsPage(filter LogListFilter, start int, length int) (LogListPage, error) {
	if start < 0 {
		start = 0
	}
	where, args := logListWhere(filter)
	countQuery, countArgs, err := sqlx.In(`SELECT COUNT(*) FROM xxl_job_log`+where, args...)
	if err != nil {
		return LogListPage{}, err
	}
	var total int
	if err := r.db.Get(&total, r.db.Rebind(countQuery), countArgs...); err != nil {
		return LogListPage{}, err
	}
	query := `SELECT ` + jobLogSelectColumns + ` FROM xxl_job_log` + where + ` ORDER BY id DESC`
	selectArgs := append([]interface{}{}, args...)
	if length >= 0 {
		query += ` LIMIT ? OFFSET ?`
		selectArgs = append(selectArgs, length, start)
	}
	query, selectArgs, err = sqlx.In(query, selectArgs...)
	if err != nil {
		return LogListPage{}, err
	}
	rows := make([]model.JobLog, 0)
	if err := r.db.Select(&rows, r.db.Rebind(query), selectArgs...); err != nil {
		return LogListPage{}, err
	}
	return LogListPage{Rows: rows, Total: total}, nil
}

func logListWhere(filter LogListFilter) (string, []interface{}) {
	conditions := []string{}
	args := []interface{}{}
	if filter.AllowedJobGroups != nil {
		if len(filter.AllowedJobGroups) == 0 {
			conditions = append(conditions, "1=0")
		} else {
			conditions = append(conditions, "job_group IN (?)")
			args = append(args, filter.AllowedJobGroups)
		}
	}
	if filter.JobGroup > 0 {
		conditions = append(conditions, "job_group = ?")
		args = append(args, filter.JobGroup)
	}
	if filter.JobID > 0 {
		conditions = append(conditions, "job_id = ?")
		args = append(args, filter.JobID)
	}
	if filter.LogStatus != nil {
		switch *filter.LogStatus {
		case 1:
			conditions = append(conditions, "handle_code = 200")
		case 2:
			conditions = append(conditions, "((trigger_code <> 0 AND trigger_code <> 200) OR (handle_code <> 0 AND handle_code <> 200))")
		case 3:
			conditions = append(conditions, "trigger_code = 200 AND handle_code = 0")
		}
	}
	if filter.TriggerCode != nil {
		conditions = append(conditions, "trigger_code = ?")
		args = append(args, *filter.TriggerCode)
	}
	if filter.HandleCode != nil {
		conditions = append(conditions, "handle_code = ?")
		args = append(args, *filter.HandleCode)
	}
	if search := strings.TrimSpace(filter.HandlerSearch); search != "" {
		conditions = append(conditions, "LOWER(executor_handler) LIKE ?")
		args = append(args, "%"+strings.ToLower(search)+"%")
	}
	if filter.TriggerStart != nil {
		conditions = append(conditions, "trigger_time >= ?")
		args = append(args, filter.TriggerStart.Format("2006-01-02 15:04:05"))
	}
	if filter.TriggerEnd != nil {
		conditions = append(conditions, "trigger_time <= ?")
		args = append(args, filter.TriggerEnd.Format("2006-01-02 15:04:05"))
	}
	if len(conditions) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}

func (r *Repository) GetLog(id int64) (*model.JobLog, error) {
	var row model.JobLog
	if err := r.db.Get(&row, `SELECT `+jobLogSelectColumns+` FROM xxl_job_log WHERE id = ?`, id); err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *Repository) ClearLogs(jobGroup int64, jobID int64, clearType int) (int64, error) {
	query := `SELECT id FROM xxl_job_log`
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
		conditions = append(conditions, "trigger_time <= ?")
		args = append(args, cutoff.Format("2006-01-02 15:04:05"))
	case 5, 6, 7, 8:
		keep := map[int]int{5: 1000, 6: 10000, 7: 30000, 8: 100000}[clearType]
		subConditions, subArgs := logFilterConditions(jobGroup, jobID)
		subQuery := `SELECT id FROM xxl_job_log`
		if len(subConditions) > 0 {
			subQuery += " WHERE " + strings.Join(subConditions, " AND ")
		}
		subQuery += ` ORDER BY trigger_time DESC, id DESC LIMIT ?`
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
	query += ` ORDER BY id ASC LIMIT ?`
	args = append(args, logClearBatchSize)
	total := int64(0)
	for {
		ids := make([]int64, 0, logClearBatchSize)
		if err := r.db.Select(&ids, query, args...); err != nil {
			return total, err
		}
		if len(ids) == 0 {
			return total, nil
		}
		affected, err := r.deleteLogIDs(ids)
		if err != nil {
			return total, err
		}
		total += affected
		if len(ids) < logClearBatchSize {
			return total, nil
		}
	}
}

func (r *Repository) ClearLogsBefore(cutoff time.Time, batchSize int) (int64, error) {
	if batchSize <= 0 {
		batchSize = 1000
	}
	total := int64(0)
	for {
		ids := make([]int64, 0, batchSize)
		if err := r.db.Select(&ids, `SELECT id FROM xxl_job_log WHERE trigger_time <= ? ORDER BY id ASC LIMIT ?`, cutoff.Format("2006-01-02 15:04:05"), batchSize); err != nil {
			return total, err
		}
		if len(ids) == 0 {
			return total, nil
		}
		affected, err := r.deleteLogIDs(ids)
		if err != nil {
			return total, err
		}
		total += affected
		if len(ids) < batchSize {
			return total, nil
		}
	}
}

func (r *Repository) deleteLogIDs(ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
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

func (r *Repository) RefreshRecentLogReports(now time.Time, days int) error {
	if days <= 0 {
		return nil
	}
	for i := 0; i < days; i++ {
		day := now.AddDate(0, 0, -i)
		dayStart := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, day.Location())
		dayEnd := dayStart.AddDate(0, 0, 1)
		if err := r.refreshLogReport(dayStart, dayEnd); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) refreshLogReport(dayStart time.Time, dayEnd time.Time) error {
	var counts struct {
		Total   int `db:"total_count"`
		Running int `db:"running_count"`
		Success int `db:"success_count"`
	}
	if err := r.db.Get(&counts, `SELECT
			COUNT(handle_code) AS total_count,
			COALESCE(SUM(CASE WHEN (trigger_code IN (0, 200) AND handle_code = 0) THEN 1 ELSE 0 END), 0) AS running_count,
			COALESCE(SUM(CASE WHEN handle_code = 200 THEN 1 ELSE 0 END), 0) AS success_count
		FROM xxl_job_log
		WHERE trigger_time >= ? AND trigger_time < ?`, dayStart.Format("2006-01-02 15:04:05"), dayEnd.Format("2006-01-02 15:04:05")); err != nil {
		return err
	}
	fail := counts.Total - counts.Running - counts.Success
	if fail < 0 {
		fail = 0
	}
	return r.saveLogReport(dayStart, counts.Running, counts.Success, fail)
}

func (r *Repository) saveLogReport(day time.Time, running int, success int, fail int) error {
	if r.db.DriverName() == "mysql" {
		_, err := r.db.Exec(`INSERT INTO xxl_job_log_report(trigger_day, running_count, suc_count, fail_count)
			VALUES (?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE
				running_count=VALUES(running_count),
				suc_count=VALUES(suc_count),
				fail_count=VALUES(fail_count),
				update_time=CURRENT_TIMESTAMP`, day, running, success, fail)
		return err
	}
	_, err := r.db.Exec(`INSERT INTO xxl_job_log_report(trigger_day, running_count, suc_count, fail_count)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(trigger_day) DO UPDATE SET
			running_count=excluded.running_count,
			suc_count=excluded.suc_count,
			fail_count=excluded.fail_count,
			update_time=CURRENT_TIMESTAMP`, day, running, success, fail)
	return err
}

func (r *Repository) ListReports() ([]model.LogReport, error) {
	rows := make([]model.LogReport, 0)
	err := r.db.Select(&rows, `SELECT * FROM xxl_job_log_report ORDER BY trigger_day DESC LIMIT 30`)
	return rows, err
}

func (r *Repository) ListReportsBetween(startDate time.Time, endDate time.Time) ([]model.LogReport, error) {
	rows := make([]model.LogReport, 0)
	err := r.db.Select(&rows, `SELECT * FROM xxl_job_log_report WHERE trigger_day BETWEEN ? AND ? ORDER BY trigger_day ASC`, startDate, endDate)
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

func (r *Repository) DashboardCounts() (DashboardCounts, error) {
	var counts DashboardCounts
	if err := r.db.Get(&counts.JobInfoCount, `SELECT COUNT(*) FROM xxl_job_info`); err != nil {
		return counts, err
	}
	if err := r.db.Get(&counts.JobLogCount, `SELECT COALESCE(SUM(running_count + suc_count + fail_count), 0) FROM xxl_job_log_report`); err != nil {
		return counts, err
	}
	if err := r.db.Get(&counts.JobLogSuccessCount, `SELECT COALESCE(SUM(suc_count), 0) FROM xxl_job_log_report`); err != nil {
		return counts, err
	}
	groups, err := r.ListGroupsStored()
	if err != nil {
		return counts, err
	}
	executorAddresses := make(map[string]struct{})
	for _, group := range groups {
		for _, address := range splitAddresses(group.AddressList) {
			executorAddresses[address] = struct{}{}
		}
	}
	counts.ExecutorCount = len(executorAddresses)
	return counts, nil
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
