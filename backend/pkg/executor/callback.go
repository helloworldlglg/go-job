package executor

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/qingfang/go-job/backend/pkg/protocol"
)

const callbackFilePrefix = "xxl-job-callback-"
const callbackFileSuffix = ".log"

func CallbackLogDir(logDir string) string {
	trimmed := strings.TrimSpace(logDir)
	if trimmed == "" {
		trimmed = filepath.Join(os.TempDir(), "go-job-executor", "jobhandler")
	}
	return filepath.Join(trimmed, "callbacklogs")
}

func failCallbackFilePath(logDir string, callbackData []byte) string {
	sum := md5.Sum(callbackData)
	return filepath.Join(
		CallbackLogDir(logDir),
		callbackFilePrefix+hex.EncodeToString(sum[:])+callbackFileSuffix,
	)
}

func (s *Server) appendFailCallbackFile(batch []protocol.HandleCallbackParam) {
	if len(batch) == 0 {
		return
	}
	data, err := json.Marshal(batch)
	if err != nil {
		s.callbackLogger().Warn("executor callback failure marshal failed", "err", err)
		return
	}
	path := failCallbackFilePath(s.cfg.LogDir, data)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.callbackLogger().Warn("executor callback failure dir create failed", "path", filepath.Dir(path), "err", err)
		return
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		s.callbackLogger().Warn("executor callback failure file write failed", "path", path, "err", err)
	}
}

func (s *Server) retryFailCallbackFiles() {
	dir := CallbackLogDir(s.cfg.LogDir)
	info, err := os.Stat(dir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			s.callbackLogger().Warn("executor callback failure dir stat failed", "path", dir, "err", err)
		}
		return
	}
	if !info.IsDir() {
		if err := os.RemoveAll(dir); err != nil {
			s.callbackLogger().Warn("executor callback failure non-dir remove failed", "path", dir, "err", err)
		}
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		s.callbackLogger().Warn("executor callback failure dir read failed", "path", dir, "err", err)
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || !isFailCallbackFile(entry.Name()) {
			continue
		}
		s.retryFailCallbackFile(filepath.Join(dir, entry.Name()))
	}
}

func (s *Server) retryFailCallbackFile(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		s.callbackLogger().Warn("executor callback failure file read failed", "path", path, "err", err)
		return
	}
	if strings.TrimSpace(string(data)) == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			s.callbackLogger().Warn("executor callback blank failure file remove failed", "path", path, "err", err)
		}
		return
	}
	var batch []protocol.HandleCallbackParam
	if err := json.Unmarshal(data, &batch); err != nil {
		s.callbackLogger().Warn("executor callback failure file parse failed", "path", path, "err", err)
		return
	}
	if len(batch) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			s.callbackLogger().Warn("executor callback empty failure file remove failed", "path", path, "err", err)
		}
		return
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.callbackLogger().Warn("executor callback failure file remove failed", "path", path, "err", err)
		return
	}
	s.sendCallbackBatch(batch)
}

func isFailCallbackFile(name string) bool {
	return strings.HasPrefix(name, callbackFilePrefix) && strings.HasSuffix(name, callbackFileSuffix)
}

func (s *Server) callbackLogger() *slog.Logger {
	if s != nil && s.logger != nil {
		return s.logger
	}
	return slog.Default()
}
