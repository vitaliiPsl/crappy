package oauth

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
)

type Store[T any] struct {
	path string
}

func NewStore[T any](path string) *Store[T] {
	return &Store[T]{path: path}
}

func (s *Store[T]) Load(name string) (*T, error) {
	data, err := os.ReadFile(s.file(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read credentials: %w", err)
	}

	var credential T
	if err := json.Unmarshal(data, &credential); err != nil {
		return nil, fmt.Errorf("decode credentials: %w", err)
	}

	return &credential, nil
}

func (s *Store[T]) Save(name string, credential T) error {
	data, err := json.Marshal(credential)
	if err != nil {
		return fmt.Errorf("encode credentials: %w", err)
	}

	if err := os.MkdirAll(s.path, 0o700); err != nil {
		return fmt.Errorf("create credentials directory: %w", err)
	}

	file, err := os.CreateTemp(s.path, ".credentials-*")
	if err != nil {
		return fmt.Errorf("create credentials file: %w", err)
	}

	defer func() {
		_ = file.Close()
		_ = os.Remove(file.Name())
	}()

	if _, err := file.Write(data); err != nil {
		return fmt.Errorf("write credentials: %w", err)
	}

	if err := file.Close(); err != nil {
		return fmt.Errorf("write credentials: %w", err)
	}

	if err := os.Rename(file.Name(), s.file(name)); err != nil {
		return fmt.Errorf("replace credentials: %w", err)
	}

	return nil
}

func (s *Store[T]) Delete(name string) error {
	if err := os.Remove(s.file(name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete credentials: %w", err)
	}

	return nil
}

func (s *Store[T]) file(name string) string {
	return filepath.Join(s.path, url.PathEscape(name)+".json")
}
