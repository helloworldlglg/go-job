package executor

import (
	"errors"
	"sync"
)

// LogStore stores executor log lines by XXL-JOB log id and trigger time.
type LogStore interface {
	Append(logDateTime int64, logID int64, line string) error
	Read(logDateTime int64, logID int64) ([]string, bool, error)
}

// LogFileNamer can expose the physical log filename without expanding LogStore.
type LogFileNamer interface {
	LogFileName(logDateTime int64, logID int64) string
}

// MemoryLogStore keeps log lines in process memory.
type MemoryLogStore struct {
	mu   sync.Mutex
	logs map[int64][]string
}

// NewMemoryLogStore creates an in-memory LogStore.
func NewMemoryLogStore() *MemoryLogStore {
	return &MemoryLogStore{logs: map[int64][]string{}}
}

// Append appends one line for a log id.
func (s *MemoryLogStore) Append(logDateTime int64, logID int64, line string) error {
	if s == nil || logID <= 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.logs == nil {
		s.logs = map[int64][]string{}
	}
	s.logs[logID] = append(s.logs[logID], line)
	return nil
}

// Read reads all currently known lines for a log id.
func (s *MemoryLogStore) Read(logDateTime int64, logID int64) ([]string, bool, error) {
	if s == nil || logID <= 0 {
		return nil, false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	lines, ok := s.logs[logID]
	if !ok {
		return nil, false, nil
	}
	return append([]string(nil), lines...), true, nil
}

// DefaultLogStore mirrors the sample executor behavior: write memory first,
// optionally persist to yyyy-MM-dd/{logId}.log, and read files before memory.
type DefaultLogStore struct {
	LogDir string
	Memory *MemoryLogStore
}

// NewDefaultLogStore creates the default executor LogStore.
func NewDefaultLogStore(logDir string) *DefaultLogStore {
	return &DefaultLogStore{
		LogDir: logDir,
		Memory: NewMemoryLogStore(),
	}
}

// LogFileName returns the default upstream-style dated log file path.
func (s *DefaultLogStore) LogFileName(logDateTime int64, logID int64) string {
	if s == nil {
		return ""
	}
	return LogFilePathWithDate(s.LogDir, logID, logDateTime)
}

// Append appends to memory and then to the dated log file when LogDir is set.
func (s *DefaultLogStore) Append(logDateTime int64, logID int64, line string) error {
	if s == nil {
		return nil
	}
	memory := s.Memory
	if memory == nil {
		memory = NewMemoryLogStore()
		s.Memory = memory
	}
	if err := memory.Append(logDateTime, logID, line); err != nil {
		return err
	}
	return AppendLogFileWithDate(s.LogDir, logID, logDateTime, line)
}

// Read reads the dated/plain/latest file fallback first, then memory.
func (s *DefaultLogStore) Read(logDateTime int64, logID int64) ([]string, bool, error) {
	if s == nil {
		return nil, false, nil
	}
	lines, ok, fileErr := ReadLogFileLinesWithDate(s.LogDir, logID, logDateTime)
	if ok {
		return lines, ok, fileErr
	}
	memory := s.Memory
	if memory == nil {
		return nil, false, fileErr
	}
	lines, ok, memoryErr := memory.Read(logDateTime, logID)
	return lines, ok, errors.Join(fileErr, memoryErr)
}
