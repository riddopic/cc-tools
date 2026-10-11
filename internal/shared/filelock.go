package shared

// FileLocker takes exclusive advisory locks on files, so read-modify-write
// cycles on a shared file are serialized across processes.
type FileLocker interface {
	// Lock blocks until it holds an exclusive lock on name, creating the file
	// if needed. The returned function releases the lock.
	Lock(name string) (unlock func() error, err error)
}

var _ FileLocker = (*RealFS)(nil)
