package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/qingfang/go-job/backend/internal/config"
)

func Connect(cfg config.DatabaseConfig) (*sqlx.DB, error) {
	database, err := sqlx.Connect(cfg.Driver, cfg.DSN)
	if err != nil {
		return nil, err
	}
	if cfg.Driver == "sqlite3" {
		database.SetMaxOpenConns(1)
		database.SetMaxIdleConns(1)
		database.SetConnMaxLifetime(0)
		if _, err := database.Exec(`PRAGMA journal_mode = WAL`); err != nil {
			return nil, err
		}
		if _, err := database.Exec(`PRAGMA synchronous = NORMAL`); err != nil {
			return nil, err
		}
		if _, err := database.Exec(`PRAGMA busy_timeout = 5000`); err != nil {
			return nil, err
		}
		if _, err := database.Exec(`PRAGMA foreign_keys = ON`); err != nil {
			return nil, err
		}
	} else {
		database.SetConnMaxLifetime(30 * time.Minute)
	}
	return database, nil
}

func RunMigrations(database *sqlx.DB, dir string, direction string) error {
	if direction != "up" && direction != "down" {
		return fmt.Errorf("unsupported migration direction %q", direction)
	}
	dir = migrationDirForDriver(dir, database.DriverName())
	if _, err := database.Exec(`CREATE TABLE IF NOT EXISTS migration_version (version VARCHAR(128) PRIMARY KEY, applied_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP)`); err != nil {
		return err
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "."+direction+".sql") {
			continue
		}
		files = append(files, entry.Name())
	}
	sort.Strings(files)
	if direction == "down" {
		for i, j := 0, len(files)-1; i < j; i, j = i+1, j-1 {
			files[i], files[j] = files[j], files[i]
		}
	}

	for _, file := range files {
		version := strings.TrimSuffix(strings.TrimSuffix(file, ".up.sql"), ".down.sql")
		if direction == "up" && migrated(database, version) {
			continue
		}
		sqlText, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			return err
		}
		if err := execStatements(database.DB, string(sqlText)); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		if direction == "up" {
			_, err = database.Exec(`INSERT INTO migration_version(version) VALUES (?)`, version)
		} else {
			_, err = database.Exec(`DELETE FROM migration_version WHERE version = ?`, version)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func migrated(database *sqlx.DB, version string) bool {
	var count int
	_ = database.Get(&count, `SELECT COUNT(*) FROM migration_version WHERE version = ?`, version)
	return count > 0
}

func execStatements(database *sql.DB, sqlText string) error {
	for _, stmt := range splitSQLStatements(sqlText) {
		if stmt == "" {
			continue
		}
		if _, err := database.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func migrationDirForDriver(dir string, driverName string) string {
	driverDir := filepath.Join(dir, driverName)
	if stat, err := os.Stat(driverDir); err == nil && stat.IsDir() {
		return driverDir
	}
	return dir
}

func splitSQLStatements(sqlText string) []string {
	chunks := strings.Split(sqlText, ";")
	statements := make([]string, 0, len(chunks))
	for _, chunk := range chunks {
		stmt := cleanSQLStatement(chunk)
		if stmt != "" {
			statements = append(statements, stmt)
		}
	}
	return statements
}

func cleanSQLStatement(stmt string) string {
	lines := strings.Split(stmt, "\n")
	cleaned := make([]string, 0, len(lines))
	inBlockComment := false
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		cleanedLine := cleanSQLCommentLine(line, &inBlockComment)
		if cleanedLine == "" {
			continue
		}
		trimmed := strings.TrimSpace(cleanedLine)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") || strings.HasPrefix(trimmed, "#") {
			continue
		}
		cleaned = append(cleaned, cleanedLine)
	}
	return strings.TrimSpace(strings.Join(cleaned, "\n"))
}

func cleanSQLCommentLine(line string, inBlockComment *bool) string {
	var out strings.Builder
	remaining := line
	for remaining != "" {
		if *inBlockComment {
			end := strings.Index(remaining, "*/")
			if end < 0 {
				return strings.TrimSpace(out.String())
			}
			remaining = remaining[end+2:]
			*inBlockComment = false
			continue
		}
		start := strings.Index(remaining, "/*")
		if start < 0 {
			out.WriteString(remaining)
			break
		}
		out.WriteString(remaining[:start])
		remaining = remaining[start+2:]
		end := strings.Index(remaining, "*/")
		if end < 0 {
			*inBlockComment = true
			break
		}
		remaining = remaining[end+2:]
	}
	return strings.TrimSpace(out.String())
}
