//go:build unix

package oauth

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// Lock serializes credential changes across the CLI and daemon until the returned function is called.
func (s *Store[T]) Lock(name string) (func(), error) {
	if err := os.MkdirAll(s.path, 0o700); err != nil {
		return nil, fmt.Errorf("create credentials directory: %w", err)
	}

	file, err := os.OpenFile(s.file(name)+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open credential lock: %w", err)
	}

	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX); err != nil {
		_ = file.Close()

		return nil, fmt.Errorf("lock credentials: %w", err)
	}

	return func() { _ = file.Close() }, nil
}
