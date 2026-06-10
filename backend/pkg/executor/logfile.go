package executor

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func LogFilePath(logDir string, logID int64) string {
	if logID <= 0 {
		return ""
	}
	trimmed := strings.TrimSpace(logDir)
	if trimmed == "" {
		return ""
	}
	return filepath.Join(trimmed, fmt.Sprintf("%d.log", logID))
}

func LogFilePathWithDate(logDir string, logID int64, logDateTime int64) string {
	if logID <= 0 {
		return ""
	}
	trimmed := strings.TrimSpace(logDir)
	if trimmed == "" {
		return ""
	}
	triggerDate := time.UnixMilli(logDateTime)
	return filepath.Join(trimmed, triggerDate.Format("2006-01-02"), fmt.Sprintf("%d.log", logID))
}

func AppendLogFile(logDir string, logID int64, line string) error {
	logPath := LogFilePath(logDir, logID)
	return appendLogFilePath(logPath, line)
}

func AppendLogFileWithDate(logDir string, logID int64, logDateTime int64, line string) error {
	logPath := LogFilePathWithDate(logDir, logID, logDateTime)
	return appendLogFilePath(logPath, line)
}

func appendLogFilePath(logPath string, line string) error {
	if logPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.WriteString(line + "\n")
	return err
}

func ReadLogFileLines(logDir string, logID int64) ([]string, bool, error) {
	logPath := LogFilePath(logDir, logID)
	if logPath == "" {
		return nil, false, nil
	}
	file, err := os.Open(logPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	defer file.Close()
	lines := make([]string, 0, 16)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, false, err
	}
	return lines, true, nil
}

func ReadLogFileLinesWithDate(logDir string, logID int64, logDateTime int64) ([]string, bool, error) {
	if lines, ok, err := readLogFileLinesPath(LogFilePathWithDate(logDir, logID, logDateTime)); err != nil || ok {
		return lines, ok, err
	}
	if lines, ok, err := ReadLogFileLines(logDir, logID); err != nil || ok {
		return lines, ok, err
	}
	return readLatestDatedLogFile(logDir, logID)
}

func readLogFileLinesPath(logPath string) ([]string, bool, error) {
	if logPath == "" {
		return nil, false, nil
	}
	file, err := os.Open(logPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	defer file.Close()
	lines := make([]string, 0, 16)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, false, err
	}
	return lines, true, nil
}

func readLatestDatedLogFile(logDir string, logID int64) ([]string, bool, error) {
	trimmed := strings.TrimSpace(logDir)
	if trimmed == "" || logID <= 0 {
		return nil, false, nil
	}
	pattern := filepath.Join(trimmed, "????-??-??", fmt.Sprintf("%d.log", logID))
	matches, err := filepath.Glob(pattern)
	if err != nil || len(matches) == 0 {
		return nil, false, err
	}
	latest := matches[0]
	for _, match := range matches[1:] {
		if match > latest {
			latest = match
		}
	}
	return readLogFileLinesPath(latest)
}

// CleanExpiredLogDirs removes dated executor log directories older than retentionDays.
func CleanExpiredLogDirs(logDir string, retentionDays int, now time.Time) (int, error) {
	trimmed := strings.TrimSpace(logDir)
	if trimmed == "" || retentionDays < 3 {
		return 0, nil
	}
	entries, err := os.ReadDir(trimmed)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	removed := 0
	for _, entry := range entries {
		if !entry.IsDir() || !strings.Contains(entry.Name(), "-") {
			continue
		}
		logDay, err := time.ParseInLocation("2006-01-02", entry.Name(), today.Location())
		if err != nil {
			continue
		}
		if today.After(logDay.AddDate(0, 0, retentionDays)) {
			if err := os.RemoveAll(filepath.Join(trimmed, entry.Name())); err != nil {
				return removed, err
			}
			removed++
		}
	}
	return removed, nil
}

// StartLogFileCleaner starts an upstream-style daily executor log cleanup loop.
func StartLogFileCleaner(ctx context.Context, logDir string, retentionDays int, logger *slog.Logger) {
	if strings.TrimSpace(logDir) == "" || retentionDays < 3 {
		return
	}
	if logger == nil {
		logger = slog.Default()
	}
	go func() {
		for {
			removed, err := CleanExpiredLogDirs(logDir, retentionDays, time.Now())
			if err != nil {
				logger.Warn("executor log file cleanup failed", "logDir", logDir, "retentionDays", retentionDays, "error", err)
			} else if removed > 0 {
				logger.Info("executor log file cleanup removed expired day directories", "logDir", logDir, "retentionDays", retentionDays, "removed", removed)
			}
			timer := time.NewTimer(24 * time.Hour)
			select {
			case <-ctx.Done():
				timer.Stop()
				logger.Info("executor log file cleanup stopped")
				return
			case <-timer.C:
			}
		}
	}()
}

type LogWindow struct {
	FromLineNum int    `json:"fromLineNum"`
	ToLineNum   int    `json:"toLineNum"`
	Content     string `json:"content"`
	LogContent  string `json:"logContent"`
	End         bool   `json:"end"`
	IsEnd       bool   `json:"isEnd"`
}

func LogWindowFromLines(lines []string, fromLineNum int, end bool) LogWindow {
	window := LogWindow{
		FromLineNum: fromLineNum,
		ToLineNum:   0,
		End:         end,
		IsEnd:       end,
	}
	var content strings.Builder
	for i, line := range lines {
		currentLineNum := i + 1
		if currentLineNum < fromLineNum {
			continue
		}
		window.ToLineNum = currentLineNum
		content.WriteString(line)
		content.WriteByte('\n')
	}
	window.Content = content.String()
	window.LogContent = window.Content
	return window
}

func MissingLogWindow(fromLineNum int, message string) LogWindow {
	if message == "" {
		message = "readLog fail, logFile not exists"
	}
	return LogWindow{
		FromLineNum: fromLineNum,
		ToLineNum:   0,
		Content:     message,
		LogContent:  message,
		End:         true,
		IsEnd:       true,
	}
}
