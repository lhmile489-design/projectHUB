package httpx

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// NewLogger writes JSON logs to stdout and to a daily file under dir. It
// removes log files older than 14 days and redacts sensitive attributes.
func NewLogger(dir string, level slog.Level) (*slog.Logger, io.Closer, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, nil, fmt.Errorf("log directory is empty")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, nil, fmt.Errorf("create log directory: %w", err)
	}
	if err := pruneOldLogs(dir, time.Now()); err != nil {
		return nil, nil, err
	}

	writer := &dailyWriter{dir: dir}
	if err := writer.ensure(time.Now()); err != nil {
		return nil, nil, err
	}

	handler := slog.NewJSONHandler(io.MultiWriter(os.Stdout, writer), &slog.HandlerOptions{
		Level:       level,
		ReplaceAttr: redactAttr,
	})
	return slog.New(handler), writer, nil
}

func pruneOldLogs(dir string, now time.Time) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read log directory: %w", err)
	}
	cutoff := now.AddDate(0, 0, -14)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, "app-") || !strings.HasSuffix(name, ".log") {
			continue
		}
		dateText := strings.TrimSuffix(strings.TrimPrefix(name, "app-"), ".log")
		date, err := time.ParseInLocation("2006-01-02", dateText, time.Local)
		if err != nil {
			continue
		}
		if date.Before(cutoff) {
			if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("remove old log %s: %w", name, err)
			}
		}
	}
	return nil
}

func redactAttr(_ []string, attr slog.Attr) slog.Attr {
	if isSensitiveKey(attr.Key) {
		return slog.String(attr.Key, "[已隐藏]")
	}
	if attr.Value.Kind() == slog.KindGroup {
		attrs := attr.Value.Group()
		redacted := make([]any, 0, len(attrs))
		for _, item := range attrs {
			redacted = append(redacted, redactAttr(nil, item))
		}
		return slog.Group(attr.Key, redacted...)
	}
	return attr
}

func isSensitiveKey(key string) bool {
	switch {
	case strings.EqualFold(key, "cookie"),
		strings.EqualFold(key, "authorization"),
		strings.EqualFold(key, "password"),
		strings.EqualFold(key, "token"):
		return true
	default:
		return false
	}
}

type dailyWriter struct {
	mu   sync.Mutex
	dir  string
	date string
	file *os.File
}

func (w *dailyWriter) Write(body []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.ensure(time.Now()); err != nil {
		return 0, err
	}
	return w.file.Write(body)
}

func (w *dailyWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func (w *dailyWriter) ensure(now time.Time) error {
	date := now.Format("2006-01-02")
	if w.file != nil && w.date == date {
		return nil
	}
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
	file, err := os.OpenFile(filepath.Join(w.dir, "app-"+date+".log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}
	w.file = file
	w.date = date
	return nil
}
