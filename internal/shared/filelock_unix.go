//go:build unix

package shared

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// Lock takes an exclusive flock(2) on name. The lock belongs to the open file,
// so it is released when the process exits even if unlock is never called.
func (r *RealFS) Lock(name string) (func() error, error) {
	// #nosec G304 - lock path is derived from the registry path, not user input
	file, err := os.OpenFile(name, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock file %s: %w", name, err)
	}

	fd := int(file.Fd())
	for {
		err = syscall.Flock(fd, syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("lock %s: %w", name, err)
	}

	return func() error {
		unlockErr := syscall.Flock(fd, syscall.LOCK_UN)
		closeErr := file.Close()
		if joined := errors.Join(unlockErr, closeErr); joined != nil {
			return fmt.Errorf("unlock %s: %w", name, joined)
		}
		return nil
	}, nil
}
