package cleaner

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Logger appends audit events as JSON lines and rotates files by size.
type Logger struct {
	mu       sync.Mutex
	file     *os.File
	writer   *bufio.Writer
	dir      string
	maxBytes int64
}

func NewLogger(dir string, maxBytes int64) (*Logger, error) {
	if maxBytes < 0 {
		return nil, fmt.Errorf("audit_log_max_bytes must be non-negative")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("create audit directory: %w", err)
	}
	path, err := nextLogPath(dir)
	if err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return nil, fmt.Errorf("open audit log: %w", err)
	}
	writer := bufio.NewWriter(file)
	return &Logger{file: file, writer: writer, dir: dir, maxBytes: maxBytes}, nil
}

func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.writer == nil || l.file == nil {
		return nil
	}
	if err := l.writer.Flush(); err != nil {
		_ = l.file.Close()
		return err
	}
	return l.file.Close()
}

// Path reports the file currently being written, when available.
func (l *Logger) Path() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return ""
	}
	return l.file.Name()
}

func (l *Logger) Write(event AuditEvent) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return fmt.Errorf("audit log is closed")
	}
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if l.maxBytes > 0 {
		info, err := l.file.Stat()
		if err != nil {
			return err
		}
		if info.Size() > 0 && info.Size()+int64(len(data)) >= l.maxBytes {
			if err := l.rotate(); err != nil {
				return err
			}
		}
	}
	if _, err := l.writer.Write(data); err != nil {
		return err
	}
	return l.writer.Flush()
}

func (l *Logger) rotate() error {
	if err := l.writer.Flush(); err != nil {
		return err
	}
	path, err := nextLogPath(l.dir)
	if err != nil {
		return err
	}
	if err := l.file.Close(); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	l.file = file
	l.writer = bufio.NewWriter(file)
	return nil
}

func nextLogPath(dir string) (string, error) {
	stamp := time.Now().Format("20060102-150405")
	for index := 0; ; index++ {
		name := fmt.Sprintf("dir-cleaner-%s.jsonl", stamp)
		if index > 0 {
			name = fmt.Sprintf("dir-cleaner-%s-%d.jsonl", stamp, index)
		}
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return path, nil
		} else if err != nil {
			return "", fmt.Errorf("check audit log path: %w", err)
		}
	}
}
