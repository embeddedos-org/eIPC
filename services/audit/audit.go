// SPDX-License-Identifier: MIT
// Copyright (c) 2026 EoS Project

package audit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Logger defines the audit logging interface.
type Logger interface {
	Log(entry Entry) error
	Close() error
}

// Entry is a single audit log record.
type Entry struct {
	Timestamp string `json:"timestamp"`
	RequestID string `json:"request_id"`
	Source    string `json:"source"`
	Target    string `json:"target"`
	Action    string `json:"action"`
	Decision  string `json:"decision"`
	Result    string `json:"result"`
}

// FileLogger writes audit entries as JSON lines to a file.
type FileLogger struct {
	mu     sync.Mutex
	writer io.WriteCloser
}

// NewFileLogger creates an audit logger that writes to the given file path.
// If path is empty, it writes to stdout.
func NewFileLogger(path string) (*FileLogger, error) {
	var w io.WriteCloser
	if path == "" {
		w = os.Stdout
	} else {
		path = filepath.Clean(path)
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return nil, fmt.Errorf("open audit log: %w", err)
		}
		w = f
	}
	return &FileLogger{writer: w}, nil
}

// lineBufPool holds buffers used to encode one audit line each.
var lineBufPool = sync.Pool{New: func() any { return new(bytes.Buffer) }}

// maxPooledLineBuf bounds the capacity of buffers returned to
// lineBufPool, so one unusually large entry is not retained forever.
const maxPooledLineBuf = 64 << 10

// Log writes an audit entry as a JSON line.
func (l *FileLogger) Log(entry Entry) error {
	if entry.Timestamp == "" {
		entry.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	}

	// json.Encoder escapes HTML like json.Marshal and appends '\n', so
	// the line is byte-for-byte json.Marshal(entry) + "\n", built in a
	// single reused buffer instead of a fresh slice plus a grow.
	buf := lineBufPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer func() {
		if buf.Cap() <= maxPooledLineBuf {
			lineBufPool.Put(buf)
		}
	}()
	if err := json.NewEncoder(buf).Encode(entry); err != nil {
		return fmt.Errorf("marshal audit entry: %w", err)
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if _, err := l.writer.Write(buf.Bytes()); err != nil {
		return fmt.Errorf("write audit entry: %w", err)
	}
	return nil
}

// Close closes the underlying writer.
func (l *FileLogger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.writer != os.Stdout {
		return l.writer.Close()
	}
	return nil
}
