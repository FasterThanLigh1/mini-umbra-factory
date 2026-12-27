package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// Log is an append-only file with one JSON value per line. It is safe for concurrent use.
type Log struct {
	mu   sync.Mutex
	file *os.File
}

func (s *Store) OpenLog(name string) (*Log, error) {
	path := s.Path(name)
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, filePerm)
	if err != nil {
		return nil, err
	}
	if err := endLastLine(file); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return &Log{file: file}, nil
}

// endLastLine closes a line cut short by a crash, so that the next entry starts on its own line.
func endLastLine(file *os.File) error {
	size, err := file.Seek(0, io.SeekEnd)
	if err != nil || size == 0 {
		return err
	}
	last := make([]byte, 1)
	if _, err := file.ReadAt(last, size-1); err != nil {
		return err
	}
	if last[0] == '\n' {
		return nil
	}
	_, err = file.Write([]byte{'\n'})
	return err
}

func (l *Log) Append(v any) error {
	line, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode log entry: %w", err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err = l.file.Write(append(line, '\n'))
	return err
}

func (l *Log) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.file.Close()
}

// ReadLog returns every complete entry. A log that does not exist yet is empty.
func (s *Store) ReadLog(name string) ([]json.RawMessage, error) {
	data, err := os.ReadFile(s.Path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []json.RawMessage
	for line := range bytes.Lines(data) {
		// A crash can leave a partial line; the entries around it are still good.
		if json.Valid(line) {
			entries = append(entries, bytes.TrimSpace(line))
		}
	}
	return entries, nil
}
